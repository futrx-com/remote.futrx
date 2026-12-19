# Frontend guardrails

## Run the architecture check

1. Before editing frontend code, identify which route or feature owns the change and read the relevant module README.
2. After editing, run the architecture checker from `frontend/`.

   ```sh
   npm run check:architecture
   ```

3. Fix any new violations before handing off. Report whether the check passed. Use `npm run check:architecture -- --all` for details and `--prune` to remove baseline entries for violations you fixed. Fix the dependency or file placement when the checker reports a new violation.

The UI and hook import rules apply to type imports as well.

The check covers the import rules between layers, and checks for module layout, state placement, store structure, and case-insensitive file names.

CI runs the same check on every pull request and comments on the line of each problem: what is wrong, why, how to fix it, and the guideline on this page that it breaks. The bot resolves its own comments once their problem is gone, and reopens any it finds resolved while the problem is still there. Problems on lines the pull request does not change are listed in one comment instead, which goes away once none are left. Some sentences on this page are quoted in those comments. If you reword one, the check fails and names the quote to update. While problems remain, the pull request carries the `architecture violation` label, and `rejected` while any CI check fails. Both come off once the checks pass.

CI, formal reviews and pushes to `qa` refresh three mutually exclusive labels.

- `ready for review` means the current commit passed CI and awaits review. A clean revision returns here after a change request.
- `revision requested` means a reviewer with write access requested changes. It stays during a new CI run and through a failing revision. Ordinary comments leave the decision alone.
- `ready to merge` requires passing CI, a human approval from another writer on the current commit, no outstanding change requests, any required GitHub approvals and a confirmed clean merge. A push clears positive readiness labels while CI runs. A new commit needs fresh approval.

Drafts and conflicting PRs cannot be marked ready. The QA scan marks PRs open longer than 21 days as `stale`, clears all three review labels and skips their conflict checks. Labels describe review status. GitHub branch rules control whether a merge is allowed.

For forks, the reporting workflow runs from the default branch (currently `qa`) with the repository token. Jobs that update PR labels need `pull-requests: write` even when using the issues API. Run the label tests with `node --test .github/scripts/pr-labels.test.cjs` from the repository root.

## Entry points and pages

Expo registers `src/App.mobile.tsx` from `config/mobile/index.ts`. Native
navigation starts in `src/router.mobile.tsx`. Keep Expo and Vite configuration
under `config/mobile/` and `config/web/`, respectively. Keep reusable native
views and feature logic under `src/`.

Platform folders belong directly under `ui/`. Each UI layer has `web/`,
`mobile/` and `desktop/` folders, including screens. UI filenames omit the
platform suffix. Platform-specific files in other layers use `.web`, `.mobile`
or `.desktop` before the extension. Shared files have no platform suffix. Keep
fixed tool entry points and public URLs under their required names.

Module layers other than `ui/` are flat. Reusable UI can group files by
component or responsibility within each platform folder. Core keeps folders for
state kinds and transport protocols, with variants side by side, as in
`state/persistent/storage.web.ts` and `state/persistent/storage.mobile.ts`.

Test files belong in a dedicated `tests/` directory. Put shared core tests in
`src/core/tests/`, feature and screen tests in `tests/` directly under their
owner, and app-wide tests in `src/tests/`.

A shared file imports a module that each platform implements without the suffix, as in `@/core/state/persistent/storage`. Each build resolves its own suffix.

Hooks and services are shared by default. When one needs something only a platform can do (HTTP, sockets, storage, app focus, keyboard shortcuts), put that one thing behind a module each platform implements and keep the rest shared.

Web, mobile and desktop code each import their own and shared files, and shared code imports shared files only. Such a shared import is allowed when both a web and a mobile file exist. The check reads the platform from the UI platform directory or file suffix of both the importer and its target.

The entry flow is `main.web.tsx → App.web.tsx → router.web.tsx → screens/<feature>/ui/web/`. These entry files live directly under `src/`. `App.web.tsx` composes app providers and mounts the router behind `AuthGate`, which composes the authentication and workspace views from `core/layouts/auth/`.

```mermaid
flowchart TB
  main["main.web.tsx"] --> app["App.web.tsx<br/>app providers"]
  app --> gate["AuthGate<br/>core/layouts/auth"]
  gate --> router["router.web.tsx<br/>routes, lazy imports"]
  router --> pages["src/screens/<feature>/ui/web/"]
  pages --> moduleUi["Module UI"]
  pages --> moduleHooks["Module hooks<br/>read state, run operations"]
```

- Give every top-level page area a folder under `src/screens/`, with a subdirectory under `ui/` for each supported platform. Name parent screens `screen.tsx`, as in `screens/chat/ui/web/screen.tsx`. Group settings routes under `screens/settings/ui/<platform>/`.
- Keep pages focused on route parameters, layout, and choosing which module UI to render. Use module hooks to read state and invoke feature operations.
- Add or update the route and its lazy import in `src/router.web.tsx` when you add or move a page. Keep feature UI and business logic in the owning module.
- Web route entry points are `screen.tsx` files and files that export a component whose name ends in `Page`. Register them as lazy route components in the web router.

## Modules

