# 06 — Extension API reference

The `remote` object is what an application's entry module receives. It is the public
surface a extension author writes against, defined in
[`frontend/src/modules/applications/state/memory/web/extensionApi.web.ts`](../../../frontend/src/modules/applications/state/memory/web/extensionApi.web.ts).

Agent execution controls live in the host backend SDK as `Runtime.AgentTurns`,
served through `rpc.ServeWithRuntime` with the manifest opt-in. A UI extension
can ask its own backend to create or inspect work through `remote.backend.call`;
the browser `remote` object has no agent-turn methods. See
[25 — Application agent runtime](25-application-agent-runtime.md).

## The entry module

`ui/scripts/main.js` (or whatever `ui.entry` names) is imported once per
session, after sign-in, and its **default export** is called with the API:

```js
export default function activate(remote) {
  // register contributions here
}
```

A named `activate` export is accepted as a fallback. The function may be
`async`; the host awaits it. If it throws, everything it registered is dropped
and the failure is logged — the rest of the interface is unaffected.

It runs **once**, not per navigation. Do not put per-view logic in it; put it
in a slot's render function, which runs whenever that surface mounts.

## `remote` at a glance

```js
remote.apiVersion              // 1
remote.application                   // { id, name, version, icon, web }
remote.install                 // { global, projectIds }
remote.slots                   // { chatHeaderActions: "chat.header.actions", … }

remote.ui.register(slot, render, options?)      → dispose
remote.ui.addButton(slot, button)               → dispose
remote.ui.addIconButton(slot, button)           → dispose
remote.ui.openPopup(options?)                   → { body, close }
remote.ui.registerDrawer(options)               → dispose
remote.ui.refreshVisibility()                   // re-run every `when`

remote.views.load(name)        // Promise<string>
remote.views.url(name)         // string | null
remote.assets.url(path)        // string

remote.backend.available                        // boolean
remote.backend.instances                        // [{ instanceId, scope, projectId }]
remote.backend.call(path, options?)             → Promise<parsed JSON>
remote.backend.fetch(path, options?)            → Promise<Response>
remote.backend.describe(target?)                → Promise<descriptor>
remote.backend.url(path, target?)               // string

remote.files.registerOpener(open)                → dispose
remote.files.open({ chatId, projectId, cwd, path }) → "media" | "editor" | "blocked" | "download" | "ignored"
remote.files.editorUrl({ chatId, projectId, cwd, path }) → string | null

remote.events.on(name, handler)                 → dispose

remote.log(...args)
```

---

## `remote.apiVersion`

Integer, currently `1`. Bumped only on a breaking change to this object. Guard
against a newer or older host if you care:

```js
if (remote.apiVersion !== 1) return;
```

## `remote.application`

`{ id, name, version, icon, web }` — current catalog metadata, refreshed when the host reconciles applications.
`web`, when declared, contains `{ port, subdomain? }`.
`remote.application.id` is the value to compare against `context.instance?.applicationId`.

## `remote.install`

Where this copy was installed, and therefore where it renders:

```ts
{ global: boolean, projectIds: string[] }
```

**Read-only, and not advisory.** The registry enforces scope on every render
regardless of what your code does; this field exists so an extension can
*explain* itself, not widen its reach. See
[08 — Scoping and visibility](08-scoping-and-visibility.md).

## `remote.slots`

The slot-name constants. Always use these rather than string literals — see
[05 — Slots](05-slots.md) for the full table.

---

## `remote.ui.register(slot, render, options?)`

The general form. `render` draws into a plain DOM element:

```js
const dispose = remote.ui.register(
  remote.slots.applicationsPanel,
  (host, context) => {
    host.innerHTML = "<p>Hello from my backend</p>";
    const timer = setInterval(() => {}, 1000);
    return () => clearInterval(timer);
  },
  { order: 10, when: (context) => context.scope === "project" }
);
```

