//! What surrounds the account windows: the menus, the tray icon, `remote://`
//! links, and switching between accounts.

use std::{
    collections::HashMap,
    path::PathBuf,
    sync::atomic::{AtomicBool, AtomicI32, Ordering},
    sync::Mutex,
};

use tauri::{
    menu::{CheckMenuItem, Menu, MenuEvent, MenuItem, PredefinedMenuItem, Submenu},
    AppHandle, Manager, Url, WebviewWindow,
};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons};

#[cfg(not(target_os = "macos"))]
use tauri::tray::TrayIconBuilder;

use crate::{
    accounts::{self, Accounts},
    server, updates, window,
};

#[derive(Default)]
pub struct State {
    accounts: Mutex<Accounts>,
    /// The server each window has gone to, by label.
    servers: Mutex<HashMap<String, Url>>,
    /// The window being looked at.
    shown: Mutex<String>,
    /// The unread count of each window.
    badges: Mutex<HashMap<String, u32>>,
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

fn shown_window(app: &AppHandle) -> Option<WebviewWindow> {
    app.get_webview_window(&shown(app))
}

/// `~/remote`, where the accounts are kept.
fn directory(app: &AppHandle) -> tauri::Result<PathBuf> {
    Ok(app.path().home_dir()?.join("remote"))
}

/// Changes the accounts, saves them and names them anew in the menus.
fn update<T>(app: &AppHandle, change: impl FnOnce(&mut Accounts) -> T) -> T {
    let state = app.state::<State>();
    let result = {
        let mut accounts = state.accounts.lock().unwrap();
        let result = change(&mut accounts);
        if let Err(error) = directory(app)
            .map_err(std::io::Error::other)
            .and_then(|directory| accounts.save(&directory))
        {
            eprintln!("could not save the accounts: {error}");
        }
        result
    };
    // Outside the lock: the menu reads the accounts on the main thread.
    if let Err(error) = set_menu(app) {
        eprintln!("could not update the menu: {error}");
    }
    result
}

/// Reads the accounts and opens a window for each, showing the one last used.
/// With none, opens the connect screen.
pub fn start(app: &AppHandle) -> tauri::Result<()> {
    let before = app.path().app_config_dir().ok();
    *app.state::<State>().accounts.lock().unwrap() =
        Accounts::load(&directory(app)?, before.as_deref());
    let (list, current) = {
        let state = app.state::<State>();
        let accounts = state.accounts.lock().unwrap();
        (accounts.list.clone(), accounts.current().map(|a| a.id))
    };
    let Some(current) = current else {
        return add_account(app);
    };
    *app.state::<State>().shown.lock().unwrap() = accounts::label(current);
    update(app, |accounts| accounts.select(current));
    for account in list {
        window::create(app, account.id, account.id == current)?;
    }
    Ok(())
}

/// Opens the connect screen in a new window, for one more account.
pub fn add_account(app: &AppHandle) -> tauri::Result<()> {
    let id = update(app, Accounts::new_id);
    window::create(app, id, false)?;
    switch(app, &accounts::label(id));
    Ok(())
}

/// The account a window was opened for, if it has been saved.
pub fn account_server(app: &AppHandle, label: &str) -> Option<String> {
    let state = app.state::<State>();
    let accounts = state.accounts.lock().unwrap();
    Some(accounts.get(accounts::id(label)?)?.server.clone())
}

/// Shows the window called `label` where the one now showing is, so that
/// switching looks like the page changing.
pub fn switch(app: &AppHandle, label: &str) {
    let Some(target) = app.get_webview_window(label) else {
        return;
    };
    let from = shown(app);
    let source = app.get_webview_window(&from).filter(|_| from != label);
    let mut fullscreen = false;
    if let Some(source) = &source {
        fullscreen = source.is_fullscreen().unwrap_or(false);
        if fullscreen {
            let _ = target.set_fullscreen(true);
        } else if source.is_maximized().unwrap_or(false) {
            let _ = target.maximize();
        } else if let (Ok(position), Ok(size)) = (source.outer_position(), source.inner_size()) {
            let _ = target.set_position(position);
            let _ = target.set_size(size);
        }
    }
    let _ = target.set_zoom(zoom_factor(app));
    *app.state::<State>().shown.lock().unwrap() = label.into();
    window::reveal(app);
    if let Some(source) = source {
        let saved = account_server(app, source.label()).is_some();
        if !saved {
            // A connect screen left without connecting.
            let _ = source.destroy();
        } else if !fullscreen {
            // A full-screen window has a space of its own, and stays in it.
            let _ = source.hide();
        }
    }
    update(app, |accounts| {
        if let Some(id) = accounts::id(label) {
            accounts.select(id);
        }
    });
}

/// Goes back to the account last used, if there is one.
pub fn back(app: &AppHandle) {
    let current = app
        .state::<State>()
        .accounts
        .lock()
        .unwrap()
        .current()
        .map(|a| a.id);
    if let Some(id) = current {
        let label = accounts::label(id);
        *app.state::<State>().shown.lock().unwrap() = label;
        window::reveal(app);
    }
}

/// What the page's account list shows of one account.
#[derive(serde::Serialize)]
pub struct Listed {
    id: u32,
    server: String,
    email: Option<String>,
    current: bool,
}

/// The accounts, marking the one of the window called `label`.
pub fn list(app: &AppHandle, label: &str) -> Vec<Listed> {
    let state = app.state::<State>();
    let accounts = state.accounts.lock().unwrap();
    accounts
        .list
        .iter()
        .map(|account| Listed {
            id: account.id,
            server: account.host(),
            email: account.email.clone(),
            current: accounts::label(account.id) == label,
        })
        .collect()
}

/// Asks, then signs the shown account out of this computer and forgets it.
pub fn confirm_removal(app: &AppHandle) {
    let label = shown(app);
    let Some(name) = accounts::id(&label).and_then(|id| {
        let state = app.state::<State>();
        let accounts = state.accounts.lock().unwrap();
        accounts.get(id).map(accounts::Account::name)
    }) else {
        return;
    };
    let app = app.clone();
    app.dialog()
        .message(format!("Remove {name} from this computer?"))
        .title("Remove Account")
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Remove".into(),
            "Cancel".into(),
        ))
        .show({
            let app = app.clone();
            move |confirmed| {
                if confirmed {
                    tauri::async_runtime::spawn(async move { remove_account(&app, &label) });
                }
            }
        });
}

