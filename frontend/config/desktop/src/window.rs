//! The app's one window: the bundled connect screen, then the connected
//! server's web UI. What that may call, and where its links, new windows and
//! downloads go.

use std::path::{Path, PathBuf};

use tauri::{
    ipc::CapabilityBuilder,
    utils::config::{BackgroundThrottlingPolicy, Color},
    webview::{DownloadEvent, NewWindowResponse},
    AppHandle, Manager, Theme, Url, WebviewUrl, WebviewWindowBuilder,
};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;

use crate::{server, shell};

/// The label of the window.
pub const MAIN: &str = "main";

/// Everything the server's page may ask of this computer.
const REMOTE_PERMISSIONS: [&str; 4] = [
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

/// Creates the window on the bundled connect screen.
pub fn create(app: &AppHandle) -> tauri::Result<()> {
    let downloads = app.clone();
    let builder = WebviewWindowBuilder::new(app, MAIN, WebviewUrl::App("index.html".into()))
        .title("Remote")
        .inner_size(1280.0, 820.0)
        .min_inner_size(480.0, 520.0)
        .center()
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
            move |url, _| new_window(&app, &url)
        })
        .on_download(move |_, event| {
            download(&downloads, event);
            true
        })
        .initialization_script(RESUME_SCRIPT)
        .initialization_script(SPLASH_SCRIPT)
        .initialization_script(POPUP_SCRIPT);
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
    // The menu is for the workspace. macOS has one for the whole app.
    #[cfg(not(target_os = "macos"))]
    let _ = window.hide_menu();
    Ok(())
}

/// Takes the window to `server`, at `path`.
pub fn open(app: &AppHandle, server: &Url, path: &str) -> tauri::Result<()> {
    // Granted to this origin in this window only. A grant cannot be taken
    // back, which is why changing server restarts the app.
    let capability = REMOTE_PERMISSIONS.iter().fold(
        CapabilityBuilder::new("server")
            .local(false)
            .remote(format!("{}/*", server.origin().ascii_serialization()))
            .window(MAIN),
        |capability, permission| capability.permission(*permission),
    );
    // For the drag regions of the macOS title bar overlay.
    let capability = capability
        .permission("core:window:allow-start-dragging")
        .permission("core:window:allow-internal-toggle-maximize");
    app.add_capability(capability)?;

    let Some(window) = app.get_webview_window(MAIN) else {
        return Ok(());
    };
    #[cfg(not(target_os = "macos"))]
    let _ = window.show_menu();
    window.navigate(server.join(path).unwrap_or_else(|_| server.clone()))
}

/// The server's own pages open in the app; other links go to the browser.
fn new_window(app: &AppHandle, url: &Url) -> NewWindowResponse<tauri::Wry> {
    let owned = shell::server(app).is_some_and(|server| server::owns(&server, url));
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

/// Brings the app to the front, whichever window it is showing.
pub fn reveal(app: &AppHandle) {
    let window = app
        .get_webview_window(MAIN)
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
