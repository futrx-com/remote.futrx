# Test your app

## Run the checks

Run both commands from the app repository root. You don't need a server.
Use a clean environment without secrets because the tests run your app's code.

```sh
tools/check
tools/dev check
```

- `tools/check` validates the layout and manifest, then runs tests. Each layer you ship (host, container and UI) needs 50% coverage overall and 80% on changed code.
- `tools/dev check` compiles the app and verifies that the SDK's pinned Remote can load it. A UI alone can pass the first check but fail here.

For browser tests, follow the [SDK setup](https://github.com/remote-futrx-apps/remote-app-sdk/blob/main/.development/README.md) and run `FUTRX_BROWSER_TEST=1 tools/check`.

After committing, check the whole feature branch against the latest `main`.

```sh
git fetch origin main
tools/check origin/main
```

## Write tests

Keep all tests in your app's `tests/` folder. Mirror Go packages under `tests/backend/` and UI modules under `tests/ui/scripts/` as `*.test.mjs` files.

`pkg/applicationtest` runs Remote's real loader and builders.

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

For an app ID outside the Marketplace, you can [upload a private ZIP](07-publishing.md#install-a-private-build).

For repeated previews, follow the [SDK walkthrough](https://github.com/remote-futrx-apps/remote-app-sdk/blob/main/.development/local-development.md#try-your-app-on-your-own-server)
to set up a disposable server. **`tools/dev push` replaces Remote on that server**
with the SDK's pinned version, runs migrations and restarts the service.
Use test data only. Never use a shared or production server.

1. Run `tools/dev push dev.example.com` with your test server's DNS name.
2. Install the app and try it as a user with access and one without. Check that project data stays in its project.
3. Edit the app, run the local checks and push another preview. Verify that data survives an update and a restart.
4. Uninstall every test copy. Check that commands, skills and services are gone.
5. Run `tools/dev reset dev.example.com` to remove the preview. Reset can't restore the previous Remote version or undo migrations.

## Testing Remote itself

Only platform contributors need these checks. Run them from the Remote repository root.

```sh
go -C backend test ./internal/modules/applications/... ./pkg/applications/... ./internal/core/events/...
(cd frontend && npm test && npm run build)
go test .
```

`go test -short` skips the slow tests that compile backends. To validate a folder that holds `applications/<id>/`, run `go run ./cmd/validate-catalog <dir>` from `backend/`.

## Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| `application id "x" does not match directory "y"` | `id` differs from the folder name | Make them match |
| `port and healthcheck require a container capability` | A port or healthcheck without a service, command or install script | Add one, or remove the port |
| `backend: … go.mod is not supported` | Module files in `backend/` | Delete `go.mod`, `go.sum` and `go.work`. Remote generates the module |
| `backend: … contains no package main source` | No `package main` in the `backend/` root | Put `main.go` at `backend/main.go` |
| `read futrx-app/app.json: … file does not exist` | `futrxApp` is set but the source is missing | Run `tools/dev check` to create the starter |
| `applications: the new version did not start` | The FutrX app didn't answer with the new build | Open **App log**, fix the cause and update again |
| Install fails and the row shows script output | `install.sh` exited non-zero | Fix the script and select **Retry**, which also proves it is idempotent |
| `backend x reports contract version N, this server speaks M` | Built against another SDK version | Update the pinned SDK and rebuild |
| `backend did not request application runtime events` (or `agent runtime`) | Publishers or agent turns with `rpc.Serve` | Use `rpc.ServeWithRuntime` |
| `declares subscriptions but does not implement api.EventSubscriber` | No `OnEvent` method | Implement `OnEvent` on the served backend |
| `409 … application is not running` | The copy is stopped | Start it |
| `backend call timed out` | A route ran longer than `timeoutMs` | Raise `timeoutMs` or do the work in the background |
| `Managed file conflict at <path>` | Someone edited a command or skill Remote installed | Move the file aside and retry |
| Backend lost its data | Data was kept in memory | Store it under `DataDir` |
