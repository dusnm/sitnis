//! sitnis:// links: `sitnis://<server>/<page>` opens that page of that
//! Sitniš server in the app, e.g. sitnis://sitnis.example.com/inbox for
//! https://sitnis.example.com/inbox. The web app offers them ("Otvori u
//! aplikaciji"); emails keep https links, which webmail would otherwise
//! strip.
//!
//! Any web page can start a link, so one is only ever a page address on a
//! Sitniš server: no credentials, no other scheme, a path the server's own
//! links could have (notify::page_path). A link for the connected server
//! opens at once; with none connected yet it connects, after the usual
//! check that a Sitniš server answers; a link for another server asks
//! first.

use tauri::{AppHandle, Manager, Runtime};
use url::Url;

use crate::{nav, notify, AppState};

pub const SCHEME: &str = "sitnis";

/// What a link asks for.
#[derive(Debug, PartialEq, Eq)]
pub struct Link {
	/// The server's address, as the connect screen would read it.
	pub server: Url,
	/// "host" or "host:port", as the link gives it.
	pub authority: String,
	/// The page: path, query and fragment, e.g. "/register?invite=abc".
	pub page: String,
}

/// Reads a sitnis:// link; None when it isn't one this app opens.
pub fn parse(link: &Url) -> Option<Link> {
	if link.scheme() != SCHEME || !link.username().is_empty() || link.password().is_some() {
		return None;
	}

	let host = link.host_str().filter(|h| !h.is_empty())?;
	let authority = match link.port() {
		Some(port) => format!("{host}:{port}"),
		None => host.to_string(),
	};
	let server = nav::normalize(&authority).ok()?;

	let mut page = if link.path().is_empty() {
		"/".to_string()
	} else {
		link.path().to_string()
	};
	if let Some(q) = link.query() {
		page.push('?');
		page.push_str(q);
	}
	if let Some(f) = link.fragment() {
		page.push('#');
		page.push_str(f);
	}
	notify::page_path(&page)?;

	Some(Link { server, authority, page })
}

/// Whether link is for server: the same host and port, whatever the
/// scheme (a server saved as http:// stays the one its links name).
pub fn same_server(link: &Link, server: &Url) -> bool {
	let host = server.host_str().unwrap_or_default();
	let authority = match server.port() {
		Some(port) => format!("{host}:{port}"),
		None => host.to_string(),
	};

	authority.eq_ignore_ascii_case(&link.authority)
}

/// Opens a link that started the app or reached it.
pub fn open<R: Runtime>(app: &AppHandle<R>, url: &Url) {
	let Some(link) = parse(url) else {
		log::warn!("ignoring a {} link that isn't a page of a Sitniš server", url.scheme());
		return;
	};
	log::info!("link for {}", link.authority);

	let state = app.state::<AppState>();
	match state.server() {
		Some(server) if same_server(&link, &server) => crate::open_page(app, &link.page),
		None => connect(app, link),
		Some(current) => ask(app, link, current),
	}
}

/// Another server than the connected one: switches only when told to.
fn ask<R: Runtime>(app: &AppHandle<R>, link: Link, current: Url) {
	use tauri_plugin_dialog::{DialogExt, MessageDialogButtons};

	crate::show_main(app);
	let handle = app.clone();
	app.dialog()
		.message(format!(
			"Ova veza vodi na Sitniš server {}, a povezani ste sa {}. Da se prebacite na {}? Prijava na {} ostaje sačuvana.",
			link.authority,
			nav::origin(&current),
			link.authority,
			nav::origin(&current)
		))
		.title("Drugi server")
		.buttons(MessageDialogButtons::OkCancelCustom("Prebaci se".into(), "Otkaži".into()))
		.show(move |yes| {
			if yes {
				connect(&handle, link);
			}
		});
}

/// Checks the link's server, makes it the app's, and opens the page.
fn connect<R: Runtime>(app: &AppHandle<R>, link: Link) {
	let handle = app.clone();
	tauri::async_runtime::spawn(async move {
		if let Err(e) = crate::probe(&link.server, &crate::version(&handle)).await {
			use tauri_plugin_dialog::{DialogExt, MessageDialogKind};
			crate::show_main(&handle);
			handle
				.dialog()
				.message(e.message())
				.title("Veza se ne može otvoriti")
				.kind(MessageDialogKind::Error)
				.show(|_| {});
			return;
		}

		crate::use_server(&handle, &link.server);
		crate::show_main(&handle);
		crate::navigate_page(&handle, &link.server, &link.page);
	});
}

#[cfg(test)]
mod tests {
	use super::*;

	fn u(s: &str) -> Url {
		Url::parse(s).unwrap()
	}

	#[test]
	fn reads_a_page_of_a_server() {
		let l = parse(&u("sitnis://sitnis.example.com/register?invite=ab12#kod")).unwrap();
		assert_eq!(l.server.as_str(), "https://sitnis.example.com/");
		assert_eq!(l.authority, "sitnis.example.com");
		assert_eq!(l.page, "/register?invite=ab12#kod");

		let l = parse(&u("sitnis://sitnis.example.com")).unwrap();
		assert_eq!(l.page, "/");

		// What a page address can't hold arrives encoded, as a browser sends it.
		let l = parse(&u("sitnis://sitnis.example.com/a b")).unwrap();
		assert_eq!(l.page, "/a%20b");

		// Local servers are plain http, as on the connect screen.
		let l = parse(&u("sitnis://127.0.0.1:18095/inbox")).unwrap();
		assert_eq!(l.server.as_str(), "http://127.0.0.1:18095/");
		assert_eq!(l.authority, "127.0.0.1:18095");
	}

	#[test]
	fn refuses_anything_else() {
		for bad in [
			"https://sitnis.example.com/inbox",
			"sitnis:inbox",
			"sitnis:///inbox",
			"sitnis://ana:tajna@sitnis.example.com/",
		] {
			let url = match Url::parse(bad) {
				Ok(url) => url,
				Err(_) => continue,
			};
			assert_eq!(parse(&url), None, "{bad}");
		}
	}

	#[test]
	fn knows_the_connected_server_by_host_and_port() {
		let link = parse(&u("sitnis://Sitnis.Example.com/inbox")).unwrap();
		assert!(same_server(&link, &u("https://sitnis.example.com")));
		assert!(same_server(&link, &u("http://sitnis.example.com")));
		assert!(!same_server(&link, &u("https://sitnis.example.com:8443")));
		assert!(!same_server(&link, &u("https://drugi.example.com")));

		let local = parse(&u("sitnis://localhost:18095/")).unwrap();
		assert!(same_server(&local, &u("http://localhost:18095")));
		assert!(!same_server(&local, &u("http://localhost:18096")));
	}
}
