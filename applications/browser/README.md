# Browser

See the [user guide](USER-GUIDE.md) and [architecture overview](OVERVIEW.md).

Everyone with access to the project's Browser drawer shares one Chromium
context, including its open tabs and website sign-ins. Each drawer keeps its
own selected tab. Select an existing tab to see the same page someone else is
using, or open a new tab to browse alongside them. Navigation and closing a
tab affect everyone viewing that tab.

The shared context uses Chromium's on-disk profile. Tabs and site sign-ins
survive viewer disconnects and the Browser's idle shutdown. Everyone with
access to this Browser can use the same signed-in sites.

## Install and open

1. In Remote, open **Settings → Applications** and install **Browser**
   in a project. The installer downloads the pinned Chrome for Testing build,
   and creates the unprivileged `browser` user.
2. Click the **Browser drawer** globe in a chat in that project. The
   drawer starts Chromium on first use and connects automatically.

The drawer shows only the page: Chromium streams the active tab through a
DevTools screencast sized to the drawer, and clicks, scrolling, typing, and
paste are forwarded back. Chromium's own toolbar and infobars never appear.
The toolbar offers tabs, address entry and search, navigation, full screen,
find in page, PNG capture, and current-tab history. Cmd/Ctrl+L selects the
address, Cmd/Ctrl+R reloads, and Alt+T opens a new tab.

Each viewer starts with sharp JPEG frames sized for their display. Sustained
slow acknowledgments lower that viewer’s stream quality, and sustained fast
acknowledgments restore it.

A link that opens a new tab selects it in the drawer that opened it. Tabs
opened from another drawer or by an agent appear in the tab strip while you
keep viewing your current tab.

Closing the last tab leaves a blank one, so the context remains ready to use.

The device that most recently opens a tab sets its viewport and rendering
density, up to 2×. Other viewers see the live page scaled to fit their drawer.
When the latest viewer leaves, control returns to the most recent viewer still
on that tab. Tabs without a viewer use a small default viewport.

## Open links from the project terminal

Open the Browser drawer before using the CLI. Agents and terminal commands
see all shared tabs. Use `browser tabs` and `browser --tab ID` to target the
intended page. Chat turns can use the sender's selected tab as the CLI default.

```bash
/opt/remote-browser/open-url.mjs https://example.com/
BROWSER=/opt/remote-browser/open-url.mjs claude auth login
```

The second command depends on Claude honoring `BROWSER`. If Claude prints a
link, paste it into the drawer's address field.

## How it is put together

The viewer is part of Remote's own page: the extension's scripts draw the
toolbar, tabs and canvas straight into the drawer. There is no separate page,
iframe, hostname or certificate for the application.

```mermaid
flowchart LR
    Drawer["Drawer UI (in Remote's page)"] -->|"request a connection ticket"| Backend["Browser host backend (Go)"]
    Drawer -->|"WebSocket"| Remote["Remote (session, membership)"]
    Remote -->|"relay over the LXD bridge"| Service["Browser service (in the container)"]
    Service -->|"DevTools, loopback"| Chromium
    Agent["browser command"] -->|"DevTools, loopback"| Chromium
```

- **UI** (`ui/`) sends input and toolbar commands over one socket and receives
  tab updates and binary JPEG frames on the same connection. It reconnects
  with backoff after a network interruption.
- **Host backend** (`backend/`) issues a short-lived, single-use ticket signed
  with the install's access token.
- **Service** (`infra/server.mjs`) subscribes to Chromium's tab events. It
  limits the number of frames in flight and keeps the newest pending frame,
  so a slow link does not build up a queue of stale images.

## Chromium, sandbox, and profile

Headless Chromium runs as the unprivileged `browser` user with its sandbox
**on**, supervised by `browser-chrome` with a 1.5 GB memory cap and a two-core
CPU cap. Its DevTools port listens on
`127.0.0.1:9222` only, and agents drive the same instance through it.

Chromium's default profile is `/workspace/.browser/profile` and survives
container replacement. Browser restores the last session on startup so session
cookies and open tabs survive the idle shutdown. Remote re-owns the workspace
to container root whenever a project container launches, so the launcher gives
the profile back to the `browser` user on every start. On first install a
profile left by the retired built-in Agent Browser
(`/workspace/.browser-gui/profile`) is copied there.

If Chromium's sandbox cannot start on a host (for example unprivileged user
namespaces are disabled), the launcher logs the reason to
`/workspace/.browser/browser.log`. Running
`touch /workspace/.browser/allow-no-sandbox` then starts Chromium
without the sandbox; do this only where the container is the sole boundary.

## Lifecycle

Remote supervises the service as `remote-browser.service`, listening on port
8856 inside the container for the authenticated socket relay. The launcher is `/opt/remote-browser/browser-up.sh`
(`start|stop|restart|status`). The app stops Chromium after 20 minutes with no
request to the service and no open DevTools connection. Uninstalling stops it and
removes application files and the Chrome install; the profile is preserved.
