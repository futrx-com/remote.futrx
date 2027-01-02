//! What surrounds the account windows: the app's state, its menus, the tray
//! icon, `remote://` links, zoom and the unread badge.

mod menu;
#[cfg(not(target_os = "macos"))]
mod tray;

use std::{
    collections::HashMap,
    sync::atomic::{AtomicBool, AtomicI32, Ordering},
    sync::Mutex,
};

use tauri::{AppHandle, Manager, Url, WebviewWindow};

use crate::{
    accounts::{self, Accounts},
    server, window,
};

pub(crate) use menu::set_menu;

#[derive(Default)]
pub struct State {
    pub(crate) accounts: Mutex<Accounts>,
    /// The server each window has gone to, by label.
    pub(crate) servers: Mutex<HashMap<String, Url>>,
    /// The window being looked at.
    pub(crate) shown: Mutex<String>,
    /// The unread count of each window.
    pub(crate) badges: Mutex<HashMap<String, u32>>,
    /// A link that arrived before the app had connected.
    pub(crate) pending_path: Mutex<Option<String>>,
    pub(crate) tray: AtomicBool,
    /// Steps of 10% away from actual size.
    pub(crate) zoom: AtomicI32,
}

impl State {
    /// Whether a closed window can be brought back: from the Dock on macOS,
    /// from the tray icon elsewhere.
    pub fn can_reopen(&self) -> bool {
        cfg!(target_os = "macos") || self.tray.load(Ordering::Relaxed)
    }
}

/// The server the window called `label` has gone to.
pub fn server(app: &AppHandle, label: &str) -> Option<Url> {
    app.state::<State>()
        .servers
        .lock()
        .unwrap()
        .get(label)
        .cloned()
}

#[cfg(not(target_os = "macos"))]
pub fn has_accounts(app: &AppHandle) -> bool {
    !app.state::<State>()
        .accounts
        .lock()
        .unwrap()
        .list
        .is_empty()
}

/// The label of the window being looked at.
pub fn shown(app: &AppHandle) -> String {
    app.state::<State>().shown.lock().unwrap().clone()
}

pub(crate) fn shown_window(app: &AppHandle) -> Option<WebviewWindow> {
    app.get_webview_window(&shown(app))
}

/// The dock or taskbar icon shows the unread count of all accounts together.
pub fn set_badge(window: &WebviewWindow, count: u32) {
    let state = window.state::<State>();
    let total: u32 = {
        let mut badges = state.badges.lock().unwrap();
        badges.insert(window.label().into(), count);
        badges.values().sum()
    };
    let _ = window.set_badge_count((total > 0).then_some(i64::from(total)));
}

/// Adds the app's menus and, outside macOS, the tray icon.
pub fn install(app: &AppHandle) -> tauri::Result<()> {
    menu::set_menu(app)?;
    app.on_menu_event(menu::on_menu);

    #[cfg(not(target_os = "macos"))]
    tray::add(app)?;
    Ok(())
}

pub(crate) fn zoom_factor(app: &AppHandle) -> f64 {
    1.0 + f64::from(app.state::<State>().zoom.load(Ordering::Relaxed)) / 10.0
}

/// Moves the workspace `step` tenths away from its size; 0 puts it back.
pub(crate) fn zoom(app: &AppHandle, step: i32) {
    let state = app.state::<State>();
    let level = match step {
        0 => 0,
        _ => (state.zoom.load(Ordering::Relaxed) + step).clamp(-5, 20),
    };
    state.zoom.store(level, Ordering::Relaxed);
    if let Some(window) = shown_window(app) {
        let _ = window.set_zoom(zoom_factor(app));
    }
}

pub(crate) fn navigate(app: &AppHandle, path: &str) {
    let (Some(server), Some(window)) = (server(app, &shown(app)), shown_window(app)) else {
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
    if server(app, &shown(app)).is_some() {
        navigate(app, &path);
        window::reveal(app);
    } else {
        *app.state::<State>().pending_path.lock().unwrap() = Some(path);
    }
}

/// Saves the account of the window called `label` and opens the workspace on
/// `server`, which has answered.
pub fn enter(app: &AppHandle, label: &str, server: Url) -> tauri::Result<()> {
    let state = app.state::<State>();
    let shown = shown(app) == label;
    let path = shown
        .then(|| state.pending_path.lock().unwrap().take())
        .flatten();
    // Before navigating, so that the new page's links are known to be its own.
    state
        .servers
        .lock()
        .unwrap()
        .insert(label.into(), server.clone());
    accounts::update(app, |accounts| {
        if let Some(id) = accounts::id(label) {
            accounts.put(id, &server);
            if shown {
                accounts.select(id);
            }
        }
    });
    window::open(app, label, &server, path.as_deref().unwrap_or("/"))
}
