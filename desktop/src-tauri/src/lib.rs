//! Sitniš za računar: a window onto the user's own Sitniš server.
//!
//! The app bundles only a small connect screen (../connect). Once a server
//! is chosen the window shows that server's own web app, so the interface
//! always matches the server. The page gets the server's normal browser
//! storage (in the app's data folder) and, from Tauri, only three
//! commands: forget_server, app_info and show_notification.

mod autostart;
mod downloads;
mod links;
mod nav;
mod notify;
mod paths;
mod store;
mod tray;

use std::sync::Mutex;
use std::time::Duration;

use serde::Serialize;
use tauri::ipc::CapabilityBuilder;
use tauri::webview::{DownloadEvent, NewWindowResponse};
use tauri::{AppHandle, Manager, Runtime, State, WebviewUrl, WebviewWindow, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_opener::OpenerExt;
use url::Url;

use paths::Paths;
use store::{Settings, WindowState};

const MAIN: &str = "main";

struct AppState {
	paths: Paths,
	settings: Mutex<Settings>,
	window: Mutex<WindowState>,
	/// A page of the server to open once the connect screen has checked
	/// it: a link (links.rs) or a notification's click arrived while the
	/// window wasn't on the server yet, e.g. the link that started the app.
	pending_page: Mutex<Option<String>>,
}

impl AppState {
	fn server(&self) -> Option<Url> {
		self.settings
			.lock()
			.unwrap()
			.server
			.as_deref()
			.and_then(|s| Url::parse(s).ok())
	}

	fn save_settings(&self) {
		let s = self.settings.lock().unwrap().clone();
		if let Err(e) = store::save(&self.paths.settings_file(), &s) {
			log::error!("saving settings: {e}");
		}
	}
}

/// The app's version, from tauri.conf.json (set from the release tag).
fn version<R: Runtime>(app: &AppHandle<R>) -> String {
	app.package_info().version.to_string()
}

/// The user agent: the platform's usual one, plus SitnisDesktop/<version>
/// so the web app can tell it's in the app.
fn user_agent(version: &str) -> String {
	let base = if cfg!(target_os = "windows") {
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0"
	} else if cfg!(target_os = "macos") {
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15"
	} else {
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15"
	};

	format!("{base} SitnisDesktop/{version}")
}

/// Where the connect screen is served from: in development (tauri dev)
/// the CLI's local server, else the app's own address.
fn app_base<R: Runtime>(app: &AppHandle<R>) -> Url {
	if tauri::is_dev() {
		if let Some(dev) = app.config().build.dev_url.clone() {
			return dev;
		}
	}

	let base = if cfg!(windows) {
		"http://tauri.localhost/"
	} else {
		"tauri://localhost/"
	};
	Url::parse(base).expect("valid app url")
}

/// The connect screen's address in the window.
fn connect_url<R: Runtime>(app: &AppHandle<R>, query: &str) -> Url {
	let mut u = app_base(app).join("index.html").expect("valid app url");
	if !query.is_empty() {
		u.set_query(Some(query));
	}
	u
}

/// Lets the server's pages call their commands (forget_server, app_info,
/// show_notification). Each server
/// gets its own capability; nothing else on the web gets any.
fn allow_server<R: Runtime>(app: &AppHandle<R>, server: &Url) {
	let origin = nav::origin(server);
	let id = format!("server-{}", origin.replace(|c: char| !c.is_ascii_alphanumeric(), "-"));
	let cap = CapabilityBuilder::new(id)
		.remote(format!("{origin}/*"))
		.window(MAIN)
		.permission("allow-forget-server")
		.permission("allow-app-info")
		.permission("allow-show-notification")
		.permission("allow-update-tray");

	if let Err(e) = app.add_capability(cap) {
		// Already added this run.
		log::debug!("capability for {origin}: {e}");
	}
}

fn main_window<R: Runtime>(app: &AppHandle<R>) -> Option<WebviewWindow<R>> {
	app.get_webview_window(MAIN)
}

/// Brings the window forward: from the tray, a second start, a click on a
/// notification, the Dock.
pub(crate) fn show_main<R: Runtime>(app: &AppHandle<R>) {
	if let Some(w) = main_window(app) {
		let _ = w.unminimize();
		let _ = w.show();
		let _ = w.set_focus();
	}
}

/// Quits for real (the tray's Izađi), remembering the window first.
pub(crate) fn quit<R: Runtime>(app: &AppHandle<R>) {
	save_window(&app.state::<AppState>());
	app.exit(0);
}

fn save_window(state: &AppState) {
	let ws = *state.window.lock().unwrap();
	if let Err(e) = store::save(&state.paths.window_file(), &ws) {
		log::error!("saving the window: {e}");
	}
}

/// Shows the connect screen, e.g. to choose another server.
fn show_connect<R: Runtime>(app: &AppHandle<R>, query: &str) {
	if let Some(w) = main_window(app) {
		if let Err(e) = w.navigate(connect_url(app, query)) {
			log::error!("opening the connect screen: {e}");
		}
	}
}

// ---------------------------------------------------------------------------
// Commands

#[derive(Serialize)]
struct Connected {
	server: String,
	/// Plain http: the screen warns before opening it.
	insecure: bool,
}

/// What a probe of a server found.
#[derive(Debug)]
enum Probe {
	Unreachable,
	NotSitnis,
}

impl Probe {
	fn message(&self) -> &'static str {
		match self {
			Probe::Unreachable => "Server nije dostupan. Proverite adresu i internet vezu.",
			Probe::NotSitnis => "Na ovoj adresi nije Sitniš server.",
		}
	}
}

