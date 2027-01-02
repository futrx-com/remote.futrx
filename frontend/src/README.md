# The Remote web app

The workspace UI uses React and TypeScript. Go serves the app and its HTTP API, and WebSockets carry live updates.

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
- [Frontend state guide](../../docs/dev/01-architecture.md#frontend) for how data loads and what survives a reload.
- [Applications](modules/applications/README.md) for installations and how applications contribute workspace UI.

## Route screens

Route entries are grouped by feature under `src/screens/<feature>/`, with
`ui/mobile/`, `ui/web/`, and `ui/desktop/` subdirectories for each platform.
UI filenames omit the platform suffix, for example `ui/web/screen.tsx`.
Reusable UI also uses these platform folders. In non-UI layers, platform
variants sit side by side with `.web`, `.mobile` or `.desktop` suffixes.
See the [frontend guardrails](../../.development/guardrails/frontend/README.md)
for import rules.

## Shared theme

PostCSS and Expo use the same [theme tokens](styles/tokens.json).
Platform views own their layout and interaction styles.

## Run and build

From `frontend/`, run `npm ci` once for both targets.

| Target | Development           | Build                   |
| ------ | --------------------- | ----------------------- |
| Web    | `npm run dev:web`     | `npm run build:web`     |
| Expo   | `npm run dev:mobile`  | `npm run build:mobile`  |
| Tauri  | `npm run dev:desktop` | `npm run build:desktop` |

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

The desktop app has its own [guide](../../docs/dev/03-desktop-app.md). Building
it needs Rust and Tauri's system packages.
