# Desktop app

The desktop app is a [Tauri](https://v2.tauri.app) shell for macOS, Windows and Linux. It asks for a server address, then shows that server's web app in its own window. The only UI it bundles is the connect screen.

## Why it loads the server's UI

- Session and preview cookies are `SameSite=Lax`, and the server rejects requests and WebSockets from other origins. A bundled UI would need a proxy or a weaker check.
- Installed applications load their UI from the server into the page.
- Servers update on their own schedule. The UI always matches the API it calls.

So a change to the web app reaches desktop users when their server updates, with no new installer.

## Where things live

| Path, under `frontend/` | Holds |
| --- | --- |
| `config/desktop/src/` | The Rust shell: connect, window, menu, tray, links, downloads |
| `config/desktop/capabilities/` | What the connect screen may call |
| `src/screens/connect/ui/desktop/` | The connect screen |
| `src/core/transport/shell/desktopBridge.ts` | The only file that calls the shell |

The web app asks `useDesktop().isDesktop` when it has to behave differently: alerts, external links, opening editors, Google and Apple sign-in, and **Change server**.

## What a server's page may do

The page gets four commands, listed in `src/window.rs`: show a notification, set the unread badge, open a web or mail link in the system browser, and change server. It gets no access to files or processes. Installed applications run in the same page, so they can call these too.

The grant covers one origin in the main window. A grant cannot be withdrawn while the app runs, so changing server restarts it.

On Linux, Tauri cannot tell an embedded frame's request from its window's. Frames are not given the key that commands require, but do not add a command that would be harmful if one reached it.

## Behaviour to know about

- **Alerts** arrive over the workspace socket while the app is open or in the tray. They stop when you quit. Clicking one does not open its chat.
- **Closing the window** hides it in the tray. Some Linux desktops show no tray icon. Starting the app again brings the window back.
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

The [desktop workflow](../../.github/workflows/desktop-release.yml) builds installers for macOS (Apple Silicon and Intel), Windows (x64 and ARM) and Linux (x64 and ARM). Pull requests that touch the app get test builds as workflow artifacts. A version tag attaches the installers to its release.

Signing uses the repository secrets named at the top of the workflow. Without them, macOS and Windows warn users before opening the app. There is no auto-update yet: it needs a signing key that must be kept for the life of the app.

## macOS title bar

On macOS the window has no title bar: the window buttons sit on the page. The app does this only when the server's `index.html` carries `<meta name="remote-titlebar" content="overlay">`, so an older server keeps the normal title bar instead of having its logo covered. The app then sets `data-titlebar="overlay"` on the page, and [desktop-titlebar.css](../../frontend/src/styles/desktop-titlebar.css) makes room. The window is dragged by elements marked `data-tauri-drag-region`. Windows and Linux keep their own title bars.

## Frame rate on macOS

WebKit holds pages to 60 frames a second by default. [frame_rate.rs](../../frontend/config/desktop/src/frame_rate.rs) turns that off with a private WebKit call, which the Mac App Store does not accept.