/// Whether server answers GET /api/v1/auth/options as Sitniš does:
/// {"data":{"email":true|false}}.
async fn probe(server: &Url, version: &str) -> Result<(), Probe> {
	let client = reqwest::Client::builder()
		.timeout(Duration::from_secs(8))
		.user_agent(format!("SitnisDesktop/{version}"))
		.build()
		.map_err(|_| Probe::Unreachable)?;

	let url = server.join("/api/v1/auth/options").map_err(|_| Probe::NotSitnis)?;
	let res = client.get(url).send().await.map_err(|e| {
		log::info!("probe {}: {e}", nav::origin(server));
		Probe::Unreachable
	})?;

	if !res.status().is_success() {
		return Err(Probe::NotSitnis);
	}

	let body: serde_json::Value = res.json().await.map_err(|_| Probe::NotSitnis)?;
	if body.pointer("/data/email").is_some_and(serde_json::Value::is_boolean) {
		Ok(())
	} else {
		Err(Probe::NotSitnis)
	}
}

/// The saved server's origin, if any.
#[tauri::command]
fn saved_server(state: State<'_, AppState>) -> Option<String> {
	state.server().map(|u| nav::origin(&u))
}

/// Reads and checks an address as typed, and saves it as the server.
#[tauri::command]
async fn connect(app: AppHandle, address: String) -> Result<Connected, String> {
	let server = nav::normalize(&address).map_err(|e| e.message().to_string())?;
	probe(&server, &version(&app)).await.map_err(|e| e.message().to_string())?;

	use_server(&app, &server);

	Ok(Connected {
		server: nav::origin(&server),
		insecure: server.scheme() == "http",
	})
}

/// Makes server the app's server (already checked to be one).
fn use_server<R: Runtime>(app: &AppHandle<R>, server: &Url) {
	let state = app.state::<AppState>();
	state.settings.lock().unwrap().server = Some(nav::origin(server));
	state.save_settings();
	allow_server(app, server);
	log::info!("connected to {}", nav::origin(server));
}

/// Checks the saved server answers.
#[tauri::command]
async fn check_server(app: AppHandle, state: State<'_, AppState>) -> Result<(), String> {
	let server = state.server().ok_or("Server nije izabran.")?;
	probe(&server, &version(&app)).await.map_err(|e| e.message().to_string())
}

