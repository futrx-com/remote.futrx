# Browser

The Browser application displays the same Chromium instance agents access
through CDP. Each project has its own Chromium profile, tabs, and cookies.

## Install and open

1. In Remote, open **Settings → Applications** and install **Browser**
   in a project. The installer downloads the pinned Chrome for Testing build,
   creates the unprivileged `browser` user, and sets up a virtual display.
2. Click the **Browser drawer** globe in a chat in that project. The
   drawer starts Chromium on first use and connects automatically.

The drawer shows only the page: Chromium streams the active tab through a
DevTools screencast sized to the drawer, and clicks, scrolling, typing, and
paste are forwarded back. Chromium's own toolbar and infobars never appear.
The toolbar offers tabs, address entry and search, navigation, full screen,
find in page, PNG capture, and current-tab history. Cmd/Ctrl+L selects the
address, Cmd/Ctrl+R reloads, and Alt+T opens a new tab.

The stream is sharp on high-density displays because the launcher starts
Chromium at 2x device scale; 1x displays receive downscaled frames. While you
scroll, drag or page through a page, the stream switches to smaller,
lower-quality frames (about a third of the size) and returns to full quality
shortly after the input stops.

Cmd/Ctrl-click, middle-click, and links that open a new tab all move to the
new tab. A tab opened by an agent stays in the background unless it is still
frontmost a moment later.

Closing the last tab leaves a blank one, because Chromium exits when its last
tab closes and would end the agents' session too.

While the drawer is open, the active tab's viewport matches the drawer size;
it returns to the window size when the drawer disconnects.

## Open links from the project terminal

With the drawer open, run:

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
    Drawer["Drawer UI (in Remote's page)"] -->|"backend routes"| Remote["Remote (session, membership)"]
    Remote --> Backend["Browser host backend (Go)"]
    Backend -->|"HTTP over the LXD bridge + token"| Service["Browser service (in the container)"]
    Service -->|"DevTools, loopback"| Chromium
    Agent["browser command"] -->|"DevTools, loopback"| Chromium
```

- **UI** (`ui/`): the viewer. It sends DevTools commands in batches and
  long-polls for events and the newest screencast frame, because Remote's
  backend routes carry no WebSocket. Three polls stay in flight so round trips
  overlap, and each poll uses its own URL, since the browser's HTTP cache lets
  only one request per URL run at a time. A closed pane stops its live view.
- **Host backend** (`backend/`): relays the drawer's calls to the container
  service and adds the install's access token. It holds no state.
- **Service** (`infra/server.mjs`): runs in the container, drives Chromium, and
  keeps the newest frame per live view, acknowledging frames only as they are
  delivered so Chromium never paints faster than the view can take. Callers
  inside the container are accepted as they are; anyone else must send the
  install's access token, which Remote generates at install time.

Measured with the real service and viewer behind a relay that adds network
delay (frames per second on an animating page / while scrolling a text-heavy
page): no delay 60 / 58, a 64 ms round trip 44 / 39, a 150 ms round trip
19 / 13.

Two details keep scrolling smooth. Command batches are numbered and sent up to
three at a time, and the service applies them in order, so input does not
advance once per round trip. And a poll that only has command replies waits a
moment for a frame to join them: otherwise polls are spent on replies while
Chromium's frames arrive with nobody waiting and are dropped.

## Chromium, sandbox, and profile

Chromium runs as the unprivileged `browser` user with its sandbox **on**, as
two supervised services (`browser-xvfb` and `browser-chrome`)
with a 1.5 GB memory cap and a two-core CPU cap. Its DevTools port listens on
`127.0.0.1:9222` only, and agents drive the same instance through it.

The profile, with saved logins, is `/workspace/.browser/profile`, so it
survives container replacement. Remote re-owns the workspace to container root
whenever a project container launches, so the launcher gives the profile back
to the `browser` user on every start. On first install a profile left by the retired
built-in Agent Browser (`/workspace/.browser-gui/profile`) is copied there.

If Chromium's sandbox cannot start on a host (for example unprivileged user
namespaces are disabled), the launcher logs the reason to
`/workspace/.browser/browser.log`. Running
`touch /workspace/.browser/allow-no-sandbox` then starts Chromium
without the sandbox; do this only where the container is the sole boundary.

## Lifecycle

Remote supervises the service as `remote-browser.service`, listening on port
8856 inside the container for the host backend (the application declares no
web route or host port). The launcher is `/opt/remote-browser/browser-up.sh`
(`start|stop|restart|status`). The app stops Chromium after 20 minutes with no
request to the service and no open DevTools connection. Uninstalling stops it and
removes application files and the Chrome install; the profile is preserved.