fn remove_account(app: &AppHandle, label: &str) {
    let Some(id) = accounts::id(label) else {
        return;
    };
    let window = app.get_webview_window(label);
    if let Some(window) = &window {
        let _ = window.clear_all_browsing_data();
    }
    let next = update(app, |accounts| {
        accounts.remove(id);
        accounts.current().map(|account| account.id)
    });
    let state = app.state::<State>();
    state.servers.lock().unwrap().remove(label);
    state.badges.lock().unwrap().remove(label);
    // The other window first: without any, the app would quit.
    match next {
        Some(next) => switch(app, &accounts::label(next)),
        None => {
            if let Err(error) = add_account(app) {
                eprintln!("could not open the connect screen: {error}");
                return;
            }
        }
    }
    if let Some(window) = window {
        let _ = window.destroy();
    }
}

/// Remembers who is signed in to the window called `label`.
pub fn set_email(app: &AppHandle, label: &str, email: &str) {
    let changed = accounts::id(label).is_some_and(|id| {
        let state = app.state::<State>();
        let mut accounts = state.accounts.lock().unwrap();
        accounts.set_email(id, email)
    });
    if changed {
        update(app, |_| ());
    }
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
    set_menu(app)?;
    app.on_menu_event(on_menu);

    // macOS keeps the app in the Dock, so it adds nothing to the menu bar.
    #[cfg(not(target_os = "macos"))]
    add_tray(app)?;
    Ok(())
}

