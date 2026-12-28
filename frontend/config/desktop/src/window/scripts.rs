//! What the app adds to a server's page, from `src/inject/`.

/// Makes room on the server's page for the macOS window buttons, and lets its
/// headers drag the window.
#[cfg(target_os = "macos")]
pub(super) const TITLEBAR_SCRIPT: &str = concat!(
    "const TITLEBAR_CSS = `",
    include_str!("../inject/titlebar.css"),
    "`;",
    include_str!("../inject/titlebar.js")
);

/// Keeps the page's scrollbars thin.
#[cfg(target_os = "macos")]
pub(super) const SCROLLBARS_SCRIPT: &str = concat!(
    "const SCROLLBARS_CSS = `",
    include_str!("../inject/scrollbars.css"),
    "`;",
    include_str!("../inject/scrollbars.js")
);

/// The logo shown over the server's page until it can be used.
pub(super) const SPLASH_SCRIPT: &str = concat!(
    "const SPLASH_CSS = `",
    include_str!("../inject/splash.css"),
    "`;",
    include_str!("../inject/splash.js")
);

/// Opens applications in a panel over the server's page.
pub(super) const POPUP_SCRIPT: &str = concat!(
    "const POPUP_CSS = `",
    include_str!("../inject/popup.css"),
    "`;",
    include_str!("../inject/popup.js")
);

/// Has the page reconnect after the computer sleeps.
pub(super) const RESUME_SCRIPT: &str = include_str!("../inject/resume.js");

/// Adds "Switch account" to the server's page and reports who is signed in.
pub(super) const ACCOUNTS_SCRIPT: &str = concat!(
    "const ACCOUNTS_CSS = `",
    include_str!("../inject/accounts.css"),
    "`;",
    include_str!("../inject/accounts.js")
);