| Parameter | Notes |
|---|---|
| `slot` | A value from `remote.slots`. An unknown name logs a warning and is dropped. |
| `render(host, context)` | `host` is an empty `<div>` you own. Return a cleanup function, or nothing. |
| `options.order` | Ascending; default `0`. Ties keep registration order. |
| `options.when(context)` | Return `false` to skip this contribution for that context. Call [`remote.ui.refreshVisibility()`](#remoteuirefreshvisibility) when something it reads changes. |

Returns a disposer. Calling it removes the contribution; calling it twice is
safe.

## `remote.ui.addButton(slot, button)`

A labelled button in the app's style. Best for the application-card slot.

```js
remote.ui.addButton(remote.slots.applicationCardActions, {
  label: "Connect",
  title: "Show connection details",       // tooltip; optional
  icon: '<svg …>…</svg>',                 // optional, rendered before the label
  variant: "solid",                       // "ghost" (default) | "solid"
  order: -10,
  when: (context) => context.instance?.applicationId === remote.application.id,
  onClick: (context) => { … },
});
```

`ghost` blends into surrounding chrome; `solid` reads as a primary action.

## `remote.ui.addIconButton(slot, button)`

An icon-only button for the app's chrome. **The slot decides the size** — pass
the mark and an accessible name, not dimensions.

```js
remote.ui.addIconButton(remote.slots.chatHeaderActions, {
  icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" ' +
        'stroke-width="1.8"><path d="M12 5v14M5 12h14"/></svg>',
  label: "Open in Cursor",     // required: aria-label, and the tooltip default
  title: "Open this workspace in Cursor",   // optional tooltip override
  order: -100,
  when: (context) => Boolean(context.cwd),
  onClick: (context) => window.open(`cursor://${context.cwd}`),
});
```

Rules for the icon SVG:

- **Omit `width` and `height`** — the slot sizes it.
- Use `stroke="currentColor"` (or `fill="currentColor"`) so it follows the
  surface's hover and theme colours.
- `viewBox="0 0 24 24"` matches the app's own icons.

`label` is required and is not rendered: it is the button's accessible name, so
write it as one ("Open in Cursor", not "cursor").

## `remote.ui.openPopup(options?)`

A modal with the app's chrome — border, backdrop, close button, Escape and
backdrop-click to dismiss.

```js
const handle = remote.ui.openPopup({
  title: "Connection",
  width: 460,                     // body max width in px; clamped to viewport
  html: "<p>Static markup</p>",   // optional
  mount: (body) => {              // optional; body is the content element
    void remote.views.load("popup").then((html) => {
      body.innerHTML = html;
      body.querySelector("[data-action]")?.addEventListener("click", …);
    });
    return () => { /* optional cleanup on close */ };
  },
});