/// The accounts, the shown one ticked, and what can be done with them.
fn add_accounts(app: &AppHandle, menu: &impl Appendable) -> tauri::Result<()> {
    let list = app.state::<State>().accounts.lock().unwrap().list.clone();
    let shown = shown(app);
    for (index, account) in list.iter().enumerate() {
        let keys = (index < 9).then(|| format!("CmdOrCtrl+{}", index + 1));
        menu.add(&CheckMenuItem::with_id(
            app,
            format!("account:{}", account.id),
            account.name(),
            true,
            accounts::label(account.id) == shown,
            keys,
        )?)?;
    }
    menu.add(&PredefinedMenuItem::separator(app)?)?;
    menu.add(&item(app, "add-account", "Add Account…")?)?;
    menu.add(&item(app, "remove-account", "Remove This Account…")?)?;
    Ok(())
}

/// A menu or a submenu.
trait Appendable {
    fn add(&self, item: &dyn tauri::menu::IsMenuItem<tauri::Wry>) -> tauri::Result<()>;
}

impl Appendable for Menu<tauri::Wry> {
    fn add(&self, item: &dyn tauri::menu::IsMenuItem<tauri::Wry>) -> tauri::Result<()> {
        self.append(item)
    }
}

impl Appendable for Submenu<tauri::Wry> {
    fn add(&self, item: &dyn tauri::menu::IsMenuItem<tauri::Wry>) -> tauri::Result<()> {
        self.append(item)
    }
}

fn set_menu(app: &AppHandle) -> tauri::Result<()> {
    let menu = Menu::default(app)?;
    menu.append(&Submenu::with_items(
        app,
        "Server",
        true,
        &[&item(app, "home", "Home")?, &item(app, "reload", "Reload")?],
    )?)?;
    let accounts = Submenu::new(app, "Accounts", true)?;
    add_accounts(app, &accounts)?;
    menu.append(&accounts)?;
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
    add_update_item(app, &menu)?;
    app.set_menu(menu)?;
    // The menu is for the workspace. macOS has one for the whole app.
    #[cfg(not(target_os = "macos"))]
    for (label, window) in app.webview_windows() {
        let _ = if server(app, &label).is_some() || has_accounts(app) {
            window.show_menu()
        } else {
            window.hide_menu()
        };
    }
    Ok(())
}

#[cfg(not(target_os = "macos"))]
fn add_tray(app: &AppHandle) -> tauri::Result<()> {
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

fn zoom_factor(app: &AppHandle) -> f64 {
    1.0 + f64::from(app.state::<State>().zoom.load(Ordering::Relaxed)) / 10.0
}

/// Moves the workspace `step` tenths away from its size; 0 puts it back.
fn zoom(app: &AppHandle, step: i32) {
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

fn on_menu(app: &AppHandle, event: MenuEvent) {
    let chosen = event.id().as_ref();
    if let Some(id) = chosen
        .strip_prefix("account:")
        .and_then(|id| id.parse().ok())
    {
        let app = app.clone();
        // Not from inside the menu's handler, where Windows would deadlock.
        tauri::async_runtime::spawn(async move { switch(&app, &accounts::label(id)) });
        return;
    }
    match chosen {
        "show" => window::reveal(app),
        "home" => navigate(app, "/"),
        "reload" => {
            if let Some(window) = shown_window(app) {
                let _ = window.reload();
            }
        }
        "add-account" => {
            let app = app.clone();
            tauri::async_runtime::spawn(async move {
                if let Err(error) = add_account(&app) {
                    eprintln!("could not add an account: {error}");
                }
            });
        }
        "remove-account" => confirm_removal(app),
        "check-updates" => updates::check_now(app),
        "quit" => app.exit(0),
        "zoom-in" => zoom(app, 1),
        "zoom-out" => zoom(app, -1),
        "zoom-reset" => zoom(app, 0),
        _ => {}
    }
}

fn navigate(app: &AppHandle, path: &str) {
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
    update(app, |accounts| {
        if let Some(id) = accounts::id(label) {
            accounts.put(id, &server);
            if shown {
                accounts.select(id);
            }
        }
    });
    window::open(app, label, &server, path.as_deref().unwrap_or("/"))
}
