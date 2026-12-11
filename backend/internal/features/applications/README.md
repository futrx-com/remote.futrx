# Applications

## Owns

Installable applications: databases, services, browser extensions, Go
backends, and agent tools that a user installs with one click, either
globally (a dedicated container shared by the whole server) or in one
project's container. Its frontend pair is `frontend/src/modules/applications`;
the end-to-end design is in the
[installable applications developer guide](../../../../docs/dev/installable-applications/README.md).

- The catalog: every application compiled into the binary or added from the
  marketplace, read through the `Registry`. An application declares its
  scopes, port, inputs, service, web origin, socket, UI extension, backend,
  publishers, and subscriptions in `application.json`.
- Installed copies (`Instance`): one per application per scope. `Install`
  resolves the inputs (defaults, generated passwords, JSON settings),
  claims the slot, readies the project container or names a dedicated one
  (`futrx-app-<id>`), allocates a host port, runs the install through the
  `Installer`, starts the backend, and records the instance. Installing over a
  failed attempt is a retry: the attempt is torn down first. Installing
  globally an application that lives in project containers installs it in
  every project. `StartInstall` runs the same install in the background and
  `Installations` follows it with a redacted, bounded log; a restart marks an
  interrupted install as failed.
- Lifecycle: `Start`, `Stop`, `SetPort`, and `Uninstall`, each under the
  instance's lock and published while the lock is held. Starting a copy whose
  application moved on reinstalls it. Failed and installing copies can only be
  retried or uninstalled.
- Upgrades: a copy whose recorded version or container build differs from the
  catalog is reinstalled when its package is replaced, at startup
  (`UpgradeOutdated`, running containers only), and when its project container
  comes back (`UpgradeProject`). `RestoreProject` reprovisions running copies
  after a project's container was replaced.
- Packages and the marketplace: `Marketplace` lists the signed public release
  index against what is installed; `ApplyMarketplace` downloads a release and
  stores it as a package, or retries the upgrades of the current version.
  `RemovePackage` refuses a package still installed unless asked to uninstall
  its copies.
- Backends: an application's Go backend runs as one child process per
  installed copy. `DescribeBackend` and `CallBackend` reach a running copy's
  backend as the caller, refusing administrators-only backends to others.
  Backends that ask for it are kept running in the background
  (`StartBackground`), and subscribed events are routed to running backends
  through a bounded queue.
- Agent turns and tools: a backend may start and read agent turns
  (`AgentTurnsForInstance`), authorized against the chat and its owner; a turn
  may call opted-in backends with a capability (`IssueApplicationTools`,
  `CallAgentApplication`) that expires after four hours.
- Web origins and sockets: a running project application that declares
  `web` is served on `<subdomain>--<project-slug>.<public-host>`, and one that
  declares `socket` accepts relayed WebSockets. `RequireWebAccess` keeps the
  workspace applications (`code-server`, `terminal`, `file-manager`) behind
  the workspace access permissions and audits every decision on them.
- Who may do what: managing global copies, packages, and the marketplace is
  for administrators (`AuthorizeAdmin`); project routes are for project
  members, which the project handler checks before delegating; the catalog,
  UI extensions, and global backends are for every signed-in user. The
  handler reads the caller from `coretransport.RequireCaller` and the service
  decides.

## Storage

- `DATA_DIR/applications/global.json` and
  `DATA_DIR/applications/projects/<project-id>.json` (mode 0600, folders 0700):
  the installed instances, including generated secrets, replaced through a
  temporary copy.
- `DATA_DIR/application-turns/<sha256 of instance>/<sha256 of request>.json`:
  the agent turn receipts of each installed copy.
- `DATA_DIR/applications/bin`, `build`, `build-cache`, and `data/<instance>`:
  compiled backends, their generated modules, the Go build cache, and each
  copy's backend data, which only an uninstall deletes.

