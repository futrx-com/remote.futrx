//! The commands the two pages can call. Which page may call which is set by
//! `capabilities/connect.json` and `window::open`.

use tauri::{AppHandle, Manager, Url, WebviewWindow};
use tauri_plugin_notification::NotificationExt;

use crate::{server, shell, window};

/// Long alerts are cut by the system anyway.
const MAX_TEXT: usize = 500;

#[tauri::command]
pub fn saved_server(app: AppHandle) -> Option<String> {
    let directory = app.path().app_config_dir().ok()?;
    server::load(&directory).map(|url| url.origin().ascii_serialization())
}

/// Checks the server, remembers it and swaps the connect screen for the
/// workspace. Async, because creating a window from a blocking command hangs
/// on Windows.
#[tauri::command]
pub async fn connect(app: AppHandle, address: String) -> Result<(), String> {
    let server = server::parse(&address)?;
    let overlay = server::check(&server).await?;
    let directory = app
        .path()
        .app_config_dir()
        .map_err(|error| error.to_string())?;
    server::save(&directory, &server).map_err(|error| error.to_string())?;
    if app.get_webview_window(window::MAIN).is_none() {
        shell::enter(&app, server, overlay).map_err(|error| error.to_string())?;
    }
    if let Some(connect) = app.get_webview_window("connect") {
        let _ = connect.close();
    }
    Ok(())
}

#[tauri::command]
pub fn notify(app: AppHandle, title: String, body: String) -> Result<(), String> {
    app.notification()
        .builder()
        .title(shorten(title))
        .body(shorten(body))
        .show()
        .map_err(|error| error.to_string())
}

fn shorten(text: String) -> String {
    text.chars().take(MAX_TEXT).collect()
}

/// Shows the unread count on the dock or taskbar icon, where the system has
/// one. Windows has no count badge.
#[tauri::command]
pub fn set_badge(window: WebviewWindow, count: u32) {
    let _ = window.set_badge_count((count > 0).then_some(i64::from(count)));
}

#[tauri::command]
pub fn open_external(app: AppHandle, url: String) -> Result<(), String> {
    let url = Url::parse(&url).map_err(|error| error.to_string())?;
    window::open_external(&app, &url);
    Ok(())
}

#[tauri::command]
pub fn change_server(app: AppHandle) {
    shell::change_server(&app);
}