/// Shows the saved server's web app in the window.
#[tauri::command]
fn open_server(app: AppHandle, state: State<'_, AppState>) -> Result<(), String> {
	let server = state.server().ok_or("Server nije izabran.")?;
	allow_server(&app, &server);
	let w = main_window(&app).ok_or("Nema prozora.")?;
	// The page a link asked for while this screen was up, else the start.
	let page = state.pending_page.lock().unwrap().take();
	let target = page.and_then(|p| server.join(&p).ok()).unwrap_or(server);
	w.navigate(target).map_err(|e| e.to_string())
}

/// Forgets the server and shows the connect screen, with the old address
/// filled in. The web view's data (the sign-in) stays.
#[tauri::command]
fn forget_server(app: AppHandle, state: State<'_, AppState>) {
	let previous = state.settings.lock().unwrap().server.take();
	state.save_settings();

	let query = match previous {
		Some(p) => url::form_urlencoded::Serializer::new(String::new())
			.append_pair("previous", &p)
			.finish(),
		None => String::new(),
	};
	show_connect(&app, &query);
}

/// Deletes everything the web view stored (sign-ins, offline copies,
/// caches) and the chosen server, by restarting: the files are in use
/// while the window is open.
#[tauri::command]
fn forget_data(app: AppHandle, state: State<'_, AppState>) {
	{
		let mut s = state.settings.lock().unwrap();
		s.wipe_on_start = true;
		s.server = None;
	}
	state.save_settings();
	app.restart();
}

#[derive(Serialize)]
struct AppInfo {
	version: String,
	platform: &'static str,
	/// What this app can do for the web app beyond the first release, so a
	/// newer server doesn't call commands an older app lacks.
	features: &'static [&'static str],
}

/// The app's version and platform, for the web app's settings page.
#[tauri::command]
fn app_info(app: AppHandle) -> AppInfo {
	let platform = if cfg!(target_os = "windows") {
		"windows"
	} else if cfg!(target_os = "macos") {
		"macos"
	} else {
		"linux"
	};

	AppInfo {
		version: version(&app),
		platform,
		features: &["notifications", "tray"],
	}
}

// ---------------------------------------------------------------------------
// Setup

/// Deletes the web view's data and caches, for "Zaboravi podatke".
fn wipe(paths: &Paths) {
	for dir in paths.webview_dirs() {
		if dir.exists() {
			if let Err(e) = std::fs::remove_dir_all(&dir) {
				log::error!("deleting {}: {e}", dir.display());
			}
		}
	}
}

/// Shows one of the inbox's notifications, for the server's pages: the web
/// app asks as new ones arrive. Not while the window is in front, where the
/// inbox badge shows them. A click opens url, a page of the server. Reports
/// whether it was shown.
#[tauri::command]
fn show_notification(app: AppHandle, title: String, body: Option<String>, url: Option<String>) -> bool {
	let Some(w) = main_window(&app) else {
		return false;
	};
	let in_front = w.is_focused().unwrap_or(false) && w.is_visible().unwrap_or(true) && !w.is_minimized().unwrap_or(false);
	if in_front {
		return false;
	}

	let click = url.as_deref().and_then(notify::page_path).map(|path| {
		let (app, path) = (app.clone(), path.to_string());
		Box::new(move || open_page(&app, &path)) as notify::OnClick
	});
	notify::show(&app, &title, body.as_deref().unwrap_or(""), click);
	true
}

/// Brings the window forward on path, a page of the server.
fn open_page<R: Runtime>(app: &AppHandle<R>, path: &str) {
	show_main(app);

	let state = app.state::<AppState>();
	if state.server().is_none() {
		// The connect screen: a server first.
		return;
	}

	// The web app moves there without reloading (window.__sitnisOpen); an
	// older one gets a plain navigation.
	let arg = serde_json::to_string(path).unwrap_or_else(|_| "\"/\"".into());
	if !eval_on_server(app, &format!("(window.__sitnisOpen || ((p) => location.assign(p)))({arg})")) {
		// The connect screen is up (checking the server, or it didn't
		// answer): it opens the page once it goes on to the server.
		*state.pending_page.lock().unwrap() = Some(path.to_string());
	}
}

