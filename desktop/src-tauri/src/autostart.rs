//! Starting at login, from the tray's menu (tray.rs); the app then starts
//! straight to the tray (tray::AUTOSTART_ARG).
//!
//! - Linux: a desktop entry in $XDG_CONFIG_HOME/autostart, as the XDG
//!   Autostart spec says, named after the app ID. Written here: the
//!   autostart plugin always uses ~/.config, whatever XDG_CONFIG_HOME says.
//! - macOS (a login item) and Windows (the Run key): the autostart plugin.

use tauri::{AppHandle, Runtime};

/// Whether the app starts at login.
pub fn enabled<R: Runtime>(app: &AppHandle<R>) -> bool {
	#[cfg(target_os = "linux")]
	{
		linux::file(app).is_some_and(|f| f.exists())
	}

	#[cfg(not(target_os = "linux"))]
	{
		use tauri_plugin_autostart::ManagerExt;
		app.autolaunch().is_enabled().unwrap_or(false)
	}
}

/// Makes the app start at login, or stop doing so.
pub fn set<R: Runtime>(app: &AppHandle<R>, on: bool) -> Result<(), String> {
	#[cfg(target_os = "linux")]
	{
		linux::set(app, on)
	}

	#[cfg(not(target_os = "linux"))]
	{
		use tauri_plugin_autostart::ManagerExt;
		let manager = app.autolaunch();
		let done = if on { manager.enable() } else { manager.disable() };
		done.map_err(|e| e.to_string())
	}
}

/// The autostart entry starting exe (a full path) to the tray.
pub fn entry(exe: &str) -> String {
	format!(
		"[Desktop Entry]\n\
		Type=Application\n\
		Name=Sitniš\n\
		Comment=Troškovi domaćinstva\n\
		Exec={} {}\n\
		Terminal=false\n\
		NoDisplay=true\n\
		X-GNOME-Autostart-enabled=true\n",
		exec_quote(exe),
		crate::tray::AUTOSTART_ARG
	)
}

/// exe as one argument of a desktop entry's Exec line: quoted, with the
/// characters the spec reserves inside quotes escaped.
pub fn exec_quote(exe: &str) -> String {
	let mut out = String::from("\"");
	for c in exe.chars() {
		if matches!(c, '"' | '`' | '$' | '\\') {
			out.push('\\');
		}
		out.push(c);
	}
	out.push('"');
	// A literal % is written %% in any Exec line.
	out.replace('%', "%%")
}

#[cfg(target_os = "linux")]
mod linux {
	use std::path::PathBuf;

	use tauri::{AppHandle, Manager, Runtime};

	use crate::AppState;

	/// $XDG_CONFIG_HOME/autostart/<app id>.desktop; the config folder is
	/// $XDG_CONFIG_HOME/<app id> (paths.rs).
	pub fn file<R: Runtime>(app: &AppHandle<R>) -> Option<PathBuf> {
		let state = app.try_state::<AppState>()?;
		let base = state.paths.config.parent()?;
		Some(base.join("autostart").join(format!("{}.desktop", crate::paths::app_id())))
	}

	pub fn set<R: Runtime>(app: &AppHandle<R>, on: bool) -> Result<(), String> {
		let file = file(app).ok_or("no config folder")?;
		if !on {
			return match std::fs::remove_file(&file) {
				Err(e) if e.kind() != std::io::ErrorKind::NotFound => Err(e.to_string()),
				_ => Ok(()),
			};
		}

		// An AppImage runs from a temporary mount: start the image itself.
		let exe = match std::env::var_os("APPIMAGE") {
			Some(image) => PathBuf::from(image),
			None => std::env::current_exe().map_err(|e| e.to_string())?,
		};
		if let Some(dir) = file.parent() {
			std::fs::create_dir_all(dir).map_err(|e| e.to_string())?;
		}
		std::fs::write(&file, super::entry(&exe.to_string_lossy())).map_err(|e| e.to_string())
	}
}

#[cfg(test)]
mod tests {
	use super::*;

	#[test]
	fn starts_the_app_to_the_tray() {
		let e = entry("/usr/bin/sitnis-desktop");
		assert!(e.starts_with("[Desktop Entry]\n"));
		assert!(e.contains("\nExec=\"/usr/bin/sitnis-desktop\" --autostart\n"));
		assert!(e.contains("\nName=Sitniš\n"));
	}

	#[test]
	fn quotes_odd_paths() {
		assert_eq!(exec_quote("/opt/My Apps/sitnis"), "\"/opt/My Apps/sitnis\"");
		assert_eq!(exec_quote("/a$b\"c`d\\e"), "\"/a\\$b\\\"c\\`d\\\\e\"");
		assert_eq!(exec_quote("/100%/x"), "\"/100%%/x\"");
	}
}