handle.body    // the content element
handle.close() // close it yourself
```

Use `mount` whenever the content needs wiring; use `html` for static markup.

## `remote.ui.registerDrawer(options)`

Adds a pane on the right of the chat, alongside history
and preview panes. Remote provides a toggle after the `chatHeaderActions`
slot, a header with a close button, and a resize handle on the left edge.
Your extension fills the body.

```js
const dispose = remote.ui.registerDrawer({
  id: "logs",                     // lowercase letters, digits, hyphens
  title: "Logs",                  // the pane's heading
  label: "Service logs",          // the toggle's name; defaults to title
  icon: '<svg viewBox="0 0 24 24">…</svg>',
  order: 0,                       // optional; among drawer toggles
  defaultWidth: 560,              // optional; px until the user drags
  minWidth: 420,                  // optional
  when: (target) => Boolean(target.projectId),   // optional
  mount: (body, context) => {
    // context: { chatId, projectId, cwd, setStatus, setActions }
    context.setStatus({ label: "Connected", active: true });
    context.setActions?.([
      { id: "refresh", label: "Refresh", icon: '<svg viewBox="0 0 24 24">…</svg>', onClick: reload },
    ]);
    body.append(…);
    return () => { /* cleanup */ };
  },
});
```

| Behaviour | Detail |
|---|---|
| Scope | A project installation's drawer appears only in that project's chats, following the same scope rules as slots. Use `when` to limit it further; it receives `{ chatId, projectId, cwd }`. If `when` throws, the drawer is hidden. When the answer depends on something your application learns later, call [`remote.ui.refreshVisibility()`](#remoteuirefreshvisibility). |
| One pane at a time | Opening a drawer closes any other open workspace pane. Opening history, preview or another application drawer closes it. On a phone, the pane covers the chat. |
| `mount` lifecycle | Runs the first time the drawer is opened for a chat. The body then **stays mounted while the pane is closed**, so a connection or an editor in it survives closing and reopening. The cleanup runs when the user switches chat, when `chatId`, `projectId` or `cwd` changes, or when the drawer is removed. |
| Closed pane | A closed pane has zero width. Use a `ResizeObserver` to watch the body size if your content needs to pause while hidden. |
| `setStatus` | `setStatus({ label, active })` puts a line under the title and a dot beside it, green when `active` and grey when `false`. Omit `active` for the line without a dot. `setStatus(null)` removes both. |
| `setActions` | `setActions([{ id, label, icon, onClick, disabled, busy }])` draws icon buttons before the close button, styled like it. `busy` swaps the icon for a spinner and disables the button. Each call replaces the previous set; `setActions(null)` removes them. Buttons with an invalid or repeated `id` are skipped. Older hosts lack this method, so call it as `context.setActions?.(…)`. |
| Width | The user's width is remembered per browser under `remote.futrx.extensionDrawerWidth.<applicationId>-<id>`, clamped between `minWidth` and 1100 px, and always leaves 360 px for the chat. |
| `<iframe>` bodies | Remote disables pointer events on the body while resizing so an iframe cannot interrupt the drag. |
| Errors | If `mount` or cleanup throws, Remote logs the error and continues rendering the pane and chat. |
| Removal | The returned function removes the drawer. Uninstalling the application removes it too. |

If `id` is invalid or already registered by this application, Remote logs the
error and skips the drawer. The returned function does nothing.

Older hosts may report `apiVersion` 1 without supporting drawers. Check that
the method exists if your application needs to support them, as with
`files.registerOpener`:

```js
if (!remote.ui.registerDrawer) return;
```

The host backend API does not support WebSocket connections. A stream can
often be carried by ordinary backend calls instead; see the
[Terminal architecture](https://github.com/futrx-com/remote-applications/blob/main/applications/t/terminal/docs/architecture.md)
for an example. If your drawer really needs a WebSocket,
load a page from the application's
[web route](19-project-application-web-routes.md) in an iframe, so the page and
WebSocket share an origin.

## `remote.ui.refreshVisibility()`

Asks every surface to run its `when` predicates again: slot contributions and
drawers alike. Remote re-runs `when` when the chat, project, or installation
changes, but it cannot see state your application keeps. Call this after that
state changes.

A predicate must stay synchronous and cheap. Do the slow part elsewhere, keep
its answer, and let `when` read the answer:

```js
const hasRepository = new Map();   // chatId → boolean, once known

async function check(target) {
  try {
    const { repos } = await remote.backend.call("repos", {
      projectId: target.projectId,
    });
    hasRepository.set(target.chatId, repos.length > 0);
    remote.ui.refreshVisibility();
  } catch (error) {
    remote.log("repository check failed", error);
  }
}

remote.ui.registerDrawer({
  id: "history",
  title: "History",
  icon: '<svg viewBox="0 0 24 24">…</svg>',
  when: (target) => {
    if (!hasRepository.has(target.chatId)) {
      hasRepository.set(target.chatId, false);  // one check per chat
      void check(target);
    }
    return hasRepository.get(target.chatId);
  },
  mount: (body, context) => { /* … */ },
});