/// Runs js in the server's web app; false when the window isn't showing it
/// (the connect screen is up).
fn eval_on_server<R: Runtime>(app: &AppHandle<R>, js: &str) -> bool {
	let (Some(w), Some(server)) = (main_window(app), app.state::<AppState>().server()) else {
		return false;
	};
	if !w.url().is_ok_and(|u| u.origin() == server.origin()) {
		return false;
	}

	if let Err(e) = w.eval(js) {
		log::warn!("running in the page: {e}");
		return false;
	}
	true
}

/// The web app's unread count and notification switch, for the tray's
/// menu (tray.rs); notifications is None where it can't show them.
#[tauri::command]
fn update_tray(app: AppHandle, unread: u32, notifications: Option<bool>) {
	tray::update(&app, unread, notifications);
}

/// Shows page of server in the window, from wherever it is.
fn navigate_page<R: Runtime>(app: &AppHandle<R>, server: &Url, page: &str) {
	let Some(w) = main_window(app) else {
		return;
	};
	if let Ok(target) = server.join(page) {
		if let Err(e) = w.navigate(target) {
			log::warn!("opening a page: {e}");
		}
	}
}

/// Remembers the window's size and place as it changes; written on close.
/// Closing hides it in the tray where there is one (tray.rs), so the app
/// keeps running; the first time, a notification says so.
fn track_window(app: &AppHandle, w: &WebviewWindow) {
	let win = w.clone();
	let handle = app.clone();
	w.on_window_event(move |event| {
		let state = handle.state::<AppState>();
		match event {
			WindowEvent::Resized(_) | WindowEvent::Moved(_) => {
				let maximized = win.is_maximized().unwrap_or(false);
				let mut ws = state.window.lock().unwrap();
				ws.maximized = maximized;
				if maximized || win.is_minimized().unwrap_or(false) {
					return;
				}

				let Ok(scale) = win.scale_factor() else { return };
				if let Ok(size) = win.inner_size() {
					let l = size.to_logical::<f64>(scale);
					ws.width = l.width;
					ws.height = l.height;
				}
				if let Ok(pos) = win.outer_position() {
					let l = pos.to_logical::<f64>(scale);
					ws.x = Some(l.x);
					ws.y = Some(l.y);
				}
			}
			WindowEvent::CloseRequested { api, .. } => {
				save_window(&state);
				if !tray::keeps_running(&handle) {
					return;
				}

				api.prevent_close();
				let _ = win.hide();

				let first = !std::mem::replace(&mut state.settings.lock().unwrap().tray_hint_shown, true);
				if first {
					state.save_settings();
					notify::show(
						&handle,
						"Sitniš radi u pozadini",
						"Obaveštenja stižu i dok je prozor zatvoren. Otvorite ga ili zatvorite Sitniš ikonicom u traci.",
						None,
					);
				}
			}
			WindowEvent::Destroyed => save_window(&state),
			_ => {}
		}
	});
}

/// One copy at a time: starting another brings this one's window forward.
/// On Linux a run from source has its own name (paths::app_id), so it
/// starts beside an installed app instead of handing over to it.
fn single_instance<R: Runtime>() -> tauri::plugin::TauriPlugin<R> {
	let b = tauri_plugin_single_instance::Builder::new().callback(|app, _args, _cwd| show_main(app));
	#[cfg(target_os = "linux")]
	let b = b.dbus_id(paths::app_id());

	b.build()
}

