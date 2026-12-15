//! Where the app keeps its files: each kind in the platform's place for
//! it, never loose in the home folder.
//!
//! | Kind   | Linux (XDG)                        | macOS                                   | Windows                          |
//! |--------|------------------------------------|-----------------------------------------|----------------------------------|
//! | config | $XDG_CONFIG_HOME/rs.sitnis.Sitnis  | ~/Library/Application Support/<id>      | %APPDATA%\<id>                   |
//! | data   | $XDG_DATA_HOME/rs.sitnis.Sitnis    | ~/Library/Application Support/<id>      | %LOCALAPPDATA%\<id>              |
//! | cache  | $XDG_CACHE_HOME/rs.sitnis.Sitnis   | ~/Library/Caches/<id>                   | %LOCALAPPDATA%\<id>\cache        |
//! | state  | $XDG_STATE_HOME/rs.sitnis.Sitnis   | ~/Library/Application Support/<id>      | %LOCALAPPDATA%\<id>              |
//! | logs   | $XDG_STATE_HOME/rs.sitnis.Sitnis/logs | ~/Library/Logs/<id>                  | %LOCALAPPDATA%\<id>\logs         |
//!
//! On Linux the XDG Base Directory spec is read here, from the
//! environment: an unset, empty or relative variable means the spec's
//! default. Inside Flatpak the same variables point into
//! ~/.var/app/rs.sitnis.Sitnis, so nothing changes there.

use std::path::{Path, PathBuf};

/// The app's folder name in each place: its ID.
pub const APP_ID: &str = "rs.sitnis.Sitnis";

/// The ID of a run from source (tauri dev) on Linux, GNOME's convention for
/// development builds: its own desktop entry (so the dash shows its icon
/// without hiding an installed app's), its own folders and sign-in.
pub const DEV_APP_ID: &str = "rs.sitnis.Sitnis.Devel";

/// The ID this build goes by on Linux.
pub fn app_id() -> &'static str {
	if tauri::is_dev() {
		DEV_APP_ID
	} else {
		APP_ID
	}
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Paths {
	/// settings.json: the server, choices on the connect screen.
	pub config: PathBuf,
	/// The web view's storage: localStorage (the session), IndexedDB, the
	/// service worker and its offline copy, cookies.
	pub data: PathBuf,
	/// The web view's caches; safe to delete.
	pub cache: PathBuf,
	/// Window size and position.
	pub state: PathBuf,
	/// The log file.
	pub logs: PathBuf,
}

impl Paths {
	/// The folder to give the web view for its storage. Left out, Tauri
	/// would choose its own data folder, named after the release ID even in
	/// a run from source. On Linux it's the data folder itself: WebKitGTK
	/// fills it the way it would $XDG_DATA_HOME/<app>, with its HTTP cache
	/// beside (off, see lib.rs). WKWebView on macOS chooses its own
	/// (~/Library/WebKit/<id>).
	pub fn webview_data(&self) -> Option<PathBuf> {
		if cfg!(windows) {
			Some(self.data.join("webview"))
		} else if cfg!(target_os = "macos") {
			None
		} else {
			Some(self.data.clone())
		}
	}

	/// Everything the web view stores, for "Zaboravi podatke": the sign-in,
	/// offline copies, cookies and caches; never settings or window state.
	pub fn webview_dirs(&self) -> Vec<PathBuf> {
		let storage = if cfg!(target_os = "linux") {
			self.data.clone()
		} else if cfg!(target_os = "macos") {
			// ~/Library/Caches/<id> → ~/Library/WebKit/<id>.
			self.cache
				.parent()
				.and_then(Path::parent)
				.map(|library| library.join("WebKit").join(APP_ID))
				.unwrap_or_else(|| self.data.join("webview"))
		} else {
			self.data.join("webview")
		};

		vec![storage, self.cache.clone()]
	}

	pub fn settings_file(&self) -> PathBuf {
		self.config.join("settings.json")
	}

	pub fn window_file(&self) -> PathBuf {
		self.state.join("window.json")
	}

	/// Creates every folder (only the user may read them on Unix).
	pub fn create(&self) -> std::io::Result<()> {
		for dir in [&self.config, &self.data, &self.cache, &self.state, &self.logs] {
			std::fs::create_dir_all(dir)?;
			#[cfg(unix)]
			{
				use std::os::unix::fs::PermissionsExt;
				std::fs::set_permissions(dir, std::fs::Permissions::from_mode(0o700))?;
			}
		}

		Ok(())
	}
}

/// One XDG base directory: the variable when it's an absolute path, else
/// the spec's default under home.
fn xdg(env: &dyn Fn(&str) -> Option<String>, var: &str, home: &Path, default: &str) -> PathBuf {
	match env(var) {
		Some(v) if Path::new(&v).is_absolute() => PathBuf::from(v),
		_ => home.join(default),
	}
}

/// The Linux places for the app ID id, from an environment and a home folder.
pub fn linux(id: &str, env: &dyn Fn(&str) -> Option<String>, home: &Path) -> Paths {
	let state = xdg(env, "XDG_STATE_HOME", home, ".local/state").join(id);

	Paths {
		config: xdg(env, "XDG_CONFIG_HOME", home, ".config").join(id),
		data: xdg(env, "XDG_DATA_HOME", home, ".local/share").join(id),
		cache: xdg(env, "XDG_CACHE_HOME", home, ".cache").join(id),
		logs: state.join("logs"),
		state,
	}
}

