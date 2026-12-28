//! The tray icon, on the systems that have one. macOS keeps the app in the Dock,
//! so it adds nothing to the menu bar.

use std::sync::atomic::Ordering;

use tauri::{menu::Menu, tray::TrayIconBuilder, AppHandle, Manager};

use super::{menu::item, State};

pub(crate) fn add(app: &AppHandle) -> tauri::Result<()> {
    let tray_menu = Menu::with_items(
        app,
        &[
            &item(app, "show", "Show Remote")?,
            &item(app, "add-account", "Add Account…")?,
            &item(app, "quit", "Quit")?,
        ],
    )?;
    // Above "Quit". The tray is the only menu some Linux desktops show.
    tray_menu.insert(&item(app, "check-updates", "Check for Updates…")?, 2)?;
    let mut tray = TrayIconBuilder::new().tooltip("Remote").menu(&tray_menu);
    if let Some(icon) = app.default_window_icon() {
        tray = tray.icon(icon.clone());
    }
    match tray.build(app) {
        Ok(_) => app.state::<State>().tray.store(true, Ordering::Relaxed),
        Err(error) => eprintln!("no tray icon: {error}"),
    }
    Ok(())
}
