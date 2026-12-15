fn main() {
	// The app's own commands, so capabilities can allow them by name
	// (allow-connect, allow-forget-server, …).
	tauri_build::try_build(
		tauri_build::Attributes::new().app_manifest(tauri_build::AppManifest::new().commands(&[
			"saved_server",
			"connect",
			"check_server",
			"open_server",
			"forget_server",
			"forget_data",
			"app_info",
			"show_notification",
			"update_tray",
		])),
	)
	.expect("failed to run tauri-build");
}