// An agent may have just created or cloned a repository.
remote.events.on("chat.run.finished", (event) => {
  if (!hasRepository.get(event.chatId)) void check(event);
});
```

| Behaviour | Detail |
|---|---|
| Coalesced | Calls in the same task become one re-evaluation, after the task ends. Calling it from inside `when` does not update the page mid-render. |
| Scope | Every predicate runs again, not only your application's. Keep predicates free of side effects other than starting work they have not already started. |
| Mounted drawers | An open or kept-alive drawer whose `when` now returns `false` is hidden and its `mount` cleanup runs, as when it is uninstalled. |

Older hosts lack this method. Check that it exists if your application
must support them:

```js
if (remote.ui.refreshVisibility) remote.ui.refreshVisibility();
```

## `remote.views.load(name)`

Fetches a view declared in the `ui` block and resolves to its HTML as a string.
Rejects if the name is not declared or the request fails.

```js
const html = await remote.views.load("panel");
host.innerHTML = html;
```

Views are plain HTML fragments — no template language. Fill them by querying
the result:

```js
host.querySelector('[data-field="count"]').textContent = String(n);
```

## `remote.views.url(name)`

The URL of a declared view, or `null` if the name is unknown. Useful for an
`<iframe>` or a manual `fetch`.

## `remote.assets.url(path)`

The URL of **any** file under the application's `ui/`, for applications, fonts, or data:

```js
img.src = remote.assets.url("assets/logo.svg");
```

`path` is relative to `ui/`. Paths that escape it are refused by the server
with a 404 — see [13 — Security model](13-security-model.md).

---

## `remote.backend`

The application's own application backend — the `backend/` directory beside your `ui/`. It is
present on every extension; applications that ship no backend simply report
`available: false`. The contract a backend implements is
[15 — Application backends](15-application-backends.md); this is the browser side of it.

### `remote.backend.available`

`false` when the application ships no `backend/`, or when none of its installs is
running. Degrade around it rather than letting every call throw:

```js
if (!remote.backend.available) {
  host.textContent = "Start this app to use its backend.";
  return;
}
```

### `remote.backend.instances`

`[{ instanceId, scope, projectId }]` — the running backends this extension may
call. An application installed globally **and** in two projects runs three processes,
which is why a call has to resolve to one of them. This list refreshes when the
extension host reconciles installations, including after a reinstall. Read it
when building a link; do not retain an installation ID across reconciliations.

### Choosing which one a call reaches

Every method takes an optional target:

| Target | Reaches |
|---|---|
| *(nothing)* | the global install, or the only one if there is no global |
| `{ projectId }` | that project's install, falling back to the global one |
| `{ instanceId }` | exactly that install; an unknown id throws |

`projectId` is a **preference, not a filter**, which is what makes the common
case a one-liner: pass the slot's context and a call follows the surface the
user is on, exactly as the extension's own visibility does.

```js
remote.ui.register(remote.slots.applicationsPanel, async (host, context) => {
  const health = await remote.backend.call("health", { projectId: context.projectId });
  host.textContent = `backend pid ${health.pid}`;
});
```

### `remote.backend.call(path, options?)`

Calls a route and resolves its parsed JSON body. Rejects with the backend's own
error message when the backend answers with a non-2xx status.

```js
const written = await remote.backend.call("kv/greeting", {
  method: "POST",                       // defaults to POST when a body is given
  body: { value: "hello" },             // JSON-encoded unless already a string
  query: { dryRun: false },
  headers: { "X-Request-Id": id },
  signal: controller.signal,
  projectId: context.projectId,
});
```

`path` is relative to the instance's `/backend/` prefix and matches the route
the backend declared — `"health"`, `"kv/greeting"`. Separators survive
encoding; segments are escaped.

### `remote.backend.fetch(path, options?)`

The same call, resolving the raw `Response`. Use it for a non-JSON body, a
stream, or when you want the status rather than an exception.

### `remote.backend.describe(target?)`

What the backend says about itself, including the routes it serves — useful for
building UI from the backend rather than duplicating its route list:

```js
const { descriptor, access, timeoutMs } = await remote.backend.describe();
for (const route of descriptor.routes ?? []) {
  console.log(route.method, route.path, route.description);
}
```

### `remote.backend.url(path, target?)`

The URL a call would use, for an `<iframe>`, a download link, or your own
`fetch`. Throws if no install can be resolved.

### What the backend sees

Not what you send. The server stamps the signed-in caller onto every request
and **withholds your cookies** from the backend, so a backend can authorize a
caller but cannot act as them. See
[13 — Security model](13-security-model.md#application-backends).

## `remote.events.on(name, handler)`

This is the **browser-side** event helper for one extension in one tab. It is
unrelated to the manifest `publishers` / `subscriptions` bus used by Go
backends. Browser code cannot use this API to publish or consume backend events;
see [18 — Backend event lifecycle](18-application-events.md) for that contract.

Subscribes to something the SPA finished doing, and returns a dispose
function. Use it when your extension has to react to the app rather than to a
click.

```js
remote.events.on("upload.completed", (event) => {
  remote.log(`${event.fileName} landed in ${event.directory}`);
});
```

| Event | Fires when | Payload |
|---|---|---|
| `upload.completed` | One chat attachment finished uploading and is on disk | `{ chatId, projectId?, fileName, directory, path, size, claim }` |
| `chat.run.finished` | The agent run in the chat open in this tab stopped streaming | `{ chatId, projectId?, cwd? }` |

`fileName` is the unique name the attachment was stored under, not the label
shown in the composer, and `path` is the container path the prompt hands the
agent.

Three properties are worth being deliberate about:

- **Nothing awaits your handler.** Its return value is discarded, so an
  `async` handler runs on its own and cannot delay the flow that emitted the
  event. A handler that throws is logged and the remaining handlers still run.
  The one exception is `claim`, below.
- **Events are browser-side.** `upload.completed` fires because *this tab*
  uploaded something. An agent or a terminal writing the same file emits
  nothing, and closing the tab mid-handler ends the work. `chat.run.finished`
  fires only for the chat on screen, once per run, whichever tab started it.
  Opening a chat, switching to another chat while a run streams, and runs in
  chats that are not open emit nothing. The event carries no outcome: a run
  that failed or was stopped can have changed the workspace too.
- **Subscriptions are dropped when your application is uninstalled**, so you do not
  have to dispose on the way out — though you may.

### `claim(work)` — moving an attachment

Call `event.claim(promise)` **synchronously from the handler** when you are
moving the file somewhere else. Two things follow:

- The composer will not send until every claim settles. The prompt names the
  path it hands the agent, so it cannot be sent while that path is still
  changing.
- A claim resolving with a string replaces that path. Resolve with one only
  once the file is actually readable there.

```js
remote.events.on("upload.completed", (event) => {
  event.claim(moveToBucket(event).then((moved) => moved.path));
});
```

Rejecting, or resolving with nothing, leaves the attachment exactly as it is —
which is the outcome to prefer whenever the move did not fully succeed, because
the path the composer already holds still resolves. If your claim has not
settled within five minutes it is abandoned and the attachment is left alone,
so a claim you cannot settle must not delete anything.

`s3disk` uses this event to move attachments onto its mounted bucket and
delete them from `.uploads`; see its `ui/scripts/uploadSync.js` for a worked
example.

---

## `remote.log(...args)`

`console.info` tagged with the application id:

```js
remote.log("activated", remote.install.global ? "globally" : "per project");
// [extension:my-backend] activated globally
```

---

## Error handling

Every boundary is guarded, and every failure is local to one extension:

| What throws | What happens |
|---|---|
| The entry module | Everything it registered is dropped; it is not retried this session |
| A render function | That contribution's node stays empty; the surface renders |
| A cleanup function | Logged; the host element is emptied anyway |
| A `when` predicate | That contribution is hidden; others are unaffected |
| A click handler | Logged; other handlers keep working |
| An event handler | Logged; other subscribers still receive the event |
| `views.load` on an unknown name | The returned promise rejects |

Nothing an extension does can take down the SPA — but note this is about
*robustness*, not *security*. Extension code runs with the SPA's privileges; see
[13 — Security model](13-security-model.md).

## What the API deliberately does not offer

- **Arbitrary DOM access to the app.** You can reach `document` — it is the
  same origin — but nothing outside your host elements is supported, and Preact
  will overwrite your changes on the next render.
- **Replacing or reordering existing UI.** Slots add; they do not substitute.
- **A browser-side storage API.** Use `localStorage` under a key prefixed with
  your application id, the project secrets API through `fetch`, or — for anything
  that should live on the server — your application's own backend, which is given a
  private directory on the host.
- **Cross-extension messaging.** Two extensions share the page and can find
  each other through the DOM, but nothing is provided or supported.

## Calling the Remote API

There is no wrapper: use `fetch` with `credentials: "same-origin"` and you are
the signed-in user, subject to exactly their authorization.

```js
const response = await fetch(
  `/api/projects/${encodeURIComponent(context.projectId)}/applications`,
  { credentials: "same-origin" }
);
```

See [12 — HTTP API](12-http-api.md) for the applications endpoints.
## `remote.files.registerOpener(open)`

Registers a synchronous URL resolver for workspace files:

```ts
registerOpener(open: (request: {
  cwd: string;
  path: string;
  line?: number;
  column?: number;
}) => string | null): () => void
```

| Value | Meaning |
|---|---|
| `projectId` | Project selecting this opener; supplied by the registry, independently of the workspace path |
| `cwd` | Host workspace context; the link parser normalizes chat links to the workspace root, while Files passes the chat's cwd |
| `path` | In-container absolute path, normally `/workspace/...` |
| `line`, `column` | Optional positive positions parsed from `:line[:column]` in links |
| Return URL | Core uses the URL in a link or navigation; the callback should not open windows itself |
| Return `null` | This opener declines the request, so the next eligible opener may be tried |
| Returned disposer | Removes this registration; calling it again is harmless and an old disposer does not remove a newer replacement |

The URL builder belongs to the extension; the file-opener API does not require
the web-gateway feature. The following example assumes that separate gateway
is available. A custom editor that accepts `file`, `line` and `column` could
register this callback when it also has an application backend (adapt the URL
parameters to the editor's own contract):

```js
export default function activate(remote) {
  // Additive API: older hosts may still report apiVersion 1 without files.
  if (!remote.files?.registerOpener) return;
  remote.files.registerOpener(({ projectId, cwd, path, line, column }) => {
    const instance = remote.backend.instances.find(
      (candidate) => candidate.scope === "project" && candidate.projectId === projectId,
    );
    if (!instance || !path.startsWith("/workspace/")) return null;
    const url = new URL(location.origin);
    const label = remote.application.web?.subdomain;
    const project = cwd.match(/^\/var\/lib\/remote\/projects\/([a-z0-9][a-z0-9-]*)\/workspace(?:\/|$)/);
    if (!label || !project) return null;
    url.hostname = `${label}--${project[1]}.${url.hostname}`;
    url.searchParams.set("file", path);
    if (line) url.searchParams.set("line", String(line));
    if (column) url.searchParams.set("column", String(column));
    return url.toString();
  });
}
```

The callback is scoped to the project's running installation through the
extension host's `projectIds`, not through a project ID chosen by the callback.
A global installation alone does not make an opener available everywhere.
One opener is stored per application; registering again replaces it. Among
eligible applications, the first nonempty URL in registry iteration order
wins. There is no priority argument or preferred-editor setting. Throws are
logged and the next opener can be tried. Promises are not supported.

Scope updates happen during extension sync. Unloading the extension removes
its opener automatically; the returned disposer lets the extension remove it
earlier. Do not rely on returning the disposer from `activate`: the current
host awaits activation but does not consume its return value as a destructor.

Extensions call `remote.files.open(request)` to use the shared media viewer,
project-scoped editor resolution, and download fallback. The request includes `chatId`, `projectId`, `cwd`,
and an absolute `/workspace/...` path, plus optional `line` and `column`.
It rejects paths outside `/workspace` and explicit traversal segments. Media
opens in the shared viewer; source/text files use a matching project opener;
archives, unsupported media, and files with no matching opener download.
The destination HTTP route still enforces filesystem and membership access.

An editor URL is first offered to Remote's page as a click on a link to it, so
an editor that runs inside the page and intercepts its links, such as Scratch
Tab, opens the file as it does for chat links. If nothing claims the click,
Remote opens the URL in a new tab, as for Code Server.

Browsers only let a page open a new tab while it is handling the user's click.
A surface that forwards a click asynchronously can reach `open` after that moment. `open` then returns `"blocked"`, and
the surface can show `remote.files.editorUrl(request)` as a link for the user to
click. `editorUrl` returns the URL `open` would use, or `null` when the file
would be viewed or downloaded instead.

Markdown and attachment links continue to resolve registered openers without
requiring File Manager. Markdown observes opener and active-project changes.

Core does not provide an editor URL builder or sanitize the returned URL.
An extension is trusted browser code; return only URLs appropriate to its
application and validate access at the destination. See
[Workspace file openers](23-application-file-openers.md)
for the path conversion and call sites.

`remote.application.web` exposes the current manifest web port and optional
subdomain label. Both this metadata and backend installation IDs refresh when
the extension host reconciles applications. Read them when building a URL.
