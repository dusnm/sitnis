//! System notifications: the inbox's news while the app is open, and
//! finished downloads.
//!
//! - Linux: the Desktop Notifications Specification over D-Bus, the
//!   service libnotify talks to (GNOME Shell, KDE Plasma, dunst, mako, …),
//!   via notify-rust. The desktop-entry hint names the app's entry, so the
//!   desktop shows its icon and lists it in its notification settings; a
//!   click (the "default" action) opens what the notification is about.
//!   Tauri's notification plugin sends no hints and reports no clicks to
//!   Rust, so it isn't used here.
//! - Windows (toasts) and macOS (Notification Center): Tauri's
//!   notification plugin, which knows each system's quirks.

use tauri::{AppHandle, Runtime};

/// The longest title and body shown; the server's texts are far shorter.
const MAX_TITLE: usize = 120;
const MAX_BODY: usize = 400;

/// What a click on a notification does.
pub type OnClick = Box<dyn FnOnce() + Send + 'static>;

/// s cut to at most max characters, with an ellipsis when cut, and
/// control characters (newlines included) as spaces.
pub fn clip(s: &str, max: usize) -> String {
	let s: String = s.chars().map(|c| if c.is_control() { ' ' } else { c }).collect();
	let s = s.trim();
	if s.chars().count() <= max {
		return s.to_string();
	}

	let mut out: String = s.chars().take(max.saturating_sub(1)).collect();
	out.truncate(out.trim_end().len());
	out.push('…');
	out
}

/// path when it is a page of the server: a path from its root ("/inbox",
/// "/files#podaci"), never another site ("//evil.example", "https://…").
pub fn page_path(path: &str) -> Option<&str> {
	let ok = path.starts_with('/')
		&& !path.starts_with("//")
		&& path.len() <= 512
		&& !path.chars().any(|c| c == '\\' || c.is_control() || c.is_whitespace());

	ok.then_some(path)
}

/// Shows a notification; on_click runs when it is clicked, where the
/// system tells the app (Linux).
pub fn show<R: Runtime>(app: &AppHandle<R>, title: &str, body: &str, on_click: Option<OnClick>) {
	let title = clip(title, MAX_TITLE);
	let body = clip(body, MAX_BODY);

	#[cfg(target_os = "linux")]
	{
		let _ = app;
		linux(title, body, on_click);
	}

	#[cfg(not(target_os = "linux"))]
	{
		use tauri_plugin_notification::NotificationExt;
		let _ = on_click;
		let mut b = app.notification().builder().title(title);
		if !body.is_empty() {
			b = b.body(body);
		}
		if let Err(e) = b.show() {
			log::warn!("notification: {e}");
		}
	}
}

#[cfg(target_os = "linux")]
fn linux(title: String, body: String, on_click: Option<OnClick>) {
	use notify_rust::{Hint, Notification, Timeout, Urgency};

	// Sending and waiting for a click both block: a thread of its own,
	// which ends when the notification is clicked or closed.
	let spawned = std::thread::Builder::new().name("notification".into()).spawn(move || {
		let mut n = Notification::new();
		n.appname("Sitniš")
			.summary(&title)
			.body(&body)
			.hint(Hint::DesktopEntry(crate::paths::app_id().into()))
			.urgency(Urgency::Normal)
			.timeout(Timeout::Default);
		if on_click.is_some() {
			// The spec's action for a click on the notification itself.
			n.action("default", "Otvori");
		}

		match n.show() {
			Ok(handle) => {
				if let Some(click) = on_click {
					handle.wait_for_action(move |action| {
						if action == "default" {
							click();
						}
					});
				}
			}
			Err(e) => log::warn!("notification: {e}"),
		}
	});

	if let Err(e) = spawned {
		log::warn!("notification thread: {e}");
	}
}

#[cfg(test)]
mod tests {
	use super::*;

	#[test]
	fn clips_long_texts_and_flattens_lines() {
		assert_eq!(clip("  Vaši podaci su spremni ", 120), "Vaši podaci su spremni");
		assert_eq!(clip("prvi\nred\tdrugi", 120), "prvi red drugi");
		assert_eq!(clip("Mesečni izveštaj", 8), "Mesečni…");
		assert_eq!(clip("abc", 3), "abc");
		assert_eq!(clip("", 5), "");
	}

	/// Sends a real notification to this session's notification service:
	/// cargo test -- --ignored shows_a_notification
	#[cfg(target_os = "linux")]
	#[test]
	#[ignore = "shows a notification on the desktop"]
	fn shows_a_notification() {
		linux("Sitniš: proba obaveštenja".into(), "Ovo je test iz cargo testa.".into(), None);
		std::thread::sleep(std::time::Duration::from_secs(2));
	}

	#[test]
	fn only_the_servers_own_pages() {
		for ok in ["/inbox", "/expenses/0193-ab", "/files#podaci", "/whats-new?x=1"] {
			assert_eq!(page_path(ok), Some(ok), "{ok}");
		}
		for bad in [
			"",
			"inbox",
			"//evil.example/x",
			"https://evil.example/",
			"/\\evil.example",
			"/a b",
			"/a\nb",
			"javascript:alert(1)",
		] {
			assert_eq!(page_path(bad), None, "{bad}");
		}
	}
}
