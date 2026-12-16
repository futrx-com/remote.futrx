# Testing

Start with the marketplace check for your app. Then install it in a
test project and try the same action as an authorized teammate and as a
person outside that project. Verify that stopping or removing the app
withdraws its controls. If you also changed Remote itself, run the
relevant backend or frontend tests below.

## Validate an application with the marketplace check

From your [private app repository](27-publishing.md), run `tools/check`
to include local edits. After committing, compare your release against main.

```bash
git fetch origin main --tags
tools/check origin/main
```

The helper downloads pinned validation tools and Remote into a temporary
directory. Follow [the review steps](27-publishing.md#submit-for-review)
to submit the checked commit.

The check uses Remote’s own catalog loader. It catches invalid IDs,
missing fields, unsupported scopes, broken UI paths, invalid service
commands, ports declared without infrastructure, and host backends with
a missing executable or conflicting Go module files.

It then copies the application into the temporary catalog at `applications/<id>/` and runs
`go vet` and `go test` for it in Remote's catalog module. There `backend/` is
the executable package and child host directories such as `backend/api/` and
`backend/lifecycle/` are normal importable packages, so a backend or one of its
imported host siblings that does not compile fails there, not on someone's
server. The runtime build reproduces that layout in a generated module,
compiles `.`, and omits `backend/container/` entirely. Finally the check runs
any `*.test.mjs` files with `node --test`.

The application's own Go checks belong in its `tests/` package and use
[`backend/pkg/applicationtest`](../../../backend/pkg/applicationtest/catalog.go):
`Registry` for the loaded entry and its install script, `BackendRoutes` to
build and start the host backend and compare its advertised routes, and
`BuildContainer` for each `backend/container/` command. See
[the catalog checks](../../../applications/README.md#catalog-checks).

The marketplace runs the same check on every pull request and before every
release, so a malformed application never reaches a browser as a 404. The
loader itself is tested in Remote:

```bash
cd backend && go test ./internal/modules/applications/...
```

## Backend tests

```bash
cd backend
go test ./internal/modules/applications/tests/ -run 'Registry|Catalog|LoadApplication|Validate|Package|Install|Uninstall|Ensure' # catalog + installer
go test ./internal/modules/applications/tests/ -run 'Install|Scope|Upgrade|Package' # scoping + policy
go test ./internal/modules/applications/tests/ -run 'Host|Builder|Backend' # compiling and running backends
go test -race ./internal/core/events/                         # typed publishers + dynamic event bus/bridge
go test ./pkg/applications/...                               # the backend SDK
go test -race ./internal/modules/applications/tests ./pkg/applications/rpc # agent/runtime concurrency
go test ./internal/modules/applications/tests/ -run TestAgentApplications # agent tool transport
go build ./... && go vet ./...
```

| File | Covers |
|---|---|
| `registry_test.go` | catalog loading, capability inference, `ui/` discovery, the declared `ui` manifest, asset path traversal, reserved directories |
| `registry_backend_test.go` | `backend/` discovery, module-control-file rejection, host sibling inclusion, container-source exclusion, and every layout the registry refuses |
| `registry_events_test.go` | publisher/subscription names, versions, canonical namespaces, and backend requirements |
| `installer_test.go` | which `lxc` commands each scope issues — and, crucially, which it must **not** |
| `internal/modules/applications/tests/ui_extensions_test.go` | which extensions a caller may load, and their install scope |
| `internal/modules/applications/tests/backend_service_test.go` | who may call a backend, when, and what lifecycle does to its process |
| `internal/modules/applications/tests/agent_runtime_test.go` | owner/project authority, idempotent requests, durable results, transcript pagination, scoped grants, trusted context, and background recovery |
| `internal/modules/applications/tests/agent_tools_test.go` | expired grant removal before dispatch |
| `internal/modules/applications/tests/agent_runtime_process_test.go` | an independent app and a background reminder fixture exercising the shared runtime through generated child processes and child-restart recovery |
| `internal/modules/applications/tests/instance_locks_test.go` | nonblocking callback admission during lifecycle transitions |
| `internal/modules/applications/tests/backendhost_host_test.go` | compiling, launching, one process per instance, restart, timeout, panic isolation, data retention |
| `internal/modules/applications/tests/backendhost_events_test.go` | publication authorization, host-stamped identity, payload limits, runtime binding, and delivery |
| `internal/modules/applications/tests/backendhost_builder_test.go` | fingerprinting and the generated module files |
| `internal/modules/applications/tests/catalog_build_test.go` | an API importing a sibling lifecycle package, with container source excluded, compiled and called end to end |
| `pkg/applications/mux_test.go` | route matching, method fallbacks, request helpers |
| `pkg/applications/rpc/events_test.go` | core-owned emitter binding and subscriber delivery across the backend RPC boundary |
| `pkg/applications/rpc/agent_turns_test.go` | start/read/forget calls, typed error identity, and panic recovery across RPC |
| `core/events/application_bus_test.go`, `application_bridge_test.go` | defensive payload copies and canonical version-1 core event envelopes |
| `internal/modules/applications/tests/transport_backend_test.go` | which headers cross the boundary in each direction |
| `internal/modules/applications/tests/transport_agent_test.go` | bearer-only access, forwarded method/path/query/body, and transport error status |

The `backendhost_*` tests in `internal/modules/applications/tests` compile real backends with the Go toolchain, so they take
tens of seconds on a cold cache. `-short` skips exactly those:

```bash
go test -short ./internal/modules/applications/tests/
```

They also skip themselves on a host with no Go toolchain rather than failing.

### Agent capability checks

For an agent-enabled application, verify its own workflow as well as the shared
contract: identical request retries reconnect to accepted work; changed input
with the same ID fails; reads return only the installation's accepted turn;
and results are saved before forgetting a receipt. Exercise loss of owner
access, a stopped installation, a busy chat, and a backend restart.

For tools, check interactive versus background context and the application's
route permissions. Background grants must reach only their own installation;
browser calls must have no agent context. For recovery, test `background`
independently of `agentTurns` and `agentTools`, including a stopped copy that
must stay stopped. See [25 — Application agent runtime](25-application-agent-runtime.md).

`installer_test.go` runs against a fake `command.Runner` that records every
invocation, so it asserts on absence as well as presence: a project-scope
install must issue no `launch`, `init`, `copy`, or `create`, and a project
uninstall must issue no `delete`. Those are easy to break in a refactor and
invisible in a diff.

## Frontend tests

Run the full Vitest suite and check the production build from the repository root.

```bash
cd frontend
npm test
npm run build
```

The build runs `tsc -b` before Vite, so type errors fail the build. Vitest uses
[`frontend/vitest.config.ts`](../../../frontend/vitest.config.ts).

| Test file | What it checks |
| --- | --- |
| [Extension store](../../../frontend/src/modules/applications/tests/state/memory/extensionStore.test.ts) | Contribution order, unknown slots, `when` callbacks, global and project visibility, drawer registration, and cleanup when a contribution or application is removed. |
| [Drawer state](../../../frontend/src/modules/chat/tests/services/extensionDrawerState.test.ts) | Saved widths, defaults for missing or invalid values, resize limits, and unique pane names, element IDs, and storage keys. |
| [Slot configuration](../../../frontend/src/modules/applications/tests/constants/extensions.test.ts) | Slot names are unique, and every slot declares how its icons appear. |
| [Backend routing](../../../frontend/src/modules/applications/tests/transport/http/extensionBackend.test.ts) | Selecting a project or global installation, handling explicit instance IDs and unavailable backends, and escaping path segments in the request URL. |
| [Extension host](../../../frontend/src/modules/applications/tests/state/memory/extensionHost.test.ts) | Loading installed extensions, checking for changes when a tab regains focus, and reusing loaded extensions without registering them again. |
| [Extension events](../../../frontend/src/core/state/memory/tests/extensionEvents.test.ts) | Delivery to subscribers, unsubscribe and application cleanup, and continued delivery when a handler throws. |

To run a single file once, run this from `frontend/`.

```bash
npm test -- src/modules/applications/tests/state/memory/extensionStore.test.ts
```

Use `npm run test:watch` to rerun tests as you edit or `npm run test:coverage`
to generate `coverage/lcov.info`. For checks in a running app, see [manual verification](#manual-verification).

## Manual verification

Use [Hello Remote](https://github.com/futrx-com/remote-applications/blob/main/applications/h/hello-remote/README.md), the reference
application published in the marketplace. It needs a working LXD host and a Go
toolchain on the server.

To test local frontend or backend changes in a browser on the QA server,
copy [`.qa.env.example`](../../../.qa.env.example) to `.qa.env` in the
repository root and fill in the QA connection settings. Then run this from
the repository root.

```bash
npm run qa:deploy-local
```

The command deploys your working tree to an existing QA installation. You
can run it before committing or pushing. Open the QA URL after it finishes
and follow the steps below.

1. If Hello Remote is not in the catalog yet, add it from **Settings →
   Applications → Marketplace**. Then install it from **Settings →
   Applications** for a global check or **Project → Applications** for a
   project-scoped check.
2. Click a Hello Remote icon in the sidebar or chat to open the capability
   explorer. Check the slot context and installation visibility. Use the
   explorer controls to load a view, resolve an asset URL, and call the host
   backend.
3. In the Applications panel, refresh the service and container sections.
   Check the greeting, port mapping, and container name against the
   installation you selected. This exercises the path from the browser
   through the host backend to the container.

Remember: **an application's `ui/` and `backend/` come from its package, not
from the Remote build.** To test an edited or unreleased application, copy its
directory to `applications/<id>/` of your Remote checkout and bump its
`version`, then deploy with `npm run qa:deploy-local` (it ships untracked
files). That build compiles it in, and it shadows a stored release of the same
id unless that release lists your version as one it replaces. Restart or
redeploy after each edit: compiled-in assets are embedded in the binary, so
`npm run dev` will not pick them up. Do not commit the directory. See
[16 — Application packages](16-uploaded-packages.md#when-a-stored-package-no-longer-loads).

### What is worth checking by hand

| Behaviour | How |
|---|---|
| A contribution renders in the right place | Check the Hello Remote icons and panels in the sidebar, chat, and settings |
| Icons match their neighbours | Compare against the app's own icons in the same row |
| Install gating | Confirm nothing appears before install |
| Scope gating | Two projects, one project-scoped install; switch chats |
| Lifecycle | Stop / start / uninstall, without reloading |
| Failure isolation | Make an extension throw; confirm the surface still renders |
| Theming | Toggle light/dark; confirm your CSS follows |
| Backend state survives a restart | Increment the Hello Remote counter, restart the server, and check that the panel still shows the count |

Use an application with event subscriptions for these checks. Hello Remote
publishes events, and subscription behavior needs a separate subscriber.

| Behaviour | How |
|---|---|
| Project event isolation | Publish from a project instance; verify only matching subscriber instances in that same project receive it, never a global instance |
| Global/catalog event reach | Publish globally or add, update, or remove a marketplace release; verify every matching running subscriber scope is eligible |
| Subscription lifecycle | Stop a subscriber, publish, start it, and confirm there is no replay of the missed event |
| Subscriber failure isolation | Make one `OnEvent` fail or time out; verify publication succeeds and later recipients are still attempted |

For a manifest event change, also test a publication with the wrong publisher,
event, and version; primitive, `null`, malformed, and over-64-KiB payloads; and
an empty payload normalized to `{}`. An application subscription selects an
event name, so exercise both the version the handler understands and one it
must ignore safely. See
[18 — Backend event lifecycle](18-application-events.md).

## Testing an install script

Install scripts only run against a real container, so they need a host with
working LXD. Nothing in CI executes them.

The loop: install at project scope → read the error and script output on the
installed row if it fails → fix → hit **Retry**, which installs again and
therefore also proves idempotency. (Start reinstalls if the declared service unit is missing.) See
[04 — Install scripts](04-install-scripts.md).

## What is not covered by tests

Be aware of the gaps rather than assuming coverage:

- **Install scripts are never executed** by any test.
- **A backend's own behaviour is only as tested as the backend.** The platform
  tests the contract and the host; what an application's `backend/` actually does is
  covered by whatever tests that application ships.
- **Web gateway tests use fixture services.** Go tests cover access policy,
  host dispatch, TLS admission, proxying and WebSockets. The opt-in Chromium
  check exercises real browser cookies and cross-origin requests; application
  installation and LXD routing still need an integration environment.
- **Rendering is not unit-tested.** `ExtensionSlot.tsx` has no test; the
  registry it reads from does. Rendering is verified in a browser.
- **Run `go test` locally before pushing.** CI does not run `go vet`,
  `go test` or `go build` for the backend, so a local run is the only check
  before review — see [local development](../../../.development/setup/README.md).

## Before opening a pull request

```bash
cd backend  && gofmt -l ./internal ./cmd && go vet ./... && go test ./...
cd frontend && npm run build && npm test
```

Then, if you touched the extension surface or the backend contract, install
[`hello-remote`](https://github.com/futrx-com/remote-applications/blob/main/applications/h/hello-remote/README.md) at both scopes and confirm its
panel still greets you, reaches the supervised service, inspects the container,
and keeps its counter across a server restart. In a project install, also
confirm that the `hello-remote-inspector` skill is present.

## Web capability checks

See [the focused guide](19-project-application-web-routes.md) for source/test ownership and
verification limits. Run applicable Go tests and frontend tests/builds;
unit command assertions do not replace a live container or browser check.

The browser check needs Playwright and its Chromium binary available to Node.
From a checkout with those installed, run:

```bash
cd backend
FUTRX_BROWSER_TEST=1 go test ./cmd/remote -run TestApplicationWebBrowserIsolation -count=1 -v
```

Set `PLAYWRIGHT_BROWSERS_PATH` if Chromium is installed outside Playwright's
default cache. The test creates a local TLS gateway, fixture session and HTTP
upstream; it does not use a real account or external service.

## Uninstall capability checks

See [the focused guide](21-application-uninstall-scripts.md) for source/test ownership and
verification limits. Run applicable Go tests and frontend tests/builds;
unit command assertions do not replace a live container or browser check.

## JSON capability checks

See [the focused guide](22-application-json-settings.md) for source/test ownership and
verification limits. Run applicable Go tests and frontend tests/builds;
unit command assertions do not replace a live container or browser check.

## Files capability checks

See [the focused guide](23-application-file-openers.md) for source/test ownership and
verification limits. Run applicable Go tests and frontend tests/builds;
unit command assertions do not replace a live container or browser check.

## Recovery capability checks

See [the focused guide](24-application-container-recovery.md) for source/test ownership and
verification limits. Run applicable Go tests and frontend tests/builds;
unit command assertions do not replace a live container or browser check.
