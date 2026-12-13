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
