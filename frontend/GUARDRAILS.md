# Frontend guardrails

## Run the architecture check

1. Before editing frontend code, identify which route or feature owns the change and read the relevant module README.
2. After editing, run the architecture checker from `frontend/`.

   ```sh
   npm run check:architecture
   ```

3. Fix any new violations before handing off. Report whether the check passed. Use `npm run check:architecture -- --all` for details and `--prune` to remove baseline entries for violations you fixed. Fix the dependency or file placement when the checker reports a new violation.

The UI and hook import rules apply to type imports as well.

The [checker](scripts/check-architecture.ts) combines [ESLint import rules](eslint.config.js) with [architecture guardrails](guardrails/architecture/) for module layout, state placement, store structure, and case-insensitive file names.

CI runs the same check on every pull request and comments on the line of each problem: what is wrong, why, how to fix it, and the guideline on this page that it breaks. The bot resolves its own comments once their problem is gone, and reopens any it finds resolved while the problem is still there. Problems on lines the pull request does not change are listed in one comment instead, which goes away once none are left. The quoted guidelines live in [explain.ts](guardrails/architecture/explain.ts); the check fails if a quoted sentence here changes, so update the quote with it. While problems remain, the pull request carries the `architecture violation` label, and `rejected` while any CI check fails. Both come off once the checks pass, and the pull request gets `ready to merge` instead. That label comes off whenever a new push starts CI, and returns only if the new commit passes too. It reflects CI only, not reviews or merge conflicts.

## Entry points and pages

The entry flow is `main.tsx → App.tsx → router.tsx → pages/`. These entry files live directly under `src/`. `App.tsx` composes app providers and mounts the router behind `AuthGate`, which belongs to `modules/auth/ui/`.

- Give every top-level page area a folder under `src/pages/`. Use `page.tsx` for a parent screen, as in `pages/chat/page.tsx`. Group related route screens under their area, as in `pages/settings/`.
- Keep pages focused on route parameters, layout, and choosing which module UI to render. Use module hooks to read state and invoke feature operations.
- Add or update the route and its lazy import in `src/router.tsx` when you add or move a page. Keep feature UI and business logic in the owning module.

## Modules

`src/modules/<feature>/` owns the feature's UI, logic, and state. The usual flow is `UI → hooks → services or state`. Services and state can use transport, and hooks reach transport through a service.

| Layer                   | What belongs there                                                                                                                    |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `ui/`                   | Preact markup and effects tied to a component's own rendering or lifecycle. Use `.tsx` files.                                         |
| `hooks/`                | `use*` interfaces that expose services and state to pages and components.                                                             |
| `services/`             | Stateless business rules, formatting, and transformations. Group related operations under the service that owns that responsibility.  |
| `state/`                | Stores, contexts, providers, stateful commands, and browser persistence. Use folders such as `memory/` or `persistent/` when helpful. |
| `transport/`            | HTTP and WebSocket clients that handle the backend contract.                                                                          |
| `models/`, `constants/` | Feature types, interfaces, and constants.                                                                                             |
| `tests/`                | Tests organized by the layer they cover.                                                                                              |

- Access services, state, and transport from UI through hooks. For example, `useTextFormat()` exposes operations grouped in `textFormatService`. Use a service for stateless helpers and keep the module layers free of `utils/`.
- Keep services free of mutable state, Preact, and Zustand. Place HTTP calls in transport and call the transport client from the service. Put browser storage access and context creation in `state/`.
- Keep module state private to its owner. Expose a hook for consumers that need to read or act on it. Put a store in `core/state/` when multiple modules share ownership.
- Scaffold new modules with `npm run new-module -- <name>`. Keep the module README current with state ownership, persistence, the interfaces it exposes, and links to user documentation under `docs/`.

## Core

`src/core/` contains shared UI, logic, and infrastructure. Keep code with its feature owner when it serves one module. Put stateless operations in `core/services/` when multiple modules use them or have a clear need to share them.

- Shared core layers depend on other core layers. Modules can depend on core. Entry points, app-wide providers, and shared layouts can compose feature modules.
- Apply the same layer rules to core. For example, shared UI reads state and calls services through hooks. Reserve `core/providers/` for app-wide composition and `core/layouts/` for layouts shared across features.

See the [frontend source guide](src/README.md) for local setup and links to feature documentation.