/// WebKitGTK settings on Linux:
/// - No HTTP disk cache. WebKitGTK as Tauri sets it up would keep it in
///   the data folder, not $XDG_CACHE_HOME; the app doesn't need it, since
///   the server's service worker keeps the app's files offline
///   (CacheStorage, which is data) and API answers aren't cached.
/// - Media streams on for the receipt scanner's camera, with the request
///   answered: allowed for the server's pages only.
#[cfg(target_os = "linux")]
fn configure_webkit<R: Runtime>(app: &AppHandle<R>, w: &WebviewWindow<R>) {
	let handle = app.clone();
	let result = w.with_webview(move |wv| {
		use webkit2gtk::glib::prelude::*;
		use webkit2gtk::{CacheModel, PermissionRequestExt, SettingsExt, UserMediaPermissionRequest, WebContextExt, WebViewExt};

		let view = wv.inner();
		if let Some(context) = view.context() {
			context.set_cache_model(CacheModel::DocumentViewer);
		}
		if let Some(settings) = WebViewExt::settings(&view) {
			settings.set_enable_media_stream(true);
		}

		view.connect_permission_request(move |view, request| {
			let from_server = view
				.uri()
				.and_then(|u| Url::parse(&u).ok())
				.is_some_and(|u| handle.state::<AppState>().server().is_some_and(|s| u.origin() == s.origin()));

			if request.is::<UserMediaPermissionRequest>() && from_server {
				request.allow();
			} else {
				request.deny();
			}
			true
		});
	});

	if let Err(e) = result {
		log::warn!("WebKit setup: {e}");
	}
}

fn build_window<R: Runtime>(app: &AppHandle<R>, ws: WindowState, visible: bool) -> tauri::Result<WebviewWindow<R>> {
	let state = app.state::<AppState>();

	let nav_app = app.clone();
	let new_app = app.clone();
	let dl_app = app.clone();

	let mut b = WebviewWindowBuilder::new(app, MAIN, WebviewUrl::App("index.html".into()))
		.title("Sitniš")
		.visible(visible)
		.inner_size(ws.width, ws.height)
		.min_inner_size(store::MIN_WIDTH, store::MIN_HEIGHT)
		.user_agent(&user_agent(&version(app)))
		// The connect screen and the server stay here; every other link
		// opens in the system browser.
		.on_navigation(move |url| {
			let server = nav_app.state::<AppState>().server();
			if nav::is_internal(url, &app_base(&nav_app), server.as_ref()) {
				return true;
			}

			log::info!("opening in the browser: {}://{}", url.scheme(), url.host_str().unwrap_or(""));
			if let Err(e) = nav_app.opener().open_url(url.as_str(), None::<&str>) {
				log::warn!("opening {}: {e}", url.scheme());
			}
			false
		})
		// target=_blank and window.open: the system browser.
		.on_new_window(move |url, _features| {
			if let Err(e) = new_app.opener().open_url(url.as_str(), None::<&str>) {
				log::warn!("opening a new window: {e}");
			}
			NewWindowResponse::Deny
		})
		.on_download(move |_webview, event| match event {
			DownloadEvent::Requested { url: _, destination } => {
				let name = downloads::file_name(destination.file_name().and_then(|n| n.to_str()));
				let dir = match dl_app.path().download_dir() {
					Ok(d) => d,
					Err(e) => {
						log::error!("no Downloads folder: {e}");
						return false;
					}
				};
				*destination = downloads::unique(&dir, &name, |p| p.exists());
				true
			}
			DownloadEvent::Finished { url: _, path, success } => {
				let name = path
					.as_ref()
					.and_then(|p| p.file_name())
					.map(|n| n.to_string_lossy().into_owned());
				if success {
					notify::show(
						&dl_app,
						"Preuzeto",
						&format!("{} je u fascikli Preuzimanja.", name.as_deref().unwrap_or("Datoteka")),
						None,
					);
				} else {
					notify::show(
						&dl_app,
						"Preuzimanje nije uspelo",
						name.as_deref().unwrap_or("Pokušajte ponovo."),
						None,
					);
				}
				true
			}
			_ => true,
		});

	if let (Some(x), Some(y)) = (ws.x, ws.y) {
		b = b.position(x, y);
	}

	// Where the web view needs telling (Windows): see Paths::webview_data.
	if let Some(dir) = state.paths.webview_data() {
		b = b.data_directory(dir);
	}

	// WebView2 keeps its HTTP cache inside its data folder unless told
	// otherwise; caches belong in the cache folder. Tauri's own default
	// arguments are kept.
	#[cfg(windows)]
	{
		b = b.additional_browser_args(&format!(
			"--disable-features=msWebOOUI,msPdfOOUI,msSmartScreenProtection --disk-cache-dir=\"{}\"",
			state.paths.cache.display()
		));
	}

	let w = b.build()?;
	if ws.maximized {
		let _ = w.maximize();
	}

	Ok(w)
}

