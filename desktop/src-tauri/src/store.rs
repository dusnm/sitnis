//! Small JSON files: settings in the config folder, the window's size and
//! place in the state folder. Written whole to a temporary file and
//! renamed, so a crash never leaves half a file.

use serde::{de::DeserializeOwned, Deserialize, Serialize};
use std::path::Path;

/// settings.json.
#[derive(Debug, Default, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(default)]
pub struct Settings {
	/// The Sitniš server's origin, e.g. "https://sitnis.example.com".
	pub server: Option<String>,
	/// Set by "Zaboravi podatke": the next start deletes the web view's
	/// data and caches before opening a window.
	pub wipe_on_start: bool,
	/// The "runs in the background" hint was shown, on the first close to
	/// the tray.
	pub tray_hint_shown: bool,
}

/// window.json: the main window as it was last left.
#[derive(Debug, Clone, Copy, PartialEq, Serialize, Deserialize)]
pub struct WindowState {
	/// Inner size in logical pixels.
	pub width: f64,
	pub height: f64,
	/// Outer position in logical pixels; None lets the system place it.
	pub x: Option<f64>,
	pub y: Option<f64>,
	pub maximized: bool,
}

impl Default for WindowState {
	fn default() -> Self {
		WindowState {
			width: 1280.0,
			height: 800.0,
			x: None,
			y: None,
			maximized: false,
		}
	}
}

/// The smallest window: a phone's width, so the phone layout fits.
pub const MIN_WIDTH: f64 = 360.0;
pub const MIN_HEIGHT: f64 = 600.0;

impl WindowState {
	/// Sizes below the minimum (or not numbers) become the default.
	pub fn sane(self) -> Self {
		let ok = |v: f64, min: f64| v.is_finite() && v >= min && v <= 20_000.0;
		let pos = |v: Option<f64>| v.filter(|v| v.is_finite() && v.abs() <= 50_000.0);
		if !ok(self.width, MIN_WIDTH) || !ok(self.height, MIN_HEIGHT) {
			return WindowState {
				maximized: self.maximized,
				..Default::default()
			};
		}

		WindowState {
			x: pos(self.x),
			y: pos(self.y),
			..self
		}
	}
}

/// Reads a JSON file; the default when it's missing or unreadable.
pub fn load<T: DeserializeOwned + Default>(path: &Path) -> T {
	std::fs::read(path)
		.ok()
		.and_then(|b| serde_json::from_slice(&b).ok())
		.unwrap_or_default()
}

/// Writes a JSON file whole.
pub fn save<T: Serialize>(path: &Path, value: &T) -> std::io::Result<()> {
	let tmp = path.with_extension("json.tmp");
	std::fs::write(&tmp, serde_json::to_vec_pretty(value)?)?;
	std::fs::rename(tmp, path)
}

#[cfg(test)]
mod tests {
	use super::*;

	#[test]
	fn round_trips_and_defaults() {
		let dir = tempfile::tempdir().unwrap();
		let path = dir.path().join("settings.json");
		assert_eq!(load::<Settings>(&path), Settings::default());

		let s = Settings {
			server: Some("https://sitnis.example.com".into()),
			wipe_on_start: true,
			tray_hint_shown: true,
		};
		save(&path, &s).unwrap();
		assert_eq!(load::<Settings>(&path), s);
		assert!(!dir.path().join("settings.json.tmp").exists());

		std::fs::write(&path, b"{not json").unwrap();
		assert_eq!(load::<Settings>(&path), Settings::default());
	}

	#[test]
	fn keeps_windows_usable() {
		let tiny = WindowState {
			width: 100.0,
			height: 50.0,
			x: Some(10.0),
			y: Some(10.0),
			maximized: true,
		};
		assert_eq!(
			tiny.sane(),
			WindowState {
				maximized: true,
				..Default::default()
			}
		);

		let far = WindowState {
			width: 900.0,
			height: 700.0,
			x: Some(f64::NAN),
			y: Some(1e9),
			maximized: false,
		};
		assert_eq!(
			far.sane(),
			WindowState {
				width: 900.0,
				height: 700.0,
				x: None,
				y: None,
				maximized: false
			}
		);

		let fine = WindowState {
			width: 1000.0,
			height: 700.0,
			x: Some(-200.0),
			y: Some(40.0),
			maximized: false,
		};
		assert_eq!(fine.sane(), fine);
	}
}
