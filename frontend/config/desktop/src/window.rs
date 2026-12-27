//! The app's windows, one for each account: the bundled connect screen, then
//! the server's web UI. What that may call, and where its links, new windows
//! and downloads go.

use std::path::{Path, PathBuf};

use tauri::{
    ipc::CapabilityBuilder,
    utils::config::{BackgroundThrottlingPolicy, Color},
    webview::{DownloadEvent, NewWindowResponse},
    AppHandle, Manager, Theme, Url, WebviewUrl, WebviewWindowBuilder,
};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;

use crate::{accounts, server, shell};

/// Everything the server's page may ask of this computer.
const REMOTE_PERMISSIONS: [&str; 9] = [
    "allow-account-email",
    "allow-list-accounts",
    "allow-switch-account",
    "allow-add-account",
    "allow-remove-account",
    "allow-notify",
    "allow-set-badge",
    "allow-open-external",
    "allow-change-server",
];

/// Makes room on the server's page for the macOS window buttons, and lets its
/// headers drag the window.
#[cfg(target_os = "macos")]
const TITLEBAR_SCRIPT: &str = concat!(
    "const TITLEBAR_CSS = `",
    include_str!("titlebar.css"),
    "`;",
    include_str!("titlebar.js")
);

/// The logo shown over the server's page until it can be used.
const SPLASH_SCRIPT: &str = concat!(
    "const SPLASH_CSS = `",
    include_str!("splash.css"),
    "`;",
    include_str!("splash.js")
);

/// Opens applications in a panel over the server's page.
const POPUP_SCRIPT: &str = concat!(
    "const POPUP_CSS = `",
    include_str!("popup.css"),
    "`;",
    include_str!("popup.js")
);

/// Has the page reconnect after the computer sleeps.
const RESUME_SCRIPT: &str = include_str!("resume.js");

/// Adds "Switch account" to the server's page and reports who is signed in.
const ACCOUNTS_SCRIPT: &str = concat!(
    "const ACCOUNTS_CSS = `",
    include_str!("accounts.css"),
    "`;",
    include_str!("accounts.js")
);

/// Creates account `id`'s window on the bundled connect screen, which takes it
/// to the account's server if there is one.
pub fn create(app: &AppHandle, id: u32, visible: bool) -> tauri::Result<()> {
    let label = accounts::label(id);
    let downloads = app.clone();
    let builder = WebviewWindowBuilder::new(app, &label, WebviewUrl::App("index.html".into()))
        .title("Remote")
        .inner_size(1280.0, 820.0)
        .min_inner_size(480.0, 520.0)
        .center()
        .visible(visible)
        .focused(visible)
        // The web UI handles dropped files itself.
        .disable_drag_drop_handler()
        // A hidden window has to keep its socket, or alerts stop.
        .background_throttling(BackgroundThrottlingPolicy::Disabled)
        .on_navigation(|url| {
            matches!(
                url.scheme(),
                "tauri" | "https" | "http" | "about" | "blob" | "data"
            )
        })
        .on_new_window({
            let app = app.clone();
            let label = label.clone();
            move |url, _| new_window(&app, &label, &url)
        })
        .on_download(move |_, event| {
            download(&downloads, event);
            true
        })
        .initialization_script(RESUME_SCRIPT)
        .initialization_script(SPLASH_SCRIPT)
        .initialization_script(POPUP_SCRIPT)
        .initialization_script(ACCOUNTS_SCRIPT);
    // The first account keeps the default store, and its sign-in with it.
    let builder = own_store(app, builder, id)?;
    #[cfg(target_os = "macos")]
    let builder = builder
        .title_bar_style(tauri::TitleBarStyle::Overlay)
        .hidden_title(true)
        .traffic_light_position(tauri::LogicalPosition::new(18.0, 25.0))
        .initialization_script(TITLEBAR_SCRIPT);
    let window = builder.build()?;
    // The webview is white until its first paint.
    if window.theme().is_ok_and(|theme| theme == Theme::Dark) {
        let _ = window.set_background_color(Some(Color(16, 17, 20, 255)));
    }
    // The menu is for the workspace, or for leaving this screen for an account
    // already there. macOS has one for the whole app.
    #[cfg(not(target_os = "macos"))]
    if !shell::has_accounts(app) {
        let _ = window.hide_menu();
    }
    Ok(())
}

/// Gives every account after the first its own cookies, so that two accounts
/// on one server can both stay signed in.
fn own_store<'a>(
    app: &AppHandle,
    builder: WebviewWindowBuilder<'a, tauri::Wry, AppHandle>,
    id: u32,
) -> tauri::Result<WebviewWindowBuilder<'a, tauri::Wry, AppHandle>> {
    if id == 1 {
        return Ok(builder);
    }
    // macOS names a store by number (from macOS 14), the others by folder.
    #[cfg(target_os = "macos")]
    let builder = {
        let _ = app;
        let mut store = *b"remote-acct-0000";
        store[12..].copy_from_slice(&id.to_be_bytes());
        builder.data_store_identifier(store)
    };
    #[cfg(not(target_os = "macos"))]
    let builder = builder.data_directory(
        app.path()
            .app_local_data_dir()?
            .join("accounts")
            .join(id.to_string()),
    );
    Ok(builder)
}

