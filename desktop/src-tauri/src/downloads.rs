//! Files the page downloads (exports, the data export ZIP) go to the
//! user's Downloads folder, under the name the page gave them, never over
//! an existing file.

use std::path::{Path, PathBuf};

/// A safe file name: no folders, no characters Windows refuses; a
/// fallback when nothing is left.
pub fn file_name(suggested: Option<&str>) -> String {
	let raw = suggested.unwrap_or("").rsplit(['/', '\\']).next().unwrap_or("");
	let cleaned: String = raw
		.chars()
		.map(|c| if c.is_control() || r#"<>:"|?*"#.contains(c) { '_' } else { c })
		.collect();
	let trimmed = cleaned.trim().trim_matches('.').trim();

	if trimmed.is_empty() {
		"preuzimanje".to_string()
	} else {
		trimmed.to_string()
	}
}

/// dir/name, or dir/"name (2).ext", "name (3).ext", … when taken.
pub fn unique(dir: &Path, name: &str, exists: impl Fn(&Path) -> bool) -> PathBuf {
	let first = dir.join(name);
	if !exists(&first) {
		return first;
	}

	let (stem, ext) = match name.rfind('.') {
		Some(i) if i > 0 => (&name[..i], &name[i..]),
		_ => (name, ""),
	};

	(2..)
		.map(|n| dir.join(format!("{stem} ({n}){ext}")))
		.find(|p| !exists(p))
		.expect("an unused name")
}

#[cfg(test)]
mod tests {
	use super::*;
	use std::collections::HashSet;

	#[test]
	fn cleans_names() {
		assert_eq!(file_name(Some("stavke-2026-12.csv")), "stavke-2026-12.csv");
		assert_eq!(file_name(Some("../../etc/passwd")), "passwd");
		assert_eq!(file_name(Some(r"C:\x\izvoz.zip")), "izvoz.zip");
		assert_eq!(file_name(Some("a<b>:c?.pdf")), "a_b__c_.pdf");
		assert_eq!(file_name(Some("..")), "preuzimanje");
		assert_eq!(file_name(None), "preuzimanje");
		assert_eq!(file_name(Some("Računi decembar.pdf")), "Računi decembar.pdf");
	}

	#[test]
	fn never_overwrites() {
		let dir = Path::new("/d");
		let taken: HashSet<PathBuf> = ["/d/izvoz.csv", "/d/izvoz (2).csv", "/d/README"]
			.iter()
			.map(PathBuf::from)
			.collect();
		let exists = |p: &Path| taken.contains(p);

		assert_eq!(unique(dir, "novo.csv", exists), PathBuf::from("/d/novo.csv"));
		assert_eq!(unique(dir, "izvoz.csv", exists), PathBuf::from("/d/izvoz (3).csv"));
		assert_eq!(unique(dir, "README", exists), PathBuf::from("/d/README (2)"));
	}
}
