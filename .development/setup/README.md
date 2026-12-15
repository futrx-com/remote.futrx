# Local development

Use the commands below to build, test, and run the project locally. Before you
hand off a change, also run the architecture check of each part you changed
(see the [guardrails](../README.md)). To deploy and verify a change on a QA
server, see [QA workflows](../qa/README.md).

## Prerequisites

- Go 1.25+
- Node.js 24 (`NODE_MAJOR` in `versions.env`)
- Linux with LXD only when running the complete application; builds and most
  tests also work without LXD

## Backend

Build and test the backend:

```bash
cd backend
go build ./...
go test ./...
go run ./cmd/remote
```

The backend listens on port `7682` by default. From the repository root, also
build and test the separate application-catalog module:

```bash
go build ./...
go test ./...
```

## Frontend

Start the [Go backend](#backend) first. In a separate terminal, run these
commands from the repository root.

```bash
cd frontend
npm ci
npm test
npm run dev
```

Open [http://localhost:5174](http://localhost:5174). Vite forwards `/api` and
`/ws` requests to the Go backend on port `7682`.

Before submitting frontend changes, run `npm test` and `npm run build` from
`frontend/`. The build checks TypeScript and writes the production files to
`backend/public`.

Run `npm run format` from `frontend/` to apply Prettier. GitHub Actions runs
`npm run format:check` and fails if any frontend or `.development/` file needs
formatting.

GitHub Actions does not run the backend's `go vet`, `go test`, or `go build`,
so run them locally before pushing backend changes.

See the [frontend contributor guide](../../frontend/src/README.md) for the source layout.
