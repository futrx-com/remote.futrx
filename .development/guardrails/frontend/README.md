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

Use `.web`, `.mobile` or `.desktop` before the extension of platform-only source files.
This includes hooks, services, state, transport, UI, and assets. Shared source
files have no platform suffix. Keep fixed tool entry points and public URLs
under their required names.

In a module, only `ui/` has platform folders; every other layer is flat. Its files sit directly in `constants/`, `hooks/`, `models/`, `services/`, `state/`, `transport/` or `tests/`, told apart by suffix: `hooks/useThreadScroll.web.ts`, `state/appearanceThemeState.mobile.ts` and the shared `hooks/useChat.ts`.

In `core/`, every other layer keeps platform files in its `web/`, `mobile/` and `desktop/` folders, and shared files beside those folders. `state/` is split by kind first, then by platform, as in `state/memory/web/`.

A shared file imports a module that each platform implements without the suffix, as in `@/modules/settings/state/appearanceThemeState`. In `core/`, where the platform is also a folder, list each such path under `paths` in both `config/web/tsconfig.json` and `config/mobile/tsconfig.json`; Vite and Vitest read the web list.

Hooks and services are shared by default. When one needs something only a platform can do (HTTP, sockets, storage, app focus, keyboard shortcuts), put that one thing behind a module each platform implements and keep the rest shared.

Web, mobile and desktop code each import their own and shared files, and shared code imports shared files only. Such a shared import is allowed when both a web and a mobile file exist. The check reads the platform from the file suffix (or the `ui/web/`, `ui/mobile/` or `ui/desktop/` folder) of both the importer and the file the import resolves to.

The entry flow is `main.web.tsx → App.web.tsx → router.web.tsx → screens/<feature>/ui/web/`. These entry files live directly under `src/`. `App.web.tsx` composes app providers and mounts the router behind `AuthGate`, which belongs to `modules/auth/ui/web/`.

```mermaid
flowchart TB
  main["main.web.tsx"] --> app["App.web.tsx<br/>app providers"]
  app --> gate["AuthGate<br/>modules/auth/ui"]
  gate --> router["router.web.tsx<br/>routes, lazy imports"]
  router --> pages["src/screens/<feature>/ui/web/"]
  pages --> moduleUi["Module UI"]
  pages --> moduleHooks["Module hooks<br/>read state, run operations"]
```

- Give every top-level page area a folder under `src/screens/`, with a subdirectory under `ui/` for each supported platform. Use `.web.tsx` for web screens and `.mobile.tsx` for mobile screens. Name parent screens `screen` with the platform suffix, as in `screens/chat/ui/web/screen.web.tsx`. Group settings routes under `screens/settings/ui/<platform>/`.
- Keep pages focused on route parameters, layout, and choosing which module UI to render. Use module hooks to read state and invoke feature operations.
- Add or update the route and its lazy import in `src/router.web.tsx` when you add or move a page. Keep feature UI and business logic in the owning module.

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
| `ui/web/`               | Reusable React components and effects tied to their rendering or lifecycle. Use `.tsx` files.                                        |
| `ui/mobile/`            | Reusable React Native components rendered by routes in `src/screens/<feature>/ui/mobile/`.                                           |
| `ui/desktop/`           | Reusable desktop-specific components.                                                                                                |
| `hooks/`                | `use*` interfaces that expose services and state to pages and components.                                                            |
| `services/`             | Stateless business rules, formatting, and transformations. Group related operations under the service that owns that responsibility. |
| `state/`                | Stores, contexts, providers, stateful commands, and browser persistence.                                                             |
| `transport/`            | HTTP and WebSocket clients that handle the backend contract.                                                                         |
| `models/`, `constants/` | Feature types, interfaces, and constants.                                                                                            |
| `tests/`                | Tests organized by the layer they cover.                                                                                             |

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

`core/` never imports a module, and one module reaches another through its hooks, never its `state/`.

See the [frontend source guide](../../../frontend/src/README.md) for local setup and links to feature documentation.
