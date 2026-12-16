# The Remote web app

The workspace UI uses Preact and TypeScript. Go serves the app and its HTTP API, and WebSockets carry live updates.

Read [Frontend guardrails](../../.development/guardrails/frontend/README.md) before changing frontend code. It covers the entry flow, file placement, layer dependencies, and the required architecture check.

## Run locally

Start the [Go backend](../../.development/setup/README.md#backend) on port 7682. From the repository root, run:

```sh
cd frontend
npm ci
npm run dev
```

Open the URL Vite prints. It defaults to port 5174 and proxies `/api` and `/ws` to Go. Run `npm test` for the frontend tests or `npm run build` to type-check and build the assets for `backend/public`.

## Where to look

- [Workspace](modules/workspace/README.md) for the sidebar, search, and navigation.
- [Chat](modules/chat/README.md) for the composer, transcript, and drawers.
- [Frontend state guide](../../docs/03-platform/07-data-and-frontend-state.md#frontend-state-ownership) for how data loads and what survives a reload.
- [Applications](modules/applications/README.md) for installations and how applications contribute workspace UI.

## Route screens

Route entries are grouped by feature under `src/screens/<feature>/`, with
`ui/mobile/`, `ui/web/`, and `ui/desktop/` subdirectories for each platform.
Reusable feature components live with their modules.

Every other layer is split the same way: platform files live in its `web/`,
`mobile/` or `desktop/` folder and keep the matching suffix, and shared files sit
beside those folders. In `state/`, the kind comes first, then the platform, as in
`state/memory/web/`. The [frontend guardrails](../../.development/guardrails/frontend/README.md)
describe the import rules.

## Shared theme

PostCSS and Expo use the same [theme tokens](styles/tokens.json).
Platform views own their layout and interaction styles.

## Run and build

From `frontend/`, run `npm ci` once for both targets.

| Target | Development          | Build                  |
| ------ | -------------------- | ---------------------- |
| Web    | `npm run dev:web`    | `npm run build:web`    |
| Expo   | `npm run dev:mobile` | `npm run build:mobile` |

Expo starts at `src/App.mobile.tsx` and registers one app for iOS and Android.
The Android and iOS exports go to `config/mobile/dist/`. To use a local native
toolchain, run `npx expo run:android` or `npx expo run:ios` from `config/mobile/`.
Run `npm run typecheck:web` and `npm run typecheck:mobile` for platform checks.

For the Expo browser preview, run from `frontend/`.

```sh
export EXPO_PUBLIC_REMOTE_URL=https://remote.example.com
npm run build:mobile -- --platform web
npm run preview --workspace @remote.futrx/mobile
```
