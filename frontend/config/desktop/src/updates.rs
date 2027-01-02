//! Updating the app from its own GitHub releases.
//!
//! The release workflow gives a build the address of `latest.json` and the key
//! its downloads are signed with. A build without them, such as a local one,
//! never looks for updates. The updater picks the file for this system,
//! processor and kind of package.

use std::{
    sync::atomic::{AtomicBool, Ordering},
    sync::Mutex,
    thread,
    time::Duration,
};

use tauri::{AppHandle, Manager};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};
use tauri_plugin_updater::UpdaterExt;

/// The app can stay in the tray for days, so it looks again.
const INTERVAL: Duration = Duration::from_secs(6 * 60 * 60);

#[derive(Default)]
struct State {
    /// A check or an install is under way.
    busy: AtomicBool,
    /// The version the user put off, not to be offered again until asked.
    declined: Mutex<Option<String>>,
}

/// Whether this build was given somewhere to update from.
fn configured(app: &AppHandle) -> bool {
    app.config().plugins.0.contains_key("updater")
}

/// Looks for a new version now and then, if this build can update.
pub fn install(app: &AppHandle) -> tauri::Result<()> {
    if !configured(app) {
        return Ok(());
    }
    app.plugin(tauri_plugin_updater::Builder::new().build())?;
    app.manage(State::default());
    let app = app.clone();
    thread::spawn(move || loop {
        tauri::async_runtime::block_on(check(&app, false));
        thread::sleep(INTERVAL);
    });
    Ok(())
}

/// The menu's "Check for Updates…", which always answers.
pub fn check_now(app: &AppHandle) {
    if !configured(app) {
        // Not waited for: this runs on the main thread, which draws it.
        app.dialog()
            .message("This is a test build, which does not update itself.")
            .title("Update Remote")
            .show(|_| {});
        return;
    }
    let app = app.clone();
    tauri::async_runtime::spawn(async move { check(&app, true).await });
}

async fn check(app: &AppHandle, asked: bool) {
    let state = app.state::<State>();
    if state.busy.swap(true, Ordering::SeqCst) {
        return;
    }
    if let Err(error) = offer(app, asked).await {
        eprintln!("could not update: {error}");
        // Unasked, a failure is most often a lost connection: stay quiet.
        if asked {
            tell(
                app,
                MessageDialogKind::Error,
                format!("Could not update: {error}"),
            );
        }
    }
    state.busy.store(false, Ordering::SeqCst);
}

async fn offer(app: &AppHandle, asked: bool) -> tauri_plugin_updater::Result<()> {
    let Some(update) = app.updater()?.check().await? else {
        if asked {
            tell(app, MessageDialogKind::Info, "Remote is up to date.".into());
        }
        return Ok(());
    };
    let state = app.state::<State>();
    if !asked && state.declined.lock().unwrap().as_ref() == Some(&update.version) {
        return Ok(());
    }
    let accepted = app
        .dialog()
        .message(format!(
            "Remote {} is available. You have {}.\n\nInstall it and restart the app?",
            update.version, update.current_version
        ))
        .title("Update Remote")
        .buttons(MessageDialogButtons::OkCancelCustom(
            "Install and Restart".into(),
            "Later".into(),
        ))
        .blocking_show();
    if !accepted {
        *state.declined.lock().unwrap() = Some(update.version);
        return Ok(());
    }
    // On Windows the installer closes the app and starts it again itself.
    update.download_and_install(|_, _| {}, || {}).await?;
    app.restart()
}

fn tell(app: &AppHandle, kind: MessageDialogKind, message: String) {
    app.dialog()
        .message(message)
        .title("Update Remote")
        .kind(kind)
        .blocking_show();
}
