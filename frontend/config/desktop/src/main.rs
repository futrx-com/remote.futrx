//! The Remote desktop app: a connect screen bundled with the app, then a
//! window on the chosen server's own web UI with a few native features.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod commands;
#[cfg(target_os = "macos")]
mod frame_rate;
mod server;
mod shell;
mod window;

#[cfg(target_os = "macos")]
use tauri::RunEvent;
use tauri::{Manager, WindowEvent};
use tauri_plugin_deep_link::DeepLinkExt;

fn main() {
    tauri::Builder::default()
        // Must be the first plugin: a second launch hands over and exits.
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            window::reveal(app);
        }))
        .plugin(tauri_plugin_deep_link::init())
        .plugin(tauri_plugin_notification::init())
        // Without its click script, which would call a command the server's
        // page has no grant for. `window::open` handles links natively.
        .plugin(
            tauri_plugin_opener::Builder::new()
                .open_js_links_on_click(false)
                .build(),
        )
        .plugin(
            tauri_plugin_window_state::Builder::new()
                .with_denylist(&["connect"])
                .build(),
        )
        .manage(shell::State::default())
        .invoke_handler(tauri::generate_handler![
            commands::saved_server,
            commands::connect,
            commands::notify,
            commands::set_badge,
            commands::open_external,
            commands::change_server,
        ])
        .setup(|app| {
            // tauri.conf.json gives the connect window its own dataDirectory.
            // On Linux, windows sharing one also share a download handler, and
            // the first window's would take the workspace's downloads.
            shell::install(app.handle())?;
            // The menu is for the workspace. macOS has one for the whole app.
            #[cfg(not(target_os = "macos"))]
            if let Some(connect) = app.get_webview_window("connect") {
                let _ = connect.remove_menu();
            }

            // Installed packages register the scheme themselves. An AppImage
            // and a development build have to do it on each launch.
            #[cfg(any(target_os = "linux", all(debug_assertions, windows)))]
            if let Err(error) = app.deep_link().register_all() {
                eprintln!("could not register remote:// links: {error}");
            }
            let handle = app.handle().clone();
            app.deep_link().on_open_url(move |event| {
                for url in event.urls() {
                    shell::open_link(&handle, &url);
                }
            });
            if let Ok(Some(urls)) = app.deep_link().get_current() {
                for url in urls {
                    shell::open_link(app.handle(), &url);
                }
            }
            Ok(())
        })
        .on_window_event(|window, event| {
            let WindowEvent::CloseRequested { api, .. } = event else {
                return;
            };
            // Closing the workspace keeps the app in the tray, so alerts
            // keep arriving. Without a tray it closes as usual.
            if window.label() == window::MAIN
                && window.state::<shell::State>().has_tray()
                && window.hide().is_ok()
            {
                api.prevent_close();
            }
        })
        .build(tauri::generate_context!())
        .expect("failed to start Remote")
        .run(|_app, _event| {
            // Clicking the dock icon brings a hidden window back.
            #[cfg(target_os = "macos")]
            if let RunEvent::Reopen { .. } = _event {
                window::reveal(_app);
            }
        });
}
