//! Which addresses the window may show, and reading a server address as
//! typed. Pure functions, so they're tested without a window.

use url::Url;

/// The origins the bundled connect screen is served from: tauri://localhost
/// on Linux and macOS, http(s)://tauri.localhost on Windows.
fn is_app(url: &Url) -> bool {
	match url.scheme() {
		"tauri" => url.host_str() == Some("localhost"),
		"http" | "https" => url.host_str() == Some("tauri.localhost"),
		_ => false,
	}
}

/// Whether two URLs share scheme, host and port.
fn same_origin(a: &Url, b: &Url) -> bool {
	a.origin() == b.origin()
}

/// Whether the main window may show url. app is where the connect screen
/// is served from: the app's own address, or in development (tauri dev)
/// the CLI's local server. server is the chosen Sitniš server, if any.
/// The connect screen and the server stay in the window; about:blank too.
/// A blob: URL counts as its creator's origin (exports are blob links).
/// Anything else opens in the system browser.
pub fn is_internal(url: &Url, app: &Url, server: Option<&Url>) -> bool {
	if is_app(url) || same_origin(url, app) || url.as_str() == "about:blank" {
		return true;
	}

	let target = if url.scheme() == "blob" {
		match Url::parse(url.path()) {
			Ok(inner) => inner,
			Err(_) => return false,
		}
	} else {
		url.clone()
	};

	matches!(server, Some(s) if same_origin(&target, s))
}

/// Why an address can't be a server.
#[derive(Debug, PartialEq, Eq)]
pub enum AddressError {
	Empty,
	Invalid,
	/// Only http and https.
	Scheme,
}

impl AddressError {
	/// What the connect screen says.
	pub fn message(&self) -> &'static str {
		match self {
			AddressError::Empty => "Upišite adresu servera.",
			AddressError::Invalid => "To nije ispravna adresa.",
			AddressError::Scheme => "Adresa mora počinjati sa https:// ili http://.",
		}
	}
}

/// Reads a server address as typed ("sitnis.example.com",
/// "https://sitnis.example.com/home", "localhost:8080") into its origin,
/// e.g. https://sitnis.example.com. Without a scheme, https; except for
/// localhost and 127.0.0.1, which are usually plain http.
pub fn normalize(input: &str) -> Result<Url, AddressError> {
	let s = input.trim();
	if s.is_empty() {
		return Err(AddressError::Empty);
	}

	let with_scheme = if s.contains("://") {
		s.to_string()
	} else {
		let host = s.split(['/', ':']).next().unwrap_or("");
		let local = host == "localhost" || host == "127.0.0.1" || host == "[::1]";
		format!("{}://{s}", if local { "http" } else { "https" })
	};

	let url = Url::parse(&with_scheme).map_err(|_| AddressError::Invalid)?;
	if url.scheme() != "http" && url.scheme() != "https" {
		return Err(AddressError::Scheme);
	}

	if url.host_str().is_none_or(str::is_empty) || !url.username().is_empty() || url.password().is_some() {
		return Err(AddressError::Invalid);
	}

	// Just the origin: scheme, host and port.
	Url::parse(&url.origin().ascii_serialization()).map_err(|_| AddressError::Invalid)
}

/// The origin as a string without a trailing slash, for display and as a
/// base for paths.
pub fn origin(url: &Url) -> String {
	url.origin().ascii_serialization()
}

#[cfg(test)]
mod tests {
	use super::*;

	fn u(s: &str) -> Url {
		Url::parse(s).unwrap()
	}

	#[test]
	fn keeps_the_app_and_the_server_inside() {
		let server = u("https://sitnis.example.com");
		let s = Some(&server);
		let app = u("tauri://localhost/");

		for inside in [
			"tauri://localhost/index.html",
			"http://tauri.localhost/index.html?change=1",
			"https://tauri.localhost/",
			"about:blank",
			"https://sitnis.example.com/home",
			"https://sitnis.example.com/expenses?min=3000",
			"blob:https://sitnis.example.com/6c1f8f8e-0000-4000-8000-000000000000",
		] {
			assert!(is_internal(&u(inside), &app, s), "{inside}");
		}

		for outside in [
			"https://github.com/dusnm/sitnis/releases",
			"http://sitnis.example.com/home",
			"https://sitnis.example.com:8443/home",
			"https://evil.example.com/",
			"https://sitnis.example.com.evil.com/",
			"mailto:someone@example.com",
			"blob:https://evil.example.com/x",
			"file:///etc/passwd",
		] {
			assert!(!is_internal(&u(outside), &app, s), "{outside}");
		}
	}

	#[test]
	fn without_a_server_only_the_app() {
		let app = u("tauri://localhost/");
		assert!(is_internal(&u("tauri://localhost/"), &app, None));
		assert!(!is_internal(&u("https://sitnis.example.com/"), &app, None));
	}

	#[test]
	fn in_development_the_dev_server_is_the_app() {
		let dev = u("http://localhost:1430/");
		assert!(is_internal(&u("http://localhost:1430/index.html?change=1"), &dev, None));
		assert!(!is_internal(&u("http://localhost:1431/"), &dev, None));
		assert!(!is_internal(&u("https://github.com/"), &dev, None));
	}

	#[test]
	fn reads_addresses_as_typed() {
		for (typed, want) in [
			("sitnis.example.com", "https://sitnis.example.com/"),
			("  https://sitnis.example.com/home?x=1 ", "https://sitnis.example.com/"),
			("HTTPS://Sitnis.Example.com", "https://sitnis.example.com/"),
			("http://192.168.1.10:8080/", "http://192.168.1.10:8080/"),
			("localhost:18095", "http://localhost:18095/"),
			("127.0.0.1:18095/login", "http://127.0.0.1:18095/"),
			("sitnis.example.com:8443", "https://sitnis.example.com:8443/"),
			("https://sitnis.example.com:443", "https://sitnis.example.com/"),
		] {
			assert_eq!(normalize(typed).map(|u| u.to_string()), Ok(want.to_string()), "{typed}");
		}

		assert_eq!(normalize("   "), Err(AddressError::Empty));
		assert_eq!(normalize("ftp://sitnis.example.com"), Err(AddressError::Scheme));
		assert_eq!(normalize("https://"), Err(AddressError::Invalid));
		assert_eq!(normalize("https://user:pw@sitnis.example.com"), Err(AddressError::Invalid));
	}

	#[test]
	fn origin_has_no_trailing_slash() {
		assert_eq!(origin(&u("https://sitnis.example.com/")), "https://sitnis.example.com");
		assert_eq!(origin(&u("http://localhost:18095/x")), "http://localhost:18095");
	}
}
