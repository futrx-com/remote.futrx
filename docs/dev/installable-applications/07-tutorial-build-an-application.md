# Add a chat action to an app

Create an **Open in Cursor** button in the chat header, add a confirmation
popup and check that it appears only in the project where you installed
it. This example needs a browser extension and a manifest. It runs without
a container installer.

The example sends a `cursor://file` link to the device running the browser.
It works when that device has Cursor and can access the same path. A path
such as `/workspace` normally belongs to the project’s container. Opening
a link does not copy files to your laptop or connect a local editor to
that container. For remote editing in the browser, use
[Code Server](../wildcard-https.md).

## 1. Create the directory

Use a local Remote checkout so the test server embeds your changes. Publish the app from the separate marketplace repository in [step 10](#10-ship-it).

From the repository root:

```bash
mkdir -p applications/open-in-cursor/ui/{scripts,style,views,assets}
```

The directory name is the application id. Use lowercase letters, digits, and dashes.

## 2. Write `application.json`

```bash
cat > applications/open-in-cursor/application.json <<'JSON'
{
  "id": "open-in-cursor",
  "name": "Open in Cursor",
  "description": "Adds a chat-header action that opens the current workspace in Cursor.",
  "category": "development",
  "version": "1",
  "icon": "ui/assets/logo.svg",
  "scopes": ["global", "project"]
}
JSON
```

Notes:

- `id` **must** equal the directory name.
- With no `infra/install.sh`, no container, port, or install script is involved.
- We omit the `ui` block entirely: the layout convention finds
  `scripts/main.js`, every `.css` under `style/`, and every `.html` under
  `views/`. See [02 — application.json reference](02-application-json.md).
- `icon` points into our own `ui/`, so we ship our own mark.

## 3. Add the icon

```bash
cat > applications/open-in-cursor/ui/assets/logo.svg <<'SVG'
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none"
     stroke="currentColor" stroke-width="1.6" stroke-linecap="round"
     stroke-linejoin="round">
  <path d="M12 3 21 8v8l-9 5-9-5V8l9-5Z"/>
  <path d="m9 10 3 2 3-2M12 12v5"/>
</svg>
SVG
```

`stroke="currentColor"` makes it follow the theme. See
[09 — Styling and icons](09-styling-and-icons.md).

## 4. Write the entry module

```bash
cat > applications/open-in-cursor/ui/scripts/main.js <<'JS'
// Adds a chat-header action that opens the chat's workspace in Cursor.

const CURSOR_ICON =
  '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" ' +
  'stroke-linecap="round" stroke-linejoin="round">' +
  '<path d="M12 3 21 8v8l-9 5-9-5V8l9-5Z"/><path d="m9 10 3 2 3-2M12 12v5"/></svg>';

export default function activate(remote) {
  remote.ui.addIconButton(remote.slots.chatHeaderActions, {
    icon: CURSOR_ICON,
    label: "Open in Cursor",
    title: "Open this workspace in Cursor",
    order: -50,
    // The chat header always carries a cwd, but a guard costs nothing and
    // documents the dependency.
    when: (context) => Boolean(context.cwd),
    onClick: (context) => open(remote, context),
  });
}

function open(remote, context) {
  const url = `cursor://file${context.cwd.split("/").map(encodeURIComponent).join("/")}`;
  remote.log("opening", url);
  window.open(url, "_blank", "noopener");
}
JS
```

That is a working application. Everything below is refinement.

## 5. Add a confirmation popup

Opening a `cursor://` link silently fails if Cursor is not installed, so show
what we tried. Add a view:

```bash
cat > applications/open-in-cursor/ui/views/opened.html <<'HTML'
<div class="cursor-ext">
  <p class="cursor-ext__lead">Asked your browser to hand this workspace to Cursor:</p>
  <pre class="cursor-ext__url" data-field="url">…</pre>
  <p class="cursor-ext__hint">
    Nothing happened? Cursor may not be installed, or your browser may be
    blocking the <code>cursor://</code> handler.
  </p>
</div>
HTML
```

and its stylesheet — remember Tailwind is **not** available here, so style with
the platform's CSS custom properties:

```bash
cat > applications/open-in-cursor/ui/style/cursor.css <<'CSS'
.cursor-ext__lead,
.cursor-ext__hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.55;
  color: rgb(var(--fg-muted));
}

.cursor-ext__url {
  margin: 8px 0;
  overflow-x: auto;
  border-radius: 6px;
  background: rgb(var(--bg-inset-rgb));
  padding: 8px 10px;
  font-size: 12px;
  color: rgb(var(--fg));
}
CSS
```

Replace the `open` function from step 4 with the following code.

```js
function open(remote, context) {
  const url = `cursor://file${context.cwd.split("/").map(encodeURIComponent).join("/")}`;
  remote.log("opening", url);
  window.open(url, "_blank", "noopener");

  remote.ui.openPopup({
    title: "Open in Cursor",
    width: 460,
    mount: (body) => {
      void remote.views.load("opened").then((html) => {
        body.innerHTML = html;
        const field = body.querySelector('[data-field="url"]');
        if (field) field.textContent = url;
      });
    },
  });
}
```

## 6. Build and run

The catalog is embedded in the binary, so a rebuild is required:

```bash
(cd backend && go build ./... && go test ./internal/modules/applications/...)
```

If `application.json` is malformed or the `ui` block names a missing file, this is
where you find out — the registry validates every entry at load.

Then run the stack:

```bash
cd backend  && go run ./cmd/remote      # terminal 1
cd frontend && npm run dev              # terminal 2
```

## 7. Install it

First install the app in a single test project. In project settings, open
**Applications → Available**, choose **Install in project** and confirm.
Open a chat in that project and look for the button in the header.

For a separate administrator test, open **Settings → Applications →
Installed**, expand the app and choose **Install globally**. Check
[how global installation works](08-scoping-and-visibility.md#where-a-global-install-lands)
first. By default this action installs copies in existing projects.

## 8. Iterate

Editing `ui/` files requires a **backend rebuild**, because the assets are
embedded in the binary — `npm run dev` will not pick them up. The loop is:

```bash
# after editing anything under ui/
cd backend && go build -o /tmp/remote ./cmd/remote && /tmp/remote
```

then reload the browser. The extension's assets are served with
`Cache-Control: private, max-age=300`, so a hard reload (or DevTools with
"Disable cache") avoids a stale module during rapid iteration.

## 9. Check the scope behaviour

Install it **in one project only**, then:

- Open a chat in that project → the button is there.
- Open a chat in another project → it is gone.
- Stop the app on its installed row → it disappears everywhere.
- Start it again → it comes back.

If that is not what you see, [14 — Troubleshooting](14-troubleshooting.md).

## 10. Ship it

Add a `README.md` explaining the local path requirement. Move the app
from your Remote checkout into your fork of
[futrx-com/remote-applications](https://github.com/futrx-com/remote-applications)
and run the marketplace check.

```bash
# in a fork of remote-applications, with a Remote checkout in .core
mkdir -p applications/o
mv /path/to/remote.futrx/applications/open-in-cursor applications/o/open-in-cursor
tools/marketplace check open-in-cursor
git add applications/o/open-in-cursor
git commit -m "Add Open in Cursor v1 to the application catalog"
```

Open a pull request that changes only this app. After it is merged and
released, an administrator adds it from **Settings → Applications →
Marketplace**. Until then, try it the way sections 6–9 do, in a local
checkout, or deploy that working tree to QA with `npm run qa:deploy-local`.

Remember that a `ui/` directory is frontend code running on the main origin
with the SPA's privileges — it gets the same review as any other frontend
change. See [13 — Security model](13-security-model.md).

## Where to go next

- Add the button to more surfaces — [05 — Slots](05-slots.md).
- Read installed apps or project data — [12 — HTTP API](12-http-api.md).
- Compare against a fixture that exercises everything —
  [10 — Fixtures](10-fixtures.md).
- Add an install script so the application also provisions something —
  [04 — Install scripts](04-install-scripts.md). No manifest discriminator changes.
- Add a `backend/` directory so it can do work on the *server* and not only in
  the browser — [15 — Application backends](15-application-backends.md). That is the step
  from "a button that calls an existing endpoint" to "a button that calls an
  endpoint this application brought with it".
