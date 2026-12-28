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
        "account_email",
        "list_accounts",
        "switch_account",
        "add_account",
        "remove_account",
        "can_cancel",
        "cancel_account",
    ]);
    tauri_build::try_build(tauri_build::Attributes::new().app_manifest(manifest))
        .expect("failed to run the Tauri build script");
}