/// macOS gets the standard menu (copy and paste need it), with "Promeni
/// server…" and Osveži.
#[cfg(target_os = "macos")]
fn mac_menu<R: Runtime>(app: &AppHandle<R>) -> tauri::Result<()> {
	use tauri::menu::{MenuBuilder, MenuItemBuilder, SubmenuBuilder};

	let change = MenuItemBuilder::with_id("change-server", "Promeni server…").build(app)?;
	let reload = MenuItemBuilder::with_id("reload", "Osveži")
		.accelerator("CmdOrCtrl+R")
		.build(app)?;

	let app_menu = SubmenuBuilder::new(app, "Sitniš")
		.about(None)
		.separator()
		.item(&change)
		.separator()
		.services()
		.separator()
		.hide()
		.hide_others()
		.show_all()
		.separator()
		.quit()
		.build()?;
	let edit = SubmenuBuilder::new(app, "Uredi")
		.undo()
		.redo()
		.separator()
		.cut()
		.copy()
		.paste()
		.select_all()
		.build()?;
	let view = SubmenuBuilder::new(app, "Prikaz")
		.item(&reload)
		.separator()
		.fullscreen()
		.build()?;
	let window = SubmenuBuilder::new(app, "Prozor")
		.minimize()
		.maximize()
		.separator()
		.close_window()
		.build()?;

	app.set_menu(MenuBuilder::new(app).items(&[&app_menu, &edit, &view, &window]).build()?)?;
	app.on_menu_event(|app, event| match event.id().as_ref() {
		"change-server" => forget_server(app.clone(), app.state::<AppState>()),
		"reload" => {
			if let Some(w) = main_window(app) {
				let _ = w.eval("location.reload()");
			}
		}
		_ => {}
	});

	Ok(())
}

/// Windows and macOS update themselves from the GitHub releases, when the
/// build's config has the updater plugin (see docs/desktop.md, Releasing).
#[cfg(not(target_os = "linux"))]
fn start_updater(app: &AppHandle) -> tauri::Result<()> {
	if !app.config().plugins.0.contains_key("updater") {
		return Ok(());
	}

	app.plugin(tauri_plugin_updater::Builder::new().build())?;
	let handle = app.clone();
	tauri::async_runtime::spawn(async move {
		use tauri_plugin_dialog::{DialogExt, MessageDialogButtons};
		use tauri_plugin_updater::UpdaterExt;

		let update = match handle.updater() {
			Ok(u) => match u.check().await {
				Ok(Some(update)) => update,
				Ok(None) => return,
				Err(e) => return log::info!("update check: {e}"),
			},
			Err(e) => return log::warn!("updater: {e}"),
		};

		let ask = handle.clone();
		ask.dialog()
			.message(format!(
				"Dostupna je nova verzija Sitniša za računar ({}). Instalirati je sada?",
				update.version
			))
			.title("Nova verzija")
			.buttons(MessageDialogButtons::OkCancelCustom("Instaliraj".into(), "Kasnije".into()))
			.show(move |yes| {
				if !yes {
					return;
				}
				tauri::async_runtime::spawn(async move {
					match update.download_and_install(|_, _| {}, || {}).await {
						Ok(()) => handle.restart(),
						Err(e) => log::error!("installing the update: {e}"),
					}
				});
			});
	});

	Ok(())
}

