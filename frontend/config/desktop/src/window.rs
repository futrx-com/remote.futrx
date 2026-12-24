//! The workspace window: the connected server's web UI, what it may call, and
//! where its links, new windows and downloads go.

use std::path::{Path, PathBuf};

use tauri::{
    ipc::CapabilityBuilder,
    utils::config::BackgroundThrottlingPolicy,
    webview::{DownloadEvent, NewWindowResponse},
    AppHandle, Manager, Url, WebviewUrl, WebviewWindowBuilder,
};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;

use crate::server;

/// The label of the workspace window.
pub const MAIN: &str = "main";

/// Everything the server's page may ask of this computer.
const REMOTE_PERMISSIONS: [&str; 4] = [
    "allow-notify",
    "allow-set-badge",
    "allow-open-external",
    "allow-change-server",
];

/// What the macOS title bar overlay needs from the page: the styles that make
/// room for the window buttons, and a strip along the top to drag by on pages
/// that have no header there.
#[cfg(target_os = "macos")]
const OVERLAY_SCRIPT: &str = r#"
  document.documentElement.dataset.titlebar = "overlay";
  addEventListener("DOMContentLoaded", () => {
    const strip = document.createElement("div");
    strip.setAttribute("data-tauri-drag-region", "");
    strip.style.cssText =
      "position:fixed;top:0;left:0;right:0;height:10px;z-index:2147483647";
    document.body.append(strip);
  });
"#;

/// Opens the workspace window on `server`, at `path`. `overlay` says the
/// server's UI leaves room for the window buttons; only macOS uses it.
pub fn open(app: &AppHandle, server: &Url, path: &str, overlay: bool) -> tauri::Result<()> {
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

    let home = server.clone();
    let downloads = app.clone();
    let url = server.join(path).unwrap_or_else(|_| server.clone());
    let builder = WebviewWindowBuilder::new(app, MAIN, WebviewUrl::External(url))
        .title("Remote")
        .inner_size(1280.0, 820.0)
        .min_inner_size(480.0, 520.0)
        // The web UI handles dropped files itself.
        .disable_drag_drop_handler()
        .zoom_hotkeys_enabled(true)
        // A hidden window has to keep its socket, or alerts stop.
        .background_throttling(BackgroundThrottlingPolicy::Disabled)
        .on_navigation(|url| matches!(url.scheme(), "https" | "http" | "about" | "blob" | "data"))
        .on_new_window({
            let app = app.clone();
            move |url, _| new_window(&app, &home, &url)
        })
        .on_download(move |_, event| {
            download(&downloads, event);
            true
        });
    #[cfg(target_os = "macos")]
    let builder = if overlay {
        builder
            .title_bar_style(tauri::TitleBarStyle::Overlay)
            .hidden_title(true)
            .traffic_light_position(tauri::LogicalPosition::new(18.0, 25.0))
            .initialization_script(OVERLAY_SCRIPT)
    } else {
        builder
    };
    #[cfg(not(target_os = "macos"))]
    let _ = overlay;
    let _window = builder.build()?;
    #[cfg(target_os = "macos")]
    crate::frame_rate::uncap(&_window);
    Ok(())
}

/// The server's own pages open in the app; other links go to the browser.
fn new_window(app: &AppHandle, server: &Url, url: &Url) -> NewWindowResponse<tauri::Wry> {
    if url.scheme() == "about" || server::owns(server, url) {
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
