//! The commands the two pages can call. Which page may call which is set by
//! `capabilities/connect.json` and `window::open`. Each acts for the account of
//! the window that calls it.

use tauri::{AppHandle, Manager, Url, WebviewWindow};
use tauri_plugin_notification::NotificationExt;

use crate::{server, shell, window};

/// Long alerts are cut by the system anyway.
const MAX_TEXT: usize = 500;

#[tauri::command]
pub fn saved_server(window: WebviewWindow) -> Option<String> {
    shell::account_server(window.app_handle(), window.label())
}

/// Checks the server, remembers it and takes the window there. Async, so that
/// a slow server does not freeze the window.
#[tauri::command]
pub async fn connect(window: WebviewWindow, address: String) -> Result<(), String> {
    let server = server::parse(&address)?;
    server::check(&server).await?;
    let (app, label) = (window.app_handle(), window.label());
    if shell::server(app, label).is_none() {
        shell::enter(app, label, server).map_err(|error| error.to_string())?;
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
    shell::set_badge(&window, count);
}

#[tauri::command]
pub fn account_email(window: WebviewWindow, email: String) {
    shell::set_email(window.app_handle(), window.label(), &shorten(email));
}

#[tauri::command]
pub fn open_external(app: AppHandle, url: String) -> Result<(), String> {
    let url = Url::parse(&url).map_err(|error| error.to_string())?;
    window::open_external(&app, &url);
    Ok(())
}

/// Offers the other accounts. Named for the one server the app once had, which
/// servers' pages may still ask for.
#[tauri::command]
pub fn change_server(window: WebviewWindow) -> Result<(), String> {
    shell::choose_account(&window).map_err(|error| error.to_string())
}
