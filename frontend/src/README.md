# The Remote web app

This is the code for the workspace you see after signing in to Remote. The
screens are written in Preact and TypeScript. Go serves the app and answers
its HTTP requests. WebSockets carry updates as projects change and agents reply.

## Run it locally

Start the [Go backend](../../CONTRIBUTING.md#backend) on port 7682. In another
terminal, run these commands from the repository root.

```bash
cd frontend
npm ci
npm run dev
```

Open the address Vite prints. It defaults to port 5174 and forwards
`/api` and `/ws` requests to Go. Run `npm test` for the Vitest suite or
`npm run build` to type-check the app and build the assets that Go embeds from
`backend/public`.

## Where to start reading

The source has three top-level folders:

- [`core/`](core/) starts the app ([`App.tsx`](core/App.tsx)), handles sign-in
  ([`AuthGate.tsx`](core/AuthGate.tsx)), and declares routes
  ([`router.tsx`](core/router.tsx)). App-wide providers live in
  [`core/providers/`](core/providers/) and shared page layouts live in
  [`core/layouts/`](core/layouts/). Core also holds code used by multiple
  modules.
- [`pages/`](pages/) holds route screens in folders that follow their URLs.
  Each settings layout keeps its tab labels, icons, and order in a `tabs.ts`
  file.
- [`modules/`](modules/) is what the product does, one folder per feature.

For the sidebar and search, start in [`modules/workspace/`](modules/workspace/).
Chat features, including the composer, transcript, and drawers, live in
[`modules/chat/`](modules/chat/). Project container controls are in `projects`.
Provider sign-in and model discovery are in `harnesses`. Application install
and management screens are in `applications`, and extension buttons and
panels are in `extensions`. Permission checks live in `rbac`; the screens for
managing roles and grants are in `permissions`.

## Inside a module

Every module has the same layers, even when a layer is empty (it then holds a
`.gitkeep`). Create a module with `npm run new-module -- <name>`.

| Folder              | Holds                                                                 |
| ------------------- | --------------------------------------------------------------------- |
| `ui/`               | `.tsx` markup and the component's own lifecycle effects               |
| `hooks/`            | `use*` hooks that glue state and services together for `ui/`          |
| `services/`         | pure business logic, with no state of its own                         |
| `state/memory/`     | in-memory state owned by this module: contexts, stores, and providers |
| `state/persistent/` | browser storage: `localStorage`, `sessionStorage`, IndexedDB          |
| `transport/`        | how services reach the backend: `http/` and `socket/`                 |
| `models/`           | types and interfaces used only by this module                         |
| `constants/`        | every constant this module uses                                       |
| `utils/`            | stateless helpers and presentation formatting                         |
| `tests/`            | all of the module's tests, mirroring the folders above                |
| `README.md`         | what the module is responsible for                                    |

The usual flow is `ui → hooks → services / state → transport`. A component
can keep its own state and effects. Put them in a hook when other components
need them too.

ESLint checks layer imports with
[`eslint-plugin-boundaries`](../eslint.config.js). A forbidden import appears
as an editor error and fails `npm run lint`:

- UI, pages, layouts, and app entry points reach services, state, and transport
  through hooks.
- Hooks reach transport through services.
- Services do not import state, UI, or hooks.
- Modules do not import another module's state. Put state shared across
  modules in `core/state/`.
- Shared core layers do not import feature modules. App entry points, layouts,
  and providers compose those modules.

The UI and hook restrictions apply to type imports as well. Architecture tests
check rules ESLint cannot express. They verify that every module has its
required folders, `ui/` contains only `.tsx` files, hooks use the `use*` name,
services keep no state and do not import Preact or Zustand, browser storage is
used only in `state/persistent/`, and contexts are created only in `state/`.

Existing violations are recorded in
[`eslint-suppressions.json`](../eslint-suppressions.json) and
[`architecture-baseline.json`](../tests/architecture/architecture-baseline.json).
Checks fail for new violations or when an existing violation is fixed but its
record remains. The lists can only shrink. Run `npm run check:architecture`
to review them, `--all` to list every violation, `--module <name>` to filter
the results, or `--prune` to remove fixed entries.

## Shared code

[`core/`](core/) holds code used by multiple modules. It follows the same
layers: shared controls in `core/ui/`, hooks in `core/hooks/`, business logic
in `core/services/`, state in `core/state/`, backend clients in
`core/transport/`, constants in `core/constants/`, and helpers in
`core/utils/`. Keep code in its feature module until another module or the app
shell needs it.

Imports starting with `@/` resolve from this directory. Checks on the code's
structure live outside it, in [`tests/architecture/`](../tests/architecture/).

## Where state lives

The URL identifies the current chat or settings page. The workspace WebSocket
feeds project and chat summaries into a shared Zustand store. The active chat
loads its transcript over HTTP and follows live events over its own WebSocket.
Contexts provide shared values such as authentication and user settings.
The composer also uses a store so you can switch chats and come back to what
you were writing. Drafts and queued prompts are saved per chat in the current
tab. The
[data and frontend state guide](../../docs/03-platform/07-data-and-frontend-state.md#frontend-state-ownership)
covers what survives a reload. For application contributions, see
[UI extension slots](../../docs/dev/installable-applications/05-slots.md).
