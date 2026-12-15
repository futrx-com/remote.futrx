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

Route entries live in `src/screens/web/`, `src/screens/mobile/`, and
`src/screens/desktop/`. Feature components live with their modules.

## Shared theme

[Theme tokens](core/constants/themeTokens.json) define the colors and composer
shadow shared by web and Expo. PostCSS expands them into the web theme's CSS
variables. Expo reads the same tokens through `frontend/mobile/theme.ts`.
Layout and interaction styles live with their platform components.

## Build a mobile module

Expo loads the selected route from `src/screens/mobile/<module-id>.tsx`.
Reusable feature components belong under `modules/<module-id>/ui/`, with
platform-specific components in `web/`, `mobile/`, or `desktop/`. New modules
get a mobile route from `npm run new-module`.

From `frontend/`, run:

```sh
npm ci --prefix mobile
npm run dev:mobile -- chat
npm run dev:mobile -- chat --web
npm run build:mobile -- chat
npm run build:mobile -- projects --platform android
npm run typecheck --prefix mobile
```

The build exports iOS and Android bundles and assets to
`mobile/dist/<module-id>/`. Pass `--platform` to export for one platform.

To compile an installable app with a local native toolchain, run these from
`frontend/mobile/`. The clean prebuild regenerates the native projects for the
selected module, including its application identifiers.

```sh
export REMOTE_MOBILE_MODULE=chat
npx expo prebuild --clean --platform android
npx expo run:android --variant release
```

For iOS, use `--platform ios` and `npx expo run:ios --configuration Release`
on macOS with Xcode.
