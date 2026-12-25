//! What surrounds the workspace window: the menu, the tray icon, `remote://`
//! links and switching server.

use std::sync::{
    atomic::{AtomicBool, AtomicI32, Ordering},
    Mutex,
};

use tauri::{
    menu::{Menu, MenuEvent, MenuItem, Submenu},
    AppHandle, Manager, Url,
};

#[cfg(not(target_os = "macos"))]
use tauri::tray::TrayIconBuilder;

use crate::{server, updates, window};

#[derive(Default)]
pub struct State {
    /// The connected server, once the window has gone to it.
    server: Mutex<Option<Url>>,
    /// A link that arrived before the app had connected.
    pending_path: Mutex<Option<String>>,
    tray: AtomicBool,
    /// Steps of 10% away from actual size.
    zoom: AtomicI32,
}

impl State {
    /// Whether a closed window can be brought back: from the Dock on macOS,
    /// from the tray icon elsewhere.
    pub fn can_reopen(&self) -> bool {
        cfg!(target_os = "macos") || self.tray.load(Ordering::Relaxed)
    }
}

/// The connected server, once the window has gone to it.
pub fn server(app: &AppHandle) -> Option<Url> {
    app.state::<State>().server.lock().unwrap().clone()
}

/// Adds the app's menus and, outside macOS, the tray icon.
pub fn install(app: &AppHandle) -> tauri::Result<()> {
    let menu = Menu::default(app)?;
    menu.append(&Submenu::with_items(
        app,
        "Server",
        true,
        &[
            &item(app, "home", "Home")?,
            &item(app, "reload", "Reload")?,
            &item(app, "change-server", "Change Server…")?,
        ],
    )?)?;
    menu.append(&Submenu::with_items(
        app,
        "Zoom",
        true,
        &[
            &shortcut(app, "zoom-in", "Zoom In", "CmdOrCtrl+=")?,
            &shortcut(app, "zoom-out", "Zoom Out", "CmdOrCtrl+-")?,
            &shortcut(app, "zoom-reset", "Actual Size", "CmdOrCtrl+0")?,
        ],
    )?)?;
    if updates::configured(app) {
        add_update_item(app, &menu)?;
    }
    app.set_menu(menu)?;
    app.on_menu_event(on_menu);

    // macOS keeps the app in the Dock, so it adds nothing to the menu bar.
    #[cfg(not(target_os = "macos"))]
    add_tray(app)?;
    Ok(())
}

#[cfg(not(target_os = "macos"))]
fn add_tray(app: &AppHandle) -> tauri::Result<()> {
    let tray_menu = Menu::with_items(
        app,
        &[
            &item(app, "show", "Show Remote")?,
            &item(app, "change-server", "Change Server…")?,
            &item(app, "quit", "Quit")?,
        ],
    )?;
    if updates::configured(app) {
        // Above "Quit". The tray is the only menu some Linux desktops show.
        tray_menu.insert(&item(app, "check-updates", "Check for Updates…")?, 2)?;
    }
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

/// Under "About" in the app's own menu, where Mac apps keep it.
#[cfg(target_os = "macos")]
fn add_update_item(app: &AppHandle, menu: &Menu<tauri::Wry>) -> tauri::Result<()> {
    if let Some(app_menu) = menu.items()?.first().and_then(|first| first.as_submenu()) {
        app_menu.insert(&item(app, "check-updates", "Check for Updates…")?, 1)?;
    }
    Ok(())
}

#[cfg(not(target_os = "macos"))]
fn add_update_item(app: &AppHandle, menu: &Menu<tauri::Wry>) -> tauri::Result<()> {
    menu.append(&Submenu::with_items(
        app,
        "Updates",
        true,
        &[&item(app, "check-updates", "Check for Updates…")?],
    )?)
}

fn item(app: &AppHandle, id: &str, text: &str) -> tauri::Result<MenuItem<tauri::Wry>> {
    MenuItem::with_id(app, id, text, true, None::<&str>)
}

fn shortcut(
    app: &AppHandle,
    id: &str,
    text: &str,
    keys: &str,
) -> tauri::Result<MenuItem<tauri::Wry>> {
    MenuItem::with_id(app, id, text, true, Some(keys))
}

/// Moves the workspace `step` tenths away from its size; 0 puts it back.
fn zoom(app: &AppHandle, step: i32) {
    let state = app.state::<State>();
    let level = match step {
        0 => 0,
        _ => (state.zoom.load(Ordering::Relaxed) + step).clamp(-5, 20),
    };
    state.zoom.store(level, Ordering::Relaxed);
    if let Some(window) = app.get_webview_window(window::MAIN) {
        let _ = window.set_zoom(1.0 + f64::from(level) / 10.0);
    }
}

fn on_menu(app: &AppHandle, event: MenuEvent) {
    match event.id().as_ref() {
        "show" => window::reveal(app),
        "home" => navigate(app, "/"),
        "reload" => {
            if let Some(window) = app.get_webview_window(window::MAIN) {
                let _ = window.reload();
            }
        }
        "change-server" => change_server(app),
        "check-updates" => updates::check_now(app),
        "quit" => app.exit(0),
        "zoom-in" => zoom(app, 1),
        "zoom-out" => zoom(app, -1),
        "zoom-reset" => zoom(app, 0),
        _ => {}
    }
}

fn navigate(app: &AppHandle, path: &str) {
    let (Some(server), Some(window)) = (server(app), app.get_webview_window(window::MAIN)) else {
        return;
    };
    if let Ok(url) = server.join(path) {
        let _ = window.navigate(url);
    }
}

/// Opens a `remote://` link, now or once the app has connected.
pub fn open_link(app: &AppHandle, link: &Url) {
    let Some(path) = server::link_path(link) else {
        return;
    };
    if server(app).is_some() {
        navigate(app, &path);
        window::reveal(app);
    } else {
        *app.state::<State>().pending_path.lock().unwrap() = Some(path);
    }
}

/// Opens the workspace on `server`, which has answered.
pub fn enter(app: &AppHandle, server: Url) -> tauri::Result<()> {
    let state = app.state::<State>();
    let path = state.pending_path.lock().unwrap().take();
    // Before navigating, so that the new page's links are known to be its own.
    *state.server.lock().unwrap() = Some(server.clone());
    window::open(app, &server, path.as_deref().unwrap_or("/"))
}

/// Forgets the server and restarts on the connect screen. The restart drops
/// what the old server's page was granted.
pub fn change_server(app: &AppHandle) {
    if let Ok(directory) = app.path().app_config_dir() {
        if let Err(error) = server::forget(&directory) {
            eprintln!("could not forget the server: {error}");
            return;
        }
    }
    app.restart();
}
