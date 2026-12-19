# Testing

This page shows how to check and test your app, try it on a test server, and fix common problems.

## Run the checks

From the root of your private app repository:

```sh
tools/check        # loader, formatting, vet, Go and UI tests, coverage
tools/dev check    # compiles the app and loads it in the pinned Remote
git diff --check
```

After you commit, compare your release branch with `main`:

```sh
git fetch origin main --tags
tools/check origin/main
```

`tools/check` loads your app with Remote's own catalog loader, so it fails on the same errors a release would. Each layer you ship (host, container, UI) needs 50% test coverage overall and 80% on changed code. For browser tests, run `FUTRX_BROWSER_TEST=1 tools/check`.

## Write tests

Keep all tests in your app's `tests/` folder. Mirror Go packages under `tests/backend/` and UI modules under `tests/ui/scripts/` as `*.test.mjs` files.

`pkg/applicationtest` runs Remote's real loader and builders:

```go
package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/pkg/applicationtest"
)

func TestCatalog(t *testing.T) {
	registry := applicationtest.Registry(t) // fails on any manifest or layout error
	script, _ := registry.Script("my-app")
	applicationtest.BuildContainer(t, script, "my-tool") // backend/container/cmd/my-tool
}

func TestBackendRoutes(t *testing.T) {
	applicationtest.BackendRoutes(t, "my-app", []string{"GET hello"})
}
```

`BackendRoutes` builds and starts your host backend and compares its routes. These checks don't run install scripts. Test those on a server.

## Try it on a test server

`tools/dev push` replaces Remote on a server with a build that includes your app. Use a disposable Linux server with test data only, the same CPU architecture as your machine, Remote at its default paths, HTTPS and root SSH.

1. On the server, as root, allow previews for your app ID once:
   `printf '%s\n' my-app > /etc/remote-app-preview`
2. From your app repository, run `tools/dev push dev.example.com`.
3. In the test project, open **Project settings → Applications → Available** and select **Install in project**.
4. After each change, run `tools/check` and push again. Each push gets a temporary `-dev.` version. Your manifest version stays the same.
5. When done, uninstall the app everywhere and run `tools/dev reset dev.example.com`.

The old `ui-playground` and `backend-playground` fixtures are gone. Remote ships an empty catalog, so use a preview of your own app.

Then check by hand:

- The feature works for a project member, and is refused for a non-member and for a user without your permission.
- Stop and start the app. Its UI goes away and comes back, its data stays, and no process runs twice.
- An update keeps existing data.
- Uninstall removes your commands, skills, service and files.
- An event from one project doesn't reach another project.

## Testing Remote itself

If you change Remote's app platform, run:

```sh
cd backend && go test ./internal/modules/applications/... ./pkg/applications/... ./internal/core/events/...
cd frontend && npm test && npm run build
go test .    # from the repository root: catalog_test.go
```

`go test -short` skips the slow tests that compile backends. To validate a folder that holds `applications/<id>/`, run `go run ./cmd/validate-catalog <dir>` from `backend/`.

## Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| `application id "x" does not match directory "y"` | `id` differs from the folder name | Make them match |
| `port and healthcheck require a container capability` | A port or healthcheck without a service, command or install script | Add one, or remove the port |
| `backend: … go.mod is not supported` | Module files in `backend/` | Delete `go.mod`, `go.sum` and `go.work`. Remote generates the module |
| `backend: … contains no package main source` | No `package main` in the `backend/` root | Put `main.go` at `backend/main.go` |
| Install fails and the row shows script output | `install.sh` exited non-zero | Fix the script and select **Retry**, which also proves it is idempotent |
| `backend x reports contract version N, this server speaks M` | Built against another SDK version | Update the pinned SDK and rebuild |
| `backend did not request application runtime events` (or `agent runtime`) | Publishers or agent turns with `rpc.Serve` | Use `rpc.ServeWithRuntime` |
| `declares subscriptions but does not implement api.EventSubscriber` | No `OnEvent` method | Implement `OnEvent` on the served backend |
| `409 … application is not running` | The copy is stopped | Start it |
| `backend call timed out` | A route ran longer than `timeoutMs` | Raise `timeoutMs` or do the work in the background |
| `Managed file conflict at <path>` | Someone edited a command or skill Remote installed | Move the file aside and retry |
| Backend lost its data | Data was kept in memory | Store it under `DataDir` |
