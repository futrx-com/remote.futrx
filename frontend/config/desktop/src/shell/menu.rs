//! The menu bar, and what every menu's items do.

use tauri::{
    menu::{CheckMenuItem, Menu, MenuEvent, MenuItem, PredefinedMenuItem, Submenu},
    AppHandle, Manager,
};

#[cfg(not(target_os = "macos"))]
use super::{has_accounts, server};
use super::{navigate, shown, shown_window, zoom, State};
use crate::{accounts, updates, window};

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

pub(crate) fn set_menu(app: &AppHandle) -> tauri::Result<()> {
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

pub(crate) fn item(app: &AppHandle, id: &str, text: &str) -> tauri::Result<MenuItem<tauri::Wry>> {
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

pub(crate) fn on_menu(app: &AppHandle, event: MenuEvent) {
    let chosen = event.id().as_ref();
    if let Some(id) = chosen
        .strip_prefix("account:")
        .and_then(|id| id.parse().ok())
    {
        let app = app.clone();
        // Not from inside the menu's handler, where Windows would deadlock.
        tauri::async_runtime::spawn(async move { accounts::switch(&app, &accounts::label(id)) });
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
                if let Err(error) = accounts::add_account(&app) {
                    eprintln!("could not add an account: {error}");
                }
            });
        }
        "remove-account" => accounts::confirm_removal(app),
        "check-updates" => updates::check_now(app),
        "quit" => app.exit(0),
        "zoom-in" => zoom(app, 1),
        "zoom-out" => zoom(app, -1),
        "zoom-reset" => zoom(app, 0),
        _ => {}
    }
}
