//! The tray icon, so the app keeps running with its window closed: the
//! inbox's notifications go on arriving (notify.rs). Closing the window
//! hides it; the tray's menu opens it again, goes straight to the common
//! pages, switches notifications and starting at login, or quits.
//!
//! - Linux: a StatusNotifierItem through libayatana-appindicator, shown by
//!   KDE Plasma, Ubuntu's and other GNOMEs with the AppIndicator extension,
//!   Xfce, Cinnamon, waybar, … Stock GNOME has no tray: there, and where
//!   the library is missing, closing the window quits as before, so the
//!   app never keeps running out of sight. That is checked at each close,
//!   since a tray can come and go (an extension turned on later).
//! - Windows: the notification area; a click opens the window.
//! - macOS: the menu bar, beside the usual Dock icon.
//!
//! The web app tells the tray its unread count and whether notifications
//! are on (the update_tray command); the menu shows them.

use std::time::Duration;

use tauri::menu::{CheckMenuItem, Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::TrayIconBuilder;
use tauri::{AppHandle, Manager, Wry};

const ID: &str = "main";
const OPEN: &str = "open";
const SCAN: &str = "scan";
const ADD: &str = "add";
const INBOX: &str = "inbox";
const NOTIFICATIONS: &str = "notifications";
const AUTOSTART: &str = "autostart";
const QUIT: &str = "quit";

/// The argument the login item starts the app with: straight to the tray.
pub const AUTOSTART_ARG: &str = "--autostart";

/// The menu items that change.
struct Items {
	inbox: MenuItem<Wry>,
	notifications: CheckMenuItem<Wry>,
}

/// Puts the icon in the tray, where there can be one. Reports whether it
/// did.
pub fn create(app: &AppHandle) -> bool {
	if !library() {
		log::info!("no tray: libayatana-appindicator is not installed");
		return false;
	}

	match build(app) {
		Ok(()) => true,
		Err(e) => {
			log::warn!("tray icon: {e}");
			false
		}
	}
}

fn build(app: &AppHandle) -> tauri::Result<()> {
	let inbox = MenuItem::with_id(app, INBOX, "Obaveštenja", true, None::<&str>)?;
	// Off until the web app says how it's set (it keeps the choice).
	let notifications = CheckMenuItem::with_id(app, NOTIFICATIONS, "Obaveštenja na računaru", false, false, None::<&str>)?;
	let autostart_on = crate::autostart::enabled(app);
	let autostart = CheckMenuItem::with_id(app, AUTOSTART, "Pokreni pri prijavi", true, autostart_on, None::<&str>)?;

	let menu = Menu::with_items(
		app,
		&[
			&MenuItem::with_id(app, OPEN, "Otvori Sitniš", true, None::<&str>)?,
			&PredefinedMenuItem::separator(app)?,
			&MenuItem::with_id(app, SCAN, "Skeniraj račun", true, None::<&str>)?,
			&MenuItem::with_id(app, ADD, "Dodaj trošak", true, None::<&str>)?,
			&inbox,
			&PredefinedMenuItem::separator(app)?,
			&notifications,
		],
	)?;
	// In the Flatpak the login item would start the binary outside the
	// sandbox; Flatpak apps start at login through the desktop's settings.
	if !in_flatpak() {
		menu.append(&autostart)?;
	}
	menu.append(&PredefinedMenuItem::separator(app)?)?;
	menu.append(&MenuItem::with_id(app, QUIT, "Izađi", true, None::<&str>)?)?;

	app.manage(Items {
		inbox,
		notifications: notifications.clone(),
	});

	let mut b = TrayIconBuilder::with_id(ID)
		.tooltip("Sitniš")
		.menu(&menu)
		// Windows and macOS: a click opens the window, the menu is on the
		// other button. (Linux trays always show the menu.)
		.show_menu_on_left_click(false)
		.on_menu_event(move |app, event| match event.id().as_ref() {
			OPEN => crate::show_main(app),
			SCAN => crate::open_page(app, "/scan"),
			ADD => crate::open_page(app, "/expenses/new"),
			INBOX => crate::open_page(app, "/inbox"),
			NOTIFICATIONS => set_notifications(app, &notifications),
			AUTOSTART => set_autostart(app, &autostart),
			QUIT => crate::quit(app),
			_ => {}
		})
		.on_tray_icon_event(|tray, event| {
			use tauri::tray::{MouseButton, MouseButtonState, TrayIconEvent};
			if let TrayIconEvent::Click {
				button: MouseButton::Left,
				button_state: MouseButtonState::Up,
				..
			} = event
			{
				crate::show_main(tray.app_handle());
			}
		});
	if let Some(icon) = app.default_window_icon() {
		b = b.icon(icon.clone());
	}

	b.build(app)?;
	Ok(())
}

/// The web app's switch, from the tray: it keeps the choice, and answers
/// with update_tray. Without the web app (the connect screen is up) the
/// item goes back as it was.
fn set_notifications(app: &AppHandle, item: &CheckMenuItem<Wry>) {
	let on = item.is_checked().unwrap_or(false);
	let js = format!("window.__sitnisSetNotifications && window.__sitnisSetNotifications({on})");
	if !crate::eval_on_server(app, &js) {
		let _ = item.set_checked(!on);
	}
}

fn set_autostart(app: &AppHandle, item: &CheckMenuItem<Wry>) {
	let on = item.is_checked().unwrap_or(false);
	if let Err(e) = crate::autostart::set(app, on) {
		log::warn!("starting at login: {e}");
		let _ = item.set_checked(!on);
	}
}

/// What the web app reports: unread notifications, and whether system
/// notifications are on (None: it can't show them).
pub fn update(app: &AppHandle, unread: u32, notifications: Option<bool>) {
	let Some(items) = app.try_state::<Items>() else {
		return;
	};

	let label = if unread == 0 {
		"Obaveštenja".to_string()
	} else {
		format!("Obaveštenja ({unread})")
	};
	let _ = items.inbox.set_text(label);
	let _ = items.notifications.set_enabled(notifications.is_some());
	let _ = items.notifications.set_checked(notifications.unwrap_or(false));

	if let Some(tray) = app.tray_by_id(ID) {
		let _ = tray.set_tooltip(Some(tooltip(unread)));
	}
}

/// "Sitniš", or with the unread count: "Sitniš · 3 nepročitana".
pub fn tooltip(unread: u32) -> String {
	if unread == 0 {
		return "Sitniš".into();
	}

	let (d, dd) = (unread % 10, unread % 100);
	let word = if d == 1 && dd != 11 {
		"nepročitano"
	} else if (2..=4).contains(&d) && !(12..=14).contains(&dd) {
		"nepročitana"
	} else {
		"nepročitanih"
	};
	format!("Sitniš · {unread} {word}")
}

/// Whether closing the window should leave the app running in the tray:
/// the icon is there and, on Linux, something shows it.
pub fn keeps_running(app: &AppHandle) -> bool {
	app.tray_by_id(ID).is_some() && host()
}

/// Started at login: the window stays hidden in the tray. A tray may only
/// come up after the app (both start at login), so it waits a little for
/// one; with none, it shows the window after all.
pub fn start_hidden(app: &AppHandle) {
	let app = app.clone();
	std::thread::spawn(move || {
		for _ in 0..20 {
			if keeps_running(&app) {
				return;
			}
			std::thread::sleep(Duration::from_millis(500));
		}
		log::info!("started at login, but no tray: showing the window");
		crate::show_main(&app);
	});
}

fn in_flatpak() -> bool {
	cfg!(target_os = "linux") && std::env::var_os("FLATPAK_ID").is_some()
}

/// Linux: the tray library is installed. Checked first, as it panics when
/// asked to load and it isn't (libappindicator-sys).
#[cfg(target_os = "linux")]
fn library() -> bool {
	[
		"libayatana-appindicator3.so.1",
		"libappindicator3.so.1",
		"libayatana-appindicator3.so",
		"libappindicator3.so",
	]
	.iter()
	// SAFETY: loading a system library, whose initialisers are the
	// same the tray would run when loading it itself.
	.any(|name| unsafe { libloading::Library::new(name) }.is_ok())
}

#[cfg(not(target_os = "linux"))]
fn library() -> bool {
	true
}

/// Linux: a tray is running in this session (the StatusNotifierWatcher
/// that tray icons register with).
#[cfg(target_os = "linux")]
fn host() -> bool {
	use webkit2gtk::gio;
	use webkit2gtk::glib::{ToVariant, VariantTy};

	let Ok(bus) = gio::bus_get_sync(gio::BusType::Session, None::<&gio::Cancellable>) else {
		return false;
	};
	let reply = bus.call_sync(
		Some("org.freedesktop.DBus"),
		"/org/freedesktop/DBus",
		"org.freedesktop.DBus",
		"NameHasOwner",
		Some(&("org.kde.StatusNotifierWatcher",).to_variant()),
		Some(VariantTy::new("(b)").expect("valid type")),
		gio::DBusCallFlags::NONE,
		1000,
		None::<&gio::Cancellable>,
	);

	reply.ok().and_then(|v| v.get::<(bool,)>()).is_some_and(|(owned,)| owned)
}

#[cfg(not(target_os = "linux"))]
fn host() -> bool {
	true
}

#[cfg(test)]
mod tests {
	use super::*;

	#[test]
	fn counts_unread_in_serbian() {
		assert_eq!(tooltip(0), "Sitniš");
		assert_eq!(tooltip(1), "Sitniš · 1 nepročitano");
		assert_eq!(tooltip(3), "Sitniš · 3 nepročitana");
		assert_eq!(tooltip(5), "Sitniš · 5 nepročitanih");
		assert_eq!(tooltip(11), "Sitniš · 11 nepročitanih");
		assert_eq!(tooltip(12), "Sitniš · 12 nepročitanih");
		assert_eq!(tooltip(21), "Sitniš · 21 nepročitano");
		assert_eq!(tooltip(22), "Sitniš · 22 nepročitana");
	}
}
