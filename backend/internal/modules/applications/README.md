# Applications

## Owns

Installable applications: databases, services, browser extensions, Go
backends, and agent tools that a user installs with one click, either
globally (a dedicated container shared by the whole server) or in one
project's container. Its frontend pair is `frontend/src/modules/applications`;
the end-to-end design is in the
[installable applications developer guide](../../../../docs/dev/installable-applications/README.md).

- The runtime catalog (`service.OpenCatalog`) admits signed releases and private precompiled
  uploads in Developer Mode and verifies binary receipts on reload. It exposes UI, skills,
  install and uninstall scripts, `bin/host` and `bin/container/` executables.
  The server and workspace upgrader both use this catalog. Source validation
  uses `NewCatalog` in development tooling only. The offline host migration
  in `cmd/migrate/releases/0.50.0` converts earlier packages once.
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
- Online recovery runs under the server lifetime. `ProjectReady` schedules
  one check per running project and coalesces duplicate notifications.
  `ProjectStopping` cancels and drains the check. No harness needs to run.
  A healthy copy stays in place. The installer checks managed files, systemd
  units and declared health probes. It starts inactive services and
  reprovisions missing or outdated copies in place. A replacement container
  requires full provisioning. Stopped copies stay stopped.
- A failed repair sets `recoveryPending` so the next ready event can retry
  the installed copy at the same version. For older errors without the flag,
  recovery checks for an interrupted container command and evidence of an
  installation in the workspace. Failed first installs still require manual
  retry. Stopping recovery preserves the previous status and version.
- Global upgrades run separately on startup. The offline workspace updater
  calls `RestoreProject` after migrations and waits for its result. It retries
  unfinished upgrades that failed against the old container.
  The 0.50.0 migration stages file
  checks for affected instances with the package store. When their container
  becomes available, the installer runs the pending migration before checking
  managed files. The release inventory belongs to the offline command.
- Packages and the marketplace: `Marketplace` lists the signed binary release
  index against what is installed; `ApplyMarketplace` downloads a release and
  stores it as a package, or retries the upgrades of the current version.
  Package updates only reprovision ready project containers. They never start
  a project or run its `setup.sh`. A project with failed setup is identified in
  the update result. Deferred copies catch up after successful project startup.
  `RemovePackage` refuses a package still installed unless asked to uninstall
  its copies.
- Backends: an application's Go backend runs as one child process per
  installed copy. `DescribeBackend` and `CallBackend` reach a running copy's
  backend as the caller, refusing administrators-only backends to others.
  Backends that ask for it are kept running in the background
  (`StartBackground`), and subscribed events are routed to running backends
  through a bounded queue.