/// The places on this computer.
pub fn resolve<R: tauri::Runtime>(app: &tauri::AppHandle<R>) -> Result<Paths, String> {
	#[cfg(target_os = "linux")]
	{
		let _ = app;
		let home = std::env::var_os("HOME").map(PathBuf::from).ok_or("HOME is not set")?;
		Ok(linux(app_id(), &|k| std::env::var(k).ok().filter(|v| !v.is_empty()), &home))
	}

	#[cfg(not(target_os = "linux"))]
	{
		use tauri::Manager;
		let p = app.path();
		let err = |e: tauri::Error| e.to_string();
		let local = p.app_local_data_dir().map_err(err)?;

		Ok(Paths {
			// %APPDATA% (roaming) on Windows, Application Support on macOS.
			config: p.app_config_dir().map_err(err)?,
			data: local.clone(),
			// ~/Library/Caches/<id> on macOS; %LOCALAPPDATA%\<id>\cache on
			// Windows, where app_cache_dir is %LOCALAPPDATA%\<id> itself.
			cache: if cfg!(windows) {
				local.join("cache")
			} else {
				p.app_cache_dir().map_err(err)?
			},
			state: local,
			// ~/Library/Logs/<id>, %LOCALAPPDATA%\<id>\logs.
			logs: p.app_log_dir().map_err(err)?,
		})
	}
}

#[cfg(test)]
mod tests {
	use super::*;
	use std::collections::HashMap;

	fn env(pairs: &[(&str, &str)]) -> impl Fn(&str) -> Option<String> {
		let m: HashMap<String, String> = pairs.iter().map(|(k, v)| (k.to_string(), v.to_string())).collect();
		move |k| m.get(k).cloned()
	}

	#[test]
	fn defaults_without_xdg_variables() {
		let p = linux(APP_ID, &env(&[]), Path::new("/home/ana"));
		assert_eq!(p.config, PathBuf::from("/home/ana/.config/rs.sitnis.Sitnis"));
		assert_eq!(p.data, PathBuf::from("/home/ana/.local/share/rs.sitnis.Sitnis"));
		assert_eq!(p.cache, PathBuf::from("/home/ana/.cache/rs.sitnis.Sitnis"));
		assert_eq!(p.state, PathBuf::from("/home/ana/.local/state/rs.sitnis.Sitnis"));
		assert_eq!(p.logs, PathBuf::from("/home/ana/.local/state/rs.sitnis.Sitnis/logs"));
		assert_eq!(
			p.webview_data(),
			Some(PathBuf::from("/home/ana/.local/share/rs.sitnis.Sitnis"))
		);
		assert_eq!(
			p.webview_dirs(),
			vec![
				PathBuf::from("/home/ana/.local/share/rs.sitnis.Sitnis"),
				PathBuf::from("/home/ana/.cache/rs.sitnis.Sitnis")
			]
		);
		assert_eq!(
			p.settings_file(),
			PathBuf::from("/home/ana/.config/rs.sitnis.Sitnis/settings.json")
		);
		assert_eq!(
			p.window_file(),
			PathBuf::from("/home/ana/.local/state/rs.sitnis.Sitnis/window.json")
		);
	}

	#[test]
	fn follows_xdg_variables() {
		let p = linux(
			APP_ID,
			&env(&[
				("XDG_CONFIG_HOME", "/x/config"),
				("XDG_DATA_HOME", "/x/data"),
				("XDG_CACHE_HOME", "/x/cache"),
				("XDG_STATE_HOME", "/x/state"),
			]),
			Path::new("/home/ana"),
		);
		assert_eq!(p.config, PathBuf::from("/x/config/rs.sitnis.Sitnis"));
		assert_eq!(p.data, PathBuf::from("/x/data/rs.sitnis.Sitnis"));
		assert_eq!(p.cache, PathBuf::from("/x/cache/rs.sitnis.Sitnis"));
		assert_eq!(p.state, PathBuf::from("/x/state/rs.sitnis.Sitnis"));
		assert_eq!(p.logs, PathBuf::from("/x/state/rs.sitnis.Sitnis/logs"));
	}

	#[test]
	fn ignores_relative_paths_as_the_spec_says() {
		let p = linux(
			APP_ID,
			&env(&[("XDG_CONFIG_HOME", "relative/config"), ("XDG_CACHE_HOME", "./cache")]),
			Path::new("/home/ana"),
		);
		assert_eq!(p.config, PathBuf::from("/home/ana/.config/rs.sitnis.Sitnis"));
		assert_eq!(p.cache, PathBuf::from("/home/ana/.cache/rs.sitnis.Sitnis"));
	}

	#[test]
	fn creates_private_folders() {
		let root = tempfile::tempdir().unwrap();
		let p = linux(APP_ID, &env(&[]), root.path());
		p.create().unwrap();
		for dir in [&p.config, &p.data, &p.cache, &p.state, &p.logs] {
			assert!(dir.is_dir(), "{}", dir.display());
			#[cfg(unix)]
			{
				use std::os::unix::fs::PermissionsExt;
				assert_eq!(std::fs::metadata(dir).unwrap().permissions().mode() & 0o777, 0o700);
			}
		}
	}
}