/// Takes the window called `label` to `server`, at `path`.
pub fn open(app: &AppHandle, label: &str, server: &Url, path: &str) -> tauri::Result<()> {
    // Granted to this origin in this account's window only. A grant cannot be
    // taken back, so a label is never given to another server.
    let capability = REMOTE_PERMISSIONS.iter().fold(
        CapabilityBuilder::new(format!("server-{label}"))
            .local(false)
            .remote(format!("{}/*", server.origin().ascii_serialization()))
            .window(label),
        |capability, permission| capability.permission(*permission),
    );
    // For the drag regions of the macOS title bar overlay.
    let capability = capability
        .permission("core:window:allow-start-dragging")
        .permission("core:window:allow-internal-toggle-maximize");
    app.add_capability(capability)?;

    let Some(window) = app.get_webview_window(label) else {
        return Ok(());
    };
    #[cfg(not(target_os = "macos"))]
    let _ = window.show_menu();
    window.navigate(server.join(path).unwrap_or_else(|_| server.clone()))
}

/// The server's own pages open in the app; other links go to the browser.
fn new_window(app: &AppHandle, label: &str, url: &Url) -> NewWindowResponse<tauri::Wry> {
    let owned = shell::server(app, label).is_some_and(|server| server::owns(&server, url));
    if url.scheme() == "about" || owned {
        return NewWindowResponse::Allow;
    }
    open_external(app, url);
    NewWindowResponse::Deny
}

/// Hands a web or mail link to the system. Other schemes are ignored.
pub fn open_external(app: &AppHandle, url: &Url) {
    if !matches!(url.scheme(), "https" | "http" | "mailto") {
        return;
    }
    if let Err(error) = app.opener().open_url(url.as_str(), None::<&str>) {
        eprintln!("could not open a link: {error}");
    }
}

/// Saves into the Downloads folder without replacing a file, then says so.
fn download(app: &AppHandle, event: DownloadEvent<'_>) {
    match event {
        DownloadEvent::Requested { destination, .. } => {
            // A Linux account without user folders names no Downloads folder,
            // and the file would land in the working directory.
            let directory = app
                .path()
                .download_dir()
                .or_else(|_| app.path().home_dir().map(|home| home.join("Downloads")));
            if let Ok(directory) = directory {
                if let Err(error) = std::fs::create_dir_all(&directory) {
                    eprintln!("could not create the Downloads folder: {error}");
                }
                let name = destination
                    .file_name()
                    .map(|name| name.to_string_lossy().into_owned())
                    .unwrap_or_else(|| "download".into());
                *destination = free_path(&directory, &name);
            }
        }
        DownloadEvent::Finished { success, .. } => {
            let body = if success {
                "Saved to your Downloads folder."
            } else {
                "The download failed."
            };
            let _ = app
                .notification()
                .builder()
                .title("Remote")
                .body(body)
                .show();
        }
        _ => {}
    }
}

/// `name` in `directory`, numbered when something is already there.
fn free_path(directory: &Path, name: &str) -> PathBuf {
    let path = directory.join(name);
    if !path.exists() {
        return path;
    }
    let name = Path::new(name);
    let stem = name
        .file_stem()
        .unwrap_or(name.as_os_str())
        .to_string_lossy();
    let extension = name
        .extension()
        .map(|extension| format!(".{}", extension.to_string_lossy()))
        .unwrap_or_default();
    (1..)
        .map(|n| directory.join(format!("{stem} ({n}){extension}")))
        .find(|path| !path.exists())
        .expect("an unused file name")
}

/// Brings the app to the front, on the account it was showing.
pub fn reveal(app: &AppHandle) {
    let window = app
        .get_webview_window(&shell::shown(app))
        .or_else(|| app.webview_windows().into_values().next());
    if let Some(window) = window {
        let _ = window.show();
        let _ = window.unminimize();
        let _ = window.set_focus();
    }
}

#[cfg(test)]
mod tests {
    use super::free_path;

    #[test]
    fn never_replaces_a_download() {
        let directory =
            std::env::temp_dir().join(format!("remote-desktop-dl-{}", std::process::id()));
        std::fs::create_dir_all(&directory).unwrap();
        assert_eq!(free_path(&directory, "a.txt"), directory.join("a.txt"));
        std::fs::write(directory.join("a.txt"), "").unwrap();
        assert_eq!(free_path(&directory, "a.txt"), directory.join("a (1).txt"));
        std::fs::write(directory.join("notes"), "").unwrap();
        assert_eq!(free_path(&directory, "notes"), directory.join("notes (1)"));
        std::fs::remove_dir_all(directory).unwrap();
    }
}