- [Project secrets](../../../../docs/dev/installable-applications/04-backends.md#project-secrets)
  share one request-scoped SDK between Remote extensions and packaged
  FutrX apps. The latter use their own origin's `/_remote/backend/` route.
  The gateway resolves the signed-in user's running installation before
  dispatch. Both paths use the same host process and vault checks.
- [Protected mail](../../../../docs/dev/installable-applications/04-backends.md#protected-mail)
  uses a separate RPC callback for each request to an opted-in
  project backend. The backend runner binds the actor and installation and
  limits chat tools to reading and authorized archiving. Moves require POST
  with `organize`. Trash and send require an interactive request. Sending
  requires POST with the app's `send` grant. The vault checks the
  project account, revision and caller’s app permissions before contacting
  the provider. Multiple apps can use the same project login.
- Agent turns and tools: a backend may start and read agent turns
  (`AgentTurnsForInstance`) in a private database scoped to its installation
  and owner. A regular chat ID seeds settings only. The app supplies its own
  UI. A turn
  may call opted-in backends with a capability (`IssueApplicationTools`,
  `CallAgentApplication`) that expires after four hours.
- Web origins and sockets: a running project application that declares
  `web` is served on `<subdomain>--<project-slug>.<public-host>`, and one that
  declares `socket` accepts relayed WebSockets. `RequireWebAccess` keeps the
  workspace applications (`code-server`, `terminal`, `file-manager`) behind
  the workspace access permissions and audits every decision on them.
- FutrX apps: a project application that declares `futrxApp` ships a whole
  web app, a Go server with its screens. Each copy gets a subdomain and a port
  once and keeps them while it is installed, also while it is stopped or while
  a version without the app is installed. The `Installer` runs the server as
  one systemd unit, `futrx-app-<application-id>`, from releases under
  `/opt/remote/futrx-apps/<application-id>`, and routes to a release only after
  it answers with the expected build. A failed update restores the previous
  release. Data lives in `/workspace/.futrx-apps/<application-id>` and stays
  after an uninstall. `Stop` saves the stopped state and closes the address
  before it stops the unit, so a failure leaves the app closed with an error.
  `/workspace/setup.sh` plays no part.
- Each copy records the systemd unit it installed. When an update drops or
  renames `service`, the `Installer` retires the old unit before the new one
  starts, so it can't keep the port.
- Who may do what: managing global copies, packages, and the marketplace is
  for administrators (`AuthorizeAdmin`); project routes are for project
  members, which the project handler checks before delegating; the catalog,
  UI extensions, and global backends are for every signed-in user. The
  handler reads the caller from `coretransport.RequireCaller` and the service
  decides.

## Storage

`service.Open` opens the installed-instance and agent-turn files, and
`service.OpenCatalog` the package store; nothing outside the service opens
them. The package store validates an upload through `service.CatalogPackageReader`,
the catalog's own loader, so storage needs nothing else from the service. The
instance, package, and turn record types live in the module root.

- `DATA_DIR/applications/global.json` and
  `DATA_DIR/applications/projects/<project-id>.json` (mode 0600, folders 0700):
  the installed instances, including generated secrets, replaced through a
  temporary copy.
- `DATA_DIR/application-turns/<sha256 of instance>/<sha256 of request>.json`:
  the agent turn receipts of each installed copy.
- `DATA_DIR/applications/bin` caches verified host executables.
  `DATA_DIR/applications/data/<instance>` holds each copy's backend data.
- `DATA_DIR/app-packages/applications/<id>/` (folders 0700, files 0600): the
  uploaded packages, laid out as a catalog; `meta/<id>.json` records who
  uploaded each and from which archive, and `staging/` holds uploads still
  being written and is cleared on start.
- `DATA_DIR/host-tools/<name>/<version>/<name>` and `bin/<name>`: the host
  executables applications declare, checksum-verified and published through
  the `bin/` symlink.

Install runs, grants, active agent turns, and the marketplace index cache are
kept in memory.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET`, `POST` | `/api/applications` | List or install global copies (admin) |
| `GET`, `POST` | `/api/applications/installations` | Follow or start a global install (admin) |
| `GET`, `PUT` | `/api/applications/developer` | Read or change Developer Mode (admin) |
| `POST` | `/api/applications/developer/upload` | Upload a private compiled ZIP (admin) |
| `GET` | `/api/applications/marketplace` | The published applications (admin) |
| `POST` | `/api/applications/marketplace/<id>/<version>` | Install or update a release (admin) |
| `GET`, `DELETE` | `/api/applications/packages[/<id>]` | List or remove stored packages (admin; `?uninstall=true` cascades) |
| `GET` | `/api/applications/catalog` | The catalog |
| `GET`, `HEAD` | `/api/applications/catalog/<id>/ui/<path>` | A UI extension asset, revalidated by ETag |
| `GET` | `/api/applications/ui` | The extensions the caller should load |
| `GET`, `DELETE` | `/api/applications/<instance>` | A global copy, or uninstall it (admin) |
| `GET` | `/api/applications/<instance>/credentials` | Its connection details (admin) |
| `GET` | `/api/applications/<instance>/logs` | The newest log lines of its FutrX app (admin) |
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
state, 422 for an unsupported action, 503 when the module, its container
runtime, packages, or marketplace is unavailable. The web origins send an
anonymous navigation to sign in and answer 403 to an account that is no
longer registered.

## Integrations

- `integration/backendhost` writes a verified `bin/host` executable
  atomically into the cache. It runs one go-plugin child process per instance,
  binds event publishing and agent turns, and replaces processes when a
  package is replaced or an instance's configuration changes. Processes are
  not meant to outlive the server: the service unit's `KillMode=process`
  makes systemd stop only the server, so `cmd/remote` calls `Shutdown` on
  SIGTERM or SIGINT (which also closes the host to new launches), and at
  startup `StopLeftovers` stops any backend a server that crashed or was
  killed left running. Fresh processes then start as they always do: the
  background ones at once, the rest on first use.
- `integration/containerinstall` implements `Installer` through the lxc CLI:
  it launches a global copy's dedicated container, runs the install and
  uninstall scripts, writes and controls the systemd unit, publishes skills
  into the project workspace, and adds the host proxy device.
- `integration/hosttools` installs the host executables an application
  declares, downloading over HTTPS with an idle timeout and refusing anything
  whose SHA-256 does not match.
- `integration/hostports` implements `PortAllocator`, skipping ports `ss`
  reports bound on the host.
- `integration/marketplace` verifies the signed
  [compiled release feed](../../../../docs/dev/installable-applications/07-publishing.md)
  at `https://remote.futrx.com/api/marketplace/v1/` with the embedded
  production public key. Only explicitly listed versions qualify
  for upgrades. The server and offline migration use the same feed and key.

## Depends on

- `core/access`, `core/audit`, `core/events` (through the wiring), and
  `core/transport`.
- The workspace access module, which decides who may open the IDE, the
  terminal, and the file manager.
- The vault service through `ApplicationMail`, wired by `WithApplicationMail`.
- The run module, whose prompts run application agent turns and which asks
  this module for application tools and the Browser viewer.
- The chat, project, and auth services, through the interfaces
  `service.go` and `agent_turn.go` declare: `ProjectContainers`,
  `RunningProjects`, `Accounts`, `ProjectDirectory`, `AgentChats`,
  `AgentProjects`, `AgentIdentities`, and `AgentPrompts`.
- `core/lxd`, the shared LXD mechanics: `Runner`, `RunWithTimeout`,
  `WithOutput`, and `Publisher` for `integration/containerinstall`, and
  `SplitListenerAddr` for `integration/hostports`.
- Both `cmd/remote` and `cmd/upgrade-workspaces` open the catalog with
  `service.OpenCatalog` and build the installer and port allocator with
  `cmd/internal/applicationstack.New`. The upgrader opens the service it needs
  to restore project applications in `cmd/upgrade-workspaces/services.go`.
- The server opens the service in `cmd/remote/composition.go` with the
  marketplace client, project visibility and agent runtime. It builds the
  backend host with `newApplicationBackends`. The handlers in
  `cmd/remote` give web routes the auth middleware's `Identify` and pass
  the application handler and service to the project handler.

## Known exceptions

- `RequireWebAccess` recognises the workspace applications by id until
  applications declare the permissions they need in their manifest.
- Private application repositories use `tools/check` to validate source
  with a pinned copy of Remote. The validator calls `cmd/validate-catalog`
  to load the app through `NewCatalog`. Keep its name, argument and exit
  status stable.

## Tests

`tests/` covers the module through its exported API with fakes for the
interfaces the service declares, fixture catalogs (`fstest.MapFS`), a fake lxc
runner, temporary directories for storage, and real backends compiled with the
Go toolchain (skipped by `-short` or without one). The catalog's validation
rules are reached by loading each case as an `application.json`; the host tool
installer runs the artifacts it installs, so its fixtures are shell scripts.
One group of tests needs what `tests/` may not import, so it lives next to the
wiring:

- `cmd/remote/applications_web_test.go` and
  `applications_web_browser_test.go` run the web routes as the wiring builds
  them, with real sessions, the auth middleware's `Identify`, the browser
  protection, and the project handler's certificate check. The browser test
  runs only with `FUTRX_BROWSER_TEST=1` and Playwright.