`src/modules/<feature>/` owns the feature's UI, logic, and state. The usual flow is `UI → hooks → services or state`. Services and state can use transport, and hooks reach transport through a service.

```mermaid
flowchart TB
  ui["ui/ and pages<br/>components"] --> hooks["hooks/<br/>use* interfaces"]
  hooks --> services["services/<br/>stateless rules"]
  hooks --> state["state/<br/>stores, contexts, storage"]
  services --> transport["transport/<br/>HTTP and WebSocket clients"]
  state --> transport
  transport --> backend[("Backend")]
  ui -.-x services
  ui -.-x state
  hooks -.-x transport
  services -.-x state
  linkStyle 6,7,8,9 stroke:#d73a4a,stroke-width:2px
```

Solid arrows are the direction imports may go. Red dashed arrows ending in ✗ are shortcuts the check rejects. `models/` and `constants/` can be imported from every layer.

| Layer                   | What belongs there                                                                                                                   |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `ui/`                   | Reusable React components and effects tied to their rendering or lifecycle. Use `.tsx` files.                                        |
| `hooks/`                | `use*` interfaces that expose services and state to pages and components.                                                            |
| `services/`             | Stateless business rules, formatting, and transformations. Group related operations under the service that owns that responsibility. |
| `state/`                | Stores, contexts, providers, stateful commands, and browser persistence.                                                             |
| `transport/`            | HTTP and WebSocket clients that handle the backend contract.                                                                         |
| `models/`, `constants/` | Feature types, interfaces, and constants.                                                                                            |
| `tests/`                | Tests for the owning feature.                                                                                                        |

- Access services, state, and transport from UI through hooks. For example, `useTextFormat()` exposes operations grouped in `textFormatService`. Use a service for stateless helpers and keep the module layers free of `utils/`.
- Keep services free of mutable state, React, and Zustand. Place HTTP calls in transport and call the transport client from the service. Put browser storage access and context creation in `state/`.
- Keep module state private to its owner. Expose a hook for consumers that need to read or act on it. Put a store in `core/state/` when multiple modules share ownership.
- Scaffold new modules with `npm run new-module -- <name>`. Keep the module README current with state ownership, persistence, the interfaces it exposes, and links to user documentation under `docs/`.

## Core

`src/core/` contains shared UI, logic, and infrastructure. Keep code with its feature owner when it serves one module. Put stateless operations in `core/services/` when multiple modules use them or have a clear need to share them.

- Shared core layers depend on other core layers. Modules can depend on core. Entry points, app-wide providers, and shared layouts can compose feature modules.
- Apply the same layer rules to core. For example, shared UI reads state and calls services through hooks. Reserve `core/providers/` for app-wide composition and `core/layouts/` for layouts shared across features.

```mermaid
flowchart TB
  entry["Entry points, app-wide providers, shared layouts"]
  subgraph modules["src/modules/"]
    chat["chat/"]
    subgraph projects["projects/"]
      projectHooks["hooks/"]
      projectState["state/"]
    end
  end
  core["src/core/<br/>shared UI, logic, infrastructure"]
  entry --> modules
  entry --> core
  modules --> core
  chat --> projectHooks
  chat -.-x projectState
  core -.-x modules
  linkStyle 4,5 stroke:#d73a4a,stroke-width:2px
```

Shared core layers never import feature modules. A module uses another module through its hooks, models, or constants.

## Component trees

Web is the reference for the component tree of every screen. Mobile and desktop must nest the same components in the same places. They may add whole screens of their own. If web's chat screen imports component X, and X imports Y, the chat screen of each other platform imports X, and X imports Y.

```sh
npm run check:ui
```

The check reads every screen under `src/screens/<feature>/ui/<platform>/` that no other screen of its platform imports. It follows each screen's imports through `.tsx` files, so hooks, services and type-only imports are not part of the tree. Components are compared by name without their platform: `modules/chat/ui/web/ChatThread.tsx` and `modules/chat/ui/mobile/ChatThread.tsx` are both `modules/chat/ui/ChatThread`.

It reports a screen web has that a platform lacks, a component web imports that the platform's version does not, and a component the platform imports that web's version does not, at every depth. It also reports an empty file: a `.tsx` component or screen that only imports or re-exports another file (`export { default } from "…"`) and renders nothing itself. Write the component out, or delete the file. The nesting must match, so a component moved up or down a level is reported. The one allowance is a whole extra screen, such as mobile's welcome screen. Mobile's HTML-shaped primitives (`core/ui/mobile/Dom.tsx` and `Ico.tsx`) have no web counterpart, so the check treats them as transparent: what they import counts as imported by the component that uses them. Only mobile is compared for now. Desktop is skipped until the desktop app starts; add `"desktop"` to `COMPARED` in `UI/compareTrees.ts` then. Existing differences are frozen in `.development/guardrails/frontend/UI/ui-baseline.json`. A new one fails, and so does an entry that no longer happens, so the list only shrinks. Fix a difference by changing the platform to match web, then run `npm run check:ui -- --prune`. `--all` lists the known differences, and `--tree [screen] [--platform web|mobile|desktop]` prints the trees. Run the check beside `npm run check:architecture` after editing any screen or UI component.

See the [frontend source guide](../../../frontend/src/README.md) for local setup and links to feature documentation.
