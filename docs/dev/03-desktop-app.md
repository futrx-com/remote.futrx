# Desktop app

The desktop app is a [Tauri](https://v2.tauri.app) shell for macOS, Windows and Linux. It has a window for each account: it asks for a server address, then shows that server's web app there. The only UI it bundles is the connect screen. The logo covers the window while either loads ([splash.js](../../frontend/config/desktop/src/inject/splash.js)).

## Why it loads the server's UI

- Session and preview cookies are `SameSite=Lax`, and the server rejects requests and WebSockets from other origins. A bundled UI would need a proxy or a weaker check.
- Installed applications load their UI from the server into the page.
- Servers update on their own schedule. The UI always matches the API it calls.

So a change to the web app reaches desktop users when their server updates, with no new installer.

## Where things live

| Path, under `frontend/` | Holds |
| --- | --- |
| `config/desktop/src/` | The Rust shell: `main.rs`, the commands pages call, server addresses, updates |
| `config/desktop/src/accounts/` | The saved accounts, and switching between them |
| `config/desktop/src/shell/` | App state, menus, tray, links, zoom, badge |
| `config/desktop/src/window/` | Creating the windows, downloads, loading page scripts |
| `config/desktop/src/inject/` | Scripts and styles the app adds to a server's page |
| `config/desktop/capabilities/` | What the connect screen may call |
| `src/screens/connect/ui/desktop/` | The connect screen |
| `src/core/transport/shell/desktopBridge.ts` | The only file that calls the shell |

The web app asks `useDesktop().isDesktop` when it has to behave differently: alerts, external links, opening editors, Google and Apple sign-in, and **Switch account**.

## Accounts

**Switch account** in the account menu, and the **Accounts** menu (Ctrl or ⌘ with 1-9), list the accounts, add one and remove the shown one. The first opens a list on the page, drawn with the page's theme ([accounts.css](../../frontend/config/desktop/src/inject/accounts.css)). The app adds the account menu entry itself ([accounts.js](../../frontend/config/desktop/src/inject/accounts.js)), so it works with any server. It finds that menu by its "Account menu for …" label: check the app when renaming it.

Every account has its own window and cookie store. They all stay loaded, so switching is immediate and alerts arrive from each. Two accounts on one server can both be signed in, except on macOS before 14, where they share cookies. In full screen, each account has its own space.

`~/remote/accounts.json` lists each account's server and email. The app never sees or stores a password: people sign in on the server's own page, and the session cookie stays in that account's store.

## What a server's page may do

The page gets nine commands, listed in `src/window/mod.rs`: show a notification, set the unread badge, open a web or mail link in the system browser, name its account by email, and open, read and use the account list. It gets no access to files or processes. Installed applications run in the same page, so they can call these too.

The grant covers one origin in one account's window, and a window never moves to another server. The connect screen's own commands are limited to the bundled page. For its account list, a server's page and the applications in it can read every account's server and email, and can switch accounts. Removing one is confirmed in a dialog the page cannot answer.

On Linux, Tauri cannot tell an embedded frame's request from its window's. Frames are not given the key that commands require, but do not add a command that would be harmful if one reached it.

## Behaviour to know about

- **Alerts** arrive over the workspace socket while the app is running, even with its window closed. They stop when you quit. Clicking one does not open its chat.
- **After sleep**, [resume.js](../../frontend/config/desktop/src/inject/resume.js) has the page reconnect, and on macOS a page whose process the system ended is loaded again.
- **Closing the window** hides it. On macOS the Dock icon brings it back, and there is no menu bar icon. Windows and Linux use a tray icon. Some Linux desktops show none; starting the app again brings the window back.
- **The unread badge** is not available on Windows.
- **Google and Apple sign-in** happen in the system browser: the app shows a code, you type it in the browser, and the app collects the session. The server must be new enough to have `/auth/google/start`.
- **Links** of the form `remote://chats/<id>` open that chat.

## Build and test

Install Rust and the [Tauri prerequisites](https://v2.tauri.app/start/prerequisites/). Then, from `frontend/`:

```sh
npm ci
npm run dev:desktop       # run it
npm run build:desktop     # build installers for this system
npm run typecheck:desktop
cargo test --manifest-path config/desktop/Cargo.toml
```

Development builds also accept `http://localhost` as a server address.

## Releases

A tag build carries its tag's version, and a test build the latest release tag's. `package.json`'s version is only what a local build shows.

The [desktop workflow](../../.github/workflows/desktop-release.yml) builds installers for macOS (Apple Silicon and Intel), Windows (x64 and ARM) and Linux (x64 and ARM). Pull requests that touch the app get test builds as workflow artifacts. A version tag attaches the installers to its release.

Signing uses the repository secrets named at the top of the workflow. Without them, macOS and Windows warn users before opening the app.

The macOS `.dmg` opens on [dmg-background.png](../../frontend/config/desktop/icons/dmg-background.png), 660×400 drawn at twice that size. The icon positions in `tauri.conf.json` match its arrow.

## Updates

The app updates from the GitHub releases of the repository that built it. It reads `latest.json` from the latest release at start, every six hours and from **Check for Updates…** (in the **Remote** menu on macOS, **Updates** elsewhere), asks before installing, and restarts. The updater picks the file for the system, processor and package: app bundle, NSIS, MSI, AppImage, deb or rpm. Installing a deb or rpm asks for the administrator password.

Updates work only in tag builds made with an update key; in other builds the menu item says so. Make one once, from `frontend/config/desktop/`:

```sh
npm run tauri -- signer generate -w ~/.tauri/remote-update.key
```

Set the repository secrets `TAURI_SIGNING_PRIVATE_KEY` (the key file) and `TAURI_SIGNING_PRIVATE_KEY_PASSWORD`, and the variable `TAURI_UPDATER_PUBKEY` (the `.pub` file). Keep the key: installed apps accept only updates signed with it. Apps built before the key was set have to be reinstalled by hand once. [updates.rs](../../frontend/config/desktop/src/updates.rs) holds the app's side.

## macOS title bar

On macOS the window has no title bar: the window buttons sit on the page. The app makes room by itself, so this works with any server. [titlebar.js](../../frontend/config/desktop/src/inject/titlebar.js) adds [titlebar.css](../../frontend/config/desktop/src/inject/titlebar.css) to the page and lets its headers drag the window. A closed sidebar leaves the window entirely, and its button stays beside the window buttons. Both files select the web UI by class name and by the sidebar's "Collapse sidebar" and "Expand sidebar" labels: check the app when renaming those. Windows and Linux keep their own title bars.

## macOS scrollbars

[scrollbars.css](../../frontend/config/desktop/src/inject/scrollbars.css) gives every scrolling area the web app's thin scrollbar. It turns off `scrollbar-width` and `scrollbar-color`, which this WebKit would otherwise draw as the system's wide bar, and leaves `.no-scrollbar` areas hidden.

## Application panel

An application's address (a host under the server's, or a `/apps/` launch) opens in a panel over the workspace instead of a new window. [popup.js](../../frontend/config/desktop/src/inject/popup.js) takes over `window.open` and `target="_blank"` links for those. Closing the panel keeps the page loaded, up to the last five, so reopening is instant. They are dropped when the app quits or the workspace reloads.
