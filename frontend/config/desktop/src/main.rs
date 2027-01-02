//! The Remote desktop app: a window for each account, first on a connect screen
//! bundled with the app, then on the server's own web UI, with a few native
//! features.
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod accounts;
mod commands;
mod server;
mod shell;
mod updates;
mod window;

#[cfg(target_os = "macos")]
use tauri::RunEvent;
use tauri::{Manager, WindowEvent};
use tauri_plugin_deep_link::DeepLinkExt;
use tauri_plugin_window_state::StateFlags;

fn main() {
    let builder = tauri::Builder::default();
    // macOS may end a page's process to reclaim memory, which leaves the window
    // blank until the page is loaded again.
    #[cfg(target_os = "macos")]
    let builder = builder.on_web_content_process_terminate(|webview| {
        if let Err(error) = webview.reload() {
            eprintln!("could not reload the page: {error}");
        }
    });
    builder
        // Must be the first plugin: a second launch hands over and exits.
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            window::reveal(app);
        }))
        .plugin(tauri_plugin_deep_link::init())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_notification::init())
        // Without its click script, which would call a command the server's
        // page has no grant for. `window::open` handles links natively.
        .plugin(
            tauri_plugin_opener::Builder::new()
                .open_js_links_on_click(false)
                .build(),
        )
        // Where each window was, but not whether it showed: accounts decide that.
        .plugin(
            tauri_plugin_window_state::Builder::new()
                .with_state_flags(StateFlags::all() & !StateFlags::VISIBLE)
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
            commands::account_email,
            commands::list_accounts,
            commands::switch_account,
            commands::add_account,
            commands::remove_account,
            commands::can_cancel,
            commands::cancel_account,
        ])
        .setup(|app| {
            updates::install(app.handle())?;
            shell::install(app.handle())?;
            accounts::start(app.handle())?;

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
            // Closing the workspace only hides it, so alerts keep arriving.
            // With no way back to it, or no server, it closes as usual.
            if shell::server(window.app_handle(), window.label()).is_some()
                && window.state::<shell::State>().can_reopen()
                && window.hide().is_ok()
            {
                api.prevent_close();
            } else if shell::shown(window.app_handle()) == window.label() {
                // A closed connect screen gives way to the last account.
                accounts::back(window.app_handle());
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
