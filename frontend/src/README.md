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

- [`app/`](app/) is the only layer that may import every module. It mounts
  the app ([`App.tsx`](app/App.tsx)), the app-wide providers
  ([`state/`](app/state/)), the sign-in gate
  ([`AuthGate.tsx`](app/AuthGate.tsx)), and the frames shared by many
  modules' pages ([`layouts/`](app/layouts/): the workspace shell and the
  two settings screens). [`router.tsx`](app/router.tsx) mounts every
  module's routes, which [`routes.ts`](app/routes.ts) collects.
- [`modules/`](modules/) is what the product does, one folder per feature.
- [`core/`](core/) is the shared layer between modules. It never imports a
  module.

If you're changing the sidebar or search, look in [`modules/workspace/`](modules/workspace/).
For anything inside a chat, start in [`modules/chat/`](modules/chat/). That
includes the composer, transcript, and drawers. Container controls live in
`projects`, and provider sign-in and model discovery live in `harnesses`.
Look in `applications` for install and management screens, and in
`extensions` for the buttons and panels those apps add to Remote.
Permission checks (`useEffectivePermissions`) live in `rbac`, and the
screens for managing roles and grants live in `permissions`.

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
| `router.tsx`        | the pages this module mounts: workspace routes and settings tabs      |

A module's pages live in `ui/pages/`. Its `router.tsx` says where each one
mounts, and for a settings tab also its label, icon, and `order` in the tab
bar. Register a new module's router in [`app/routes.ts`](app/routes.ts).

The flow is `ui → hooks → services / state → transport`. A component may keep
its own local state and effects; once several components need the same state
or effect, it moves into a hook.

Which layer may import which is checked by ESLint with
[`eslint-plugin-boundaries`](../eslint.config.js), so a forbidden import is
underlined in the editor and fails `npm run lint` in CI:

- `ui/`, `app/layouts/`, `App.tsx`, and `AuthGate.tsx` never import `services/`, `state/`, or
  `transport/`; they go through a hook.
- `hooks/` never import `transport/`; they go through a service.
- `services/` never import `state/`, `ui/`, or `hooks/`.
- A module never imports another module's `state/`. State shared by several
  modules belongs in `core/state/`.
- `core/` never imports a module.

UI and hook import restrictions also apply to type imports. Other rules check
value imports. What an import rule cannot express is checked
by [`layerArchitecture.test.ts`](../tests/architecture/layerArchitecture.test.ts):
every module has every layer, `ui/` holds only `.tsx`, `hooks/` only `use*`
hooks, services keep no state and import no Preact or Zustand, browser storage
is only touched in `state/persistent/`, and contexts are only created in
`state/`.

Violations that existed when the rules were introduced are recorded in
[`eslint-suppressions.json`](../eslint-suppressions.json) and
[`architecture-baseline.json`](../tests/architecture/architecture-baseline.json).
Only new ones fail, and both lists fail when an entry no longer matches, so
they only shrink. `npm run check:architecture` reports both in one place
(`--all` lists every one, `--module <name>` narrows it, `--prune` drops fixed
entries from both).

## Shared code

[`core/`](core/) holds what modules share, split like a module: shared
controls in `core/ui/`, shared hooks in `core/hooks/`, business logic in
`core/services/`, state in `core/state/`, backend clients in
`core/transport/`, constants in `core/constants/`, and generic helpers in
`core/utils/`. Code goes in `core/` only when at least two modules (or a
module and `app/`) use it; until then it stays in the module that
owns it.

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