fn setup(app: &mut tauri::App) -> Result<(), Box<dyn std::error::Error>> {
	let handle = app.handle().clone();
	let paths = paths::resolve(&handle)?;
	paths.create()?;

	handle.plugin(
		tauri_plugin_log::Builder::new()
			.clear_targets()
			.target(tauri_plugin_log::Target::new(tauri_plugin_log::TargetKind::Folder {
				path: paths.logs.clone(),
				file_name: Some("sitnis".into()),
			}))
			.target(tauri_plugin_log::Target::new(tauri_plugin_log::TargetKind::Stdout))
			.level(if cfg!(debug_assertions) {
				log::LevelFilter::Debug
			} else {
				log::LevelFilter::Info
			})
			// The HTTP client's own lines name every connection.
			.level_for("reqwest", log::LevelFilter::Warn)
			.level_for("hyper_util", log::LevelFilter::Warn)
			.max_file_size(1_000_000)
			.rotation_strategy(tauri_plugin_log::RotationStrategy::KeepSome(3))
			.build(),
	)?;

	let mut settings: Settings = store::load(&paths.settings_file());
	if settings.wipe_on_start {
		log::info!("forgetting the web view's data");
		wipe(&paths);
		paths.create()?;
		settings.wipe_on_start = false;
		store::save(&paths.settings_file(), &settings)?;
	}

	let ws = store::load::<WindowState>(&paths.window_file()).sane();
	let server = settings.server.as_deref().and_then(|s| Url::parse(s).ok());

	app.manage(AppState {
		paths,
		settings: Mutex::new(settings),
		window: Mutex::new(ws),
		pending_page: Mutex::new(None),
	});

	if let Some(s) = &server {
		allow_server(&handle, s);
	}

	// Started at login: straight to the tray, where there is one.
	let autostarted = std::env::args().any(|a| a == tray::AUTOSTART_ARG);
	let w = build_window(&handle, ws, !autostarted)?;
	track_window(&handle, &w);

	#[cfg(target_os = "linux")]
	configure_webkit(&handle, &w);

	#[cfg(target_os = "macos")]
	mac_menu(&handle)?;

	let in_tray = tray::create(&handle);
	if autostarted {
		if in_tray {
			tray::start_hidden(&handle);
		} else {
			show_main(&handle);
		}
	}

	// sitnis:// links: the one that started the app, and those that reach
	// it later (passed on by a second start, or by macOS).
	{
		use tauri_plugin_deep_link::DeepLinkExt;
		if let Ok(Some(urls)) = handle.deep_link().get_current() {
			for url in &urls {
				links::open(&handle, url);
			}
		}
		let on_link = handle.clone();
		handle.deep_link().on_open_url(move |event| {
			for url in event.urls() {
				links::open(&on_link, &url);
			}
		});
	}

	#[cfg(not(target_os = "linux"))]
	start_updater(&handle)?;

	Ok(())
}

pub fn run() {
	// The program name is the app ID: Wayland desktops match the window to
	// its desktop entry by it (the dash icon), and GLib libraries name
	// their own XDG folders after it. Before GTK starts, which would
	// otherwise take the binary's name.
	#[cfg(target_os = "linux")]
	webkit2gtk::glib::set_prgname(Some(paths::app_id()));

	let builder = tauri::Builder::default();
	// Starting at login on macOS and Windows (autostart.rs; Linux has its
	// own), straight to the tray.
	#[cfg(not(target_os = "linux"))]
	let builder = builder.plugin(
		tauri_plugin_autostart::Builder::new()
			.app_name("Sitniš")
			.args([tray::AUTOSTART_ARG])
			.build(),
	);

	builder
		// A second start brings the open window forward instead.
		.plugin(single_instance())
		.plugin(tauri_plugin_deep_link::init())
		.plugin(tauri_plugin_opener::init())
		.plugin(tauri_plugin_notification::init())
		.plugin(tauri_plugin_dialog::init())
		.invoke_handler(tauri::generate_handler![
			saved_server,
			connect,
			check_server,
			open_server,
			forget_server,
			forget_data,
			app_info,
			show_notification,
			update_tray
		])
		.setup(setup)
		.build(tauri::generate_context!())
		.expect("error while starting Sitniš")
		.run(|_app, _event| {
			// macOS: a click on the Dock icon with the window closed opens it.
			#[cfg(target_os = "macos")]
			if let tauri::RunEvent::Reopen { .. } = _event {
				show_main(_app);
			}
		});
}
