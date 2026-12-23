fn main() {
    // Listing the commands gives each one an `allow-…` permission, so a page
    // can call only what a capability grants it.
    let manifest = tauri_build::AppManifest::new().commands(&[
        "saved_server",
        "connect",
        "notify",
        "set_badge",
        "open_external",
        "change_server",
    ]);
    tauri_build::try_build(tauri_build::Attributes::new().app_manifest(manifest))
        .expect("failed to run the Tauri build script");
}
