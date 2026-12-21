# UI extensions

This page covers the browser part of an app: the entry module, the `remote` object, slots, popups, drawers, backend calls, file openers, styling and icons.

## The entry module

For each app with a running installed copy, Remote loads every `ui/style/*.css`, imports `ui/scripts/main.js` once and calls its default export with the `remote` object:

```js
export default function activate(remote) {
  remote.ui.addButton(remote.slots.applicationCardActions, {
    label: "Open",
    when: (context) => context.instance?.applicationId === remote.application.id,
    onClick: (context) => remote.log("open", context.instance.id),
  });
}
```

Register everything inside `activate`. If it throws, Remote drops its registrations and the rest of the page keeps working. Keep `main.js` to registration: the marketplace expects rendering in `ui/scripts/<feature>/` modules and backend calls in `api.js`, as in the [tutorial](01-tutorial.md).

## The `remote` object

- `remote.application`: `{ id, name, version, icon, web }` from the manifest.
- `remote.install`: `{ global, projectIds }`, where the app is installed.
- `remote.slots`: slot name constants.
- `remote.ui.register(slot, render, options?)`: draw into a slot. `render(host, context)` fills `host` and may return a cleanup function.
- `remote.ui.addButton(slot, button)`: a text button with `label` and `onClick`, and optional `icon`, `title` and `variant` (`ghost` or `solid`).
- `remote.ui.addIconButton(slot, button)`: an icon button with `icon`, `label` (its accessible name) and `onClick`.
- `remote.ui.openPopup(options)`: a modal. Returns `{ body, close }`.
- `remote.ui.registerDrawer(options)`: a pane beside the chat, with a toggle in the chat header.
- `remote.ui.registerSurface(options)`: the same pane, listed only in the Surfaces launcher.
- `remote.ui.refreshVisibility()`: re-run every `when` after your state changes.
- `remote.views.load(name)`: the HTML of `ui/views/<name>.html`.
- `remote.assets.url(path)`: the URL of a file in `ui/`.
- `remote.backend`: [call your backend](#calling-your-backend).
- `remote.files`: [open workspace files](#file-openers).
- `remote.events.on(name, handler)`: react to `upload.completed` or `chat.run.finished`.
- `remote.log(...args)`: `console.info` tagged with your app ID.

Slot renders, buttons and drawers accept `order` (lowest first) and `when(context)`, a synchronous check that hides them when it returns `false`. Each registration returns a function that removes it.

## Slots

| Constant | Where | Context |
|---|---|---|
| `chatHeaderActions` | Chat header, before drawer toggles | `chatId`, `projectId`, `cwd` |
| `composerActions` | Composer controls | `projectId` |
| `projectRowActions` | A project's sidebar row | `projectId`, `projectName` |
| `sidebarHeaderActions` | Sidebar header | none |
| `sidebarSearchActions` | Sidebar search field | none |
| `applicationCardActions` | Each installed app's card | `scope`, `projectId`, `instance` |
| `applicationsPanel` | Below the applications list | `scope`, `projectId` |
| `projectSettingsPanel` | Top of project settings | `scope`, `projectId` |

Use `addIconButton` in the first five. `applicationCardActions` renders on every app's card, so filter it with `when` as in the entry example.

A global copy's UI shows everywhere. A project copy's UI shows only while the user works in that project. Stopping the app removes its UI.

## Popups

```js
remote.ui.openPopup({
  title: "Connection",
  width: 460,
  mount(body) {
    body.textContent = "Connecting...";
    return () => {}; // runs when the popup closes
  },
});
```

Pass `html` instead of `mount` for static markup. Escape and a backdrop click close the popup.

## Drawers

```js
remote.ui.registerDrawer({
  id: "logs",
  title: "Logs",
  icon: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"><path d="M4 6h16M4 12h16M4 18h10"/></svg>',
  when: (target) => Boolean(target.projectId),
  mount(body, context) {
    context.setStatus({ label: "Live", active: true });
    body.textContent = `Logs for chat ${context.chatId}`;
    return () => {}; // runs when the chat changes or the drawer is removed
  },
});
```

`id` uses lowercase letters, digits and hyphens. `mount` runs the first time the drawer opens for a chat. The body stays mounted while the pane is closed. `context` also has `projectId`, `cwd`, `projectPreviewUrl(port)` and `setActions([...])` for header buttons. Optional fields: `label`, `order`, `defaultWidth`, `minWidth`.

## Calling your backend

```js
const reply = await remote.backend.call("hello", { projectId: context.projectId });
```

- `available` is `false` when none of the app's backends is running.
- `call(path, options)` resolves the JSON reply and throws the backend's error text on a non-2xx status. Options: `method` (default `GET`, or `POST` with a `body`), `body`, `query`, `headers`, `signal`.
- `fetch(path, options)` returns the raw `Response`. `url(path)` builds a URL for a link or iframe. `describe()` lists the backend's routes.
- Each installed copy runs its own backend. `{ projectId }` picks that project's copy, falling back to the global one. `{ instanceId }` picks one from `remote.backend.instances`.

## File openers

An opener turns a workspace file into an editor URL:

```js
remote.files.registerOpener(({ path, line }) => {
  if (!path.endsWith(".md")) return null;
  const url = new URL("https://notes.example.com/open");
  url.searchParams.set("file", path);
  if (line) url.searchParams.set("line", String(line));
  return url.toString();
});
```

It receives `{ projectId, cwd, path, line, column }` and returns a URL or `null` synchronously. It applies only in projects where the app is installed. Remote uses the first URL any app returns.

`remote.files.open({ chatId, projectId, cwd, path })` opens a file as Remote does: media in the viewer, other files through an opener, the rest as a download. If it returns `"blocked"`, show `remote.files.editorUrl(request)` as a link.

## Styling

Remote doesn't build your CSS, so Tailwind classes don't work here. Write plain CSS in `ui/style/` with Remote's theme tokens, which follow light and dark mode:

```css
.greeter-card {
  border: 1px solid var(--line);
  background: rgb(var(--bg-surface-rgb));
  color: rgb(var(--fg));
}
.greeter-card small { color: rgb(var(--fg-muted)); }
```

- Text: `--fg-bright`, `--fg`, `--fg-dim`, `--fg-muted`, `--fg-subtle`, `--fg-faint`.
- Surfaces: `--bg-surface-rgb`, `--bg-raised-rgb`, `--bg-inset-rgb`.
- Accents: `--accent-blue`, `--accent-green`, `--accent-red`, `--accent-yellow`, `--accent-orange`, `--accent-purple`.

These are RGB triplets: write `rgb(var(--fg))`, or `rgb(var(--accent-red) / 0.2)` for transparency. `--line` is a complete colour. Your CSS is global, so start every selector with a class named after your app ID or `remote-<id>`. Style only what you put inside popups and drawers.

## Icons

The manifest `icon` is a path in `ui/`, such as `ui/assets/logo.svg`, or a built-in key: `activity`, `archive`, `bell`, `bot`, `box`, `cache`, `clock`, `code`, `cpu`, `database`, `disk`, `folder`, `key`, `layers`, `memory`, `monitor`, `network`, `server`, `settings`, `shield`, `terminal` or `users`.

Button and drawer icons are inline SVG strings. Use `viewBox="0 0 24 24"`, `stroke="currentColor"` or `fill="currentColor"`, and no `width` or `height`. The slot sets the size, and the colour follows hover and theme.
