//! The accounts: opening a window for each, moving between them, adding and
//! removing them. [`store`] is the list on disk.

mod store;

use std::path::PathBuf;

use tauri::{AppHandle, Manager};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons};

use crate::{
    accounts,
    shell::{self, State},
    window,
};

pub use store::{id, label, Account, Accounts};

/// `~/remote`, where the accounts are kept.
fn directory(app: &AppHandle) -> tauri::Result<PathBuf> {
    Ok(app.path().home_dir()?.join("remote"))
}

/// Changes the accounts, saves them and names them anew in the menus.
pub(crate) fn update<T>(app: &AppHandle, change: impl FnOnce(&mut Accounts) -> T) -> T {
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
    if let Err(error) = shell::set_menu(app) {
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
    let from = shell::shown(app);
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
    let _ = target.set_zoom(shell::zoom_factor(app));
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

/// Whether the window called `label` is adding an account, and there is another
/// to go back to.
pub fn can_cancel(app: &AppHandle, label: &str) -> bool {
    let state = app.state::<State>();
    let accounts = state.accounts.lock().unwrap();
    !accounts.list.is_empty() && id(label).is_some_and(|id| accounts.get(id).is_none())
}

/// Leaves that window for the account last used, which closes it.
pub fn cancel(app: &AppHandle, label: &str) {
    if !can_cancel(app, label) {
        return;
    }
    let current = app
        .state::<State>()
        .accounts
        .lock()
        .unwrap()
        .current()
        .map(|account| account.id);
    if let Some(current) = current {
        switch(app, &accounts::label(current));
    }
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
    let label = shell::shown(app);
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