Install runs, grants, active agent turns, and the marketplace index cache are
kept in memory.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET`, `POST` | `/api/applications` | List or install global copies (admin) |
| `GET`, `POST` | `/api/applications/installations` | Follow or start a global install (admin) |
| `GET` | `/api/applications/marketplace` | The published applications (admin) |
| `POST` | `/api/applications/marketplace/<id>/<version>` | Install or update a release (admin) |
| `GET`, `DELETE` | `/api/applications/packages[/<id>]` | List or remove stored packages (admin; `?uninstall=true` cascades) |
| `GET` | `/api/applications/catalog` | The catalog |
| `GET`, `HEAD` | `/api/applications/catalog/<id>/ui/<path>` | A UI extension asset, revalidated by ETag |
| `GET` | `/api/applications/ui` | The extensions the caller should load |
| `GET`, `DELETE` | `/api/applications/<instance>` | A global copy, or uninstall it (admin) |
| `GET` | `/api/applications/<instance>/credentials` | Its connection details (admin) |
| `POST` | `/api/applications/<instance>/start`, `/stop` | Start or stop it (admin) |
| `PUT` | `/api/applications/<instance>/port` | Change its host port (admin) |
| any | `/api/applications/<instance>/backend[/<path>]` | Describe (`GET` bare) or call its backend |
| | `/api/projects/<project>/applications[/...]` | The same per project, plus `/socket[/<path>]` |
| any | `/agent-api/applications/<id>/<path>` | Agent tool calls, with `Authorization: Bearer <capability>` |
| `GET`, `HEAD` | `/apps/<project-slug>/<application-id>/...` | Redirect to the application's web origin |
| any | `<subdomain>--<project-slug>.<public-host>/...` | Proxied to the application's service |

Status codes: 401 without a caller, 403 for a non-administrator on an admin
route and for a backend or workspace application the caller may not use, 404
for an instance outside the route's scope, 409 for a conflicting install or
state, 422 for an unsupported action, 503 when the feature, its container
runtime, packages, or marketplace is unavailable. The web origins send an
anonymous navigation to sign in and answer 403 to an account that is no
longer registered.

## Integrations

- `integration/backendhost` implements `BackendHost`: it compiles a backend's
  Go source with the server's own module versions (offline first) into a
  cache keyed by fingerprint, runs one go-plugin child process per instance,
  binds event publishing and agent turns, and replaces processes when a
  package is replaced or an instance's configuration changes.
- `integration/marketplace` implements `Marketplace`: it downloads the release
  index from `MarketplaceReleasesURL`, verifies its Ed25519 signature with the
  embedded key, caches it for a minute, and opens release archives with an
  idle timeout.

## Depends on

- `core/access`, `core/audit`, `core/events` (through the wiring), and
  `core/transport`.
- The workspace access feature, which decides who may open the IDE, the
  terminal, and the file manager.
- The run feature, whose prompts run application agent turns and which asks
  this feature for application tools and the Browser viewer.
- The chat, project, and auth services, through the interfaces
  `service.go` and `agent_turn.go` declare: `ProjectContainers`,
  `RunningProjects`, `Accounts`, `ProjectDirectory`, `AgentChats`,
  `AgentProjects`, `AgentIdentities`, and `AgentPrompts`.
- The legacy catalog and container integration
  `internal/integration/containers/applications`, which implements
  `Registry`, `PackageCatalog`, `Installer`, and `PortAllocator`. It moves
  into this feature in a later phase.
- The wiring: `internal/stores/stores.go` opens both stores (and
  `NewApplicationStore` for `cmd/upgrade-workspaces`);
  `internal/service/services.go` builds the service with the marketplace
  client, the project visibility, and the agent runtime, and
  `NewApplicationBackends` builds the backend host for `cmd/remote/main.go`
  and `pkg/applicationtest`; `internal/transport/transport.go` builds the
  handlers, gives the web routes the auth middleware's `Identify`, and hands
  the project handler this handler and the service.

## Known exceptions

- `RequireWebAccess` recognises the workspace applications by id until
  applications declare the permissions they need in their manifest.

## Tests

`tests/` covers the feature through its exported API with fakes for the
interfaces the service declares, temporary directories for storage, and real
backends compiled with the Go toolchain (skipped by `-short` or without one).
Two groups of tests need what `tests/` may not import, so they live next to
it:

- `internal/integration/containers/applications/backend_catalog_test.go`
  compiles backends read through the real catalog loader, on the host built
  by `NewApplicationBackends`.
- `internal/transport/applications_web_test.go` and
  `applications_web_browser_test.go` run the web routes as the wiring builds
  them, with real sessions, the auth middleware's `Identify`, the browser
  protection, and the project handler's certificate check. The browser test
  runs only with `FUTRX_BROWSER_TEST=1` and Playwright.
