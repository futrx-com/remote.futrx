# Architecture

This document describes how remote.futrx is put together: its runtime topology, the layers of the backend, the trust boundaries that matter for security, and where the load-bearing code lives. It is the map; the [`docs/`](docs/) tree holds the per-subsystem deep dives, and the [threat model](docs/threat-model.md) analyzes the boundaries described here.

## What it is

remote.futrx is a **single-server, self-hosted** workspace for Claude Code,
Codex, MiniMax through the Codex harness, Kimi Code, and Antigravity. A user creates a project,
the platform gives that project an isolated Linux container, and the user
drives interactive or scheduled agent turns against the project's files from
the browser—with chat, terminal, code editor, file manager, Git history, task
schedules, and live app previews attached to the same project.

Everything runs on one host. There is no clustering, no external database, and no multi-node story (see [Known limitations](docs/known-limitations.md)).

## Runtime topology

```mermaid
flowchart TB
    User["Browser user"]

    subgraph Host["Single host (Ubuntu/Debian, runs as root)"]
        Caddy["Caddy — public HTTPS edge<br/>on-demand TLS, forward_auth, cookie stripping"]
        Go["Go backend — 127.0.0.1:7682<br/>embedded Preact SPA + REST + WebSockets"]
        Stores["Stores under DATA_DIR<br/>JSON metadata + JSONL chat logs<br/>derived SQLite chat index"]
        LXD["LXD daemon"]

        subgraph C1["Project container A (unprivileged LXD)"]
            AgentA["Agent CLI (root, skip-permissions)"]
            AppWeb["Optional installed application web service"]
            AppA["Project dev servers"]
        end
        subgraph C2["Project container B ..."]
        end
    end

    User -->|HTTPS| Caddy
    Caddy -->|"main host → loopback"| Go
    Go -->|"authenticated label--project.host gateway"| AppWeb
    Caddy -->|"&lt;slug&gt;--&lt;port&gt;.dev.host → :port"| AppA
    Go -->|reads/writes| Stores
    Go -->|lxc CLI| LXD
    LXD --> C1
    LXD --> C2
    Go -.->|"bind mounts /workspace, agent homes"| C1
```

**Key facts about the topology:**

- The Go backend is **one process, bound to loopback** (`HOST=127.0.0.1:7682`, [`backend/internal/config/config.go`](backend/internal/config/config.go)). Caddy is the only thing listening on the public interface.
- The backend runs as **root** ([`infra/templates/remote.futrx.service.tmpl`](infra/templates/remote.futrx.service.tmpl), `User=root`) because it drives the `lxc` CLI and chowns workspace files into the container idmap. This is a deliberate design choice with security consequences — see the [threat model](docs/threat-model.md).
- There is **no external database service.** Authoritative platform state is flat files under `DATA_DIR` (`/opt/remote.futrx/data`): JSON for auth/users/projects/access/secrets and append-only JSONL for chat event logs. A disposable embedded SQLite database persists chat event offsets and transcript-turn ranges for bounded reads, validating them against JSONL file metadata and a prefix fingerprint before extending them. Concurrency is guarded by in-process mutexes only.
- Each project is **one unprivileged LXD container** built from a shared base image (`futrx-remote-dev-base`: Ubuntu 24.04 + Node 22 + pinned agent CLIs + Chromium). Durable state lives on the host and is bind-mounted in. Optional applications add their own software when installed.

## Public host classes

Caddy ([`infra/templates/Caddyfile.tmpl`](infra/templates/Caddyfile.tmpl)) terminates HTTPS for the main host, project preview hosts, and installation app hosts. This routing table _is_ the external attack surface:

| Host pattern                     | Routes to                                          | Auth at the edge                                                                                                         |
| -------------------------------- | -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| `remote.example.com` (main)      | Go backend on loopback                             | App session middleware; `/internal/*` blocked externally                                                                 |
| `<slug>--<port>.dev.<host>`      | Project dev server on `<slug>.lxd:<port>`          | `forward_auth` → `/auth/verify` (**project membership enforced**, or a valid public share link for that exact slug+port) |
| `<label>--<project-slug>.<host>` | Go application gateway → declared project app port | Session, registered account, project membership and running installation                                                 |

Two properties of this table are load-bearing and both are analyzed in the threat model:

1. **Wildcard subdomains use on-demand TLS**, gated by the backend's `/internal/tls-ask` so only existing project previews and running web installations can mint certificates ([`handler.go` `HandleTLSAsk`](backend/internal/features/project/transport/handler.go)).
2. **Caddy strips the platform cookies** (`remote_session`, `remote_2fa_pending`, `remote_oauth_state`, `return_to`, `remote_share`) via `header_up` before proxying preview requests into a container. The backend's authenticated application web route separately strips cookies before forwarding to an installed application's declared port.

## Backend layering

The Go backend is strictly stratified. Requests flow **down** through the layers; lower layers never call up.

```
transport/  ── HTTP handlers, WebSocket sockets, auth middleware
    │
service/    ── business logic: chat, prompt, project, user, auth, container/*, workspacefiles, ...
    │
integration/ & stores/  ── the outside world: lxc CLI, git CLI, host fs, Google OAuth; file-backed stores
```

| Layer           | Responsibility                                                      | Entry points                                                                                                                                                        |
| --------------- | ------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **transport**   | Route parsing, session/membership gates, JSON encoding, WS upgrades | [`app/app.go`](backend/internal/app/app.go), [`core/transport/middleware/auth.go`](backend/internal/core/transport/middleware/auth.go), each feature's `transport/` |
| **service**     | All policy: what a request is allowed to do and what it means       | [`service/services.go`](backend/internal/service/services.go)                                                                                                       |
| **integration** | Typed wrappers over host tools (`lxc`, `git`, `/proc`, Google)      | [`integration/`](backend/internal/integration/)                                                                                                                     |
| **stores**      | File-backed persistence with in-process mutexes                     | [`stores/`](backend/internal/stores/)                                                                                                                               |

Composition roots: [`backend/cmd/remote/main.go`](backend/cmd/remote/main.go) (server), [`backend/internal/service/services.go`](backend/internal/service/services.go) (services), [`backend/internal/config/containers.go`](backend/internal/config/containers.go) (the container-capability stack).

### Sending email from a service

`Services.Mailer` ([`features/email/service/mailer.go`](backend/internal/features/email/service/mailer.go)) is the one entry point for outbound email. A calling service composes a message with a fluent builder and never touches the stored SMTP configuration, MIME multipart, `net/smtp`, or HTML email markup:

```go
err := deps.Services.Mailer.Mail().
    ToUser(ownerEmail).                       // or .To("someone@example.com")
    Subject("Your run finished").
    Heading("Run finished").
    Text("The agent finished the run you started.").
    KeyValues([2]string{"Project", name}, [2]string{"Duration", d.String()}).
    Button("Open the run", runURL).           // http/https only; anything else fails the mail
    Note("You are receiving this because you started the run.").
    SendAsync(ctx)                            // or Send(ctx) when the outcome matters
```

- **Blocks, one shell.** `Heading`, `Text`, `Button`, `List`, `KeyValues`, `Code`, `Divider`, `Note` stack inside the single branded card. Each block renders both the HTML and its plain-text equivalent, so every message ships a matching `text/plain` alternative that nobody has to hand-write.
- **Errors are deferred** to `Build`, so the chain stays unbroken and the caller writes one error check. `SendAsync` still runs that validation and recipient resolution synchronously and returns the error immediately — only the actual SMTP round trip happens in the background, never a composition mistake.
- **One message per recipient**, deduplicated — no recipient learns who else was mailed. Each recipient is its own SMTP session (there is no pooling), so a very large recipient list is not the intended use.
- **`SendAsync` never blocks a request**: the background goroutine closes over the already-built messages, never the builder, and delivers on its own 30s budget with a bounded number of concurrent SMTP sessions (`maxConcurrentSends`), outliving the request context. Delivery is best-effort and in-memory — a send in flight when the process exits is lost.
- **An unconfigured server is a logged no-op**, not an error — the same way push degrades without a VAPID key, and the log line masks the address (`j***@example.com`). A feature must not fail because an administrator has not configured SMTP. Mail that must actually arrive — a 2FA code, an invitation — calls `.Required()` before `Send`/`SendAsync`, which turns that same case into `ErrNotConfigured` instead of a silent drop. The admin-facing test send in the email feature's `Service` uses `Required()` for the same reason: an administrator asked directly and must be told.

The email feature's `Service` ([`backend/internal/features/email`](backend/internal/features/email/README.md)) still owns the configuration itself (normalise → verify against the live SMTP server → persist to `DATA_DIR/smtp.json`), decides that only administrators may change it, and is handed only to the admin settings handler.

## Identity, sessions, and access

Three **separate** concerns, deliberately not conflated ([deep dive](docs/02-workspaces/02-auth-users-and-access.md)):

1. **Platform identity.** Exactly one local-admin account (email + password, argon2id, min 12 chars, in `local-admin.json`); every other user signs in through **Google OAuth only** and must be invited first. There is no self-signup. The first claim is gated on a one-time token generated at startup and printed only to the server terminal (`setup-token.json` holds its SHA-256, never the token), so an unclaimed server cannot be taken over by whoever loads the page first; once an administrator exists, that administrator authorises any further claim instead.
2. **Agent-provider credentials.** Host-wide OAuth tokens for
   Claude/Codex/Kimi, managed by an admin and **shared by all projects and
   users** on the box. Claude and Codex can each retain multiple named
   subscription credentials but expose one validated active host identity at
   a time. The saved-account vault (`agent-accounts.json`) and its activation
   rules belong to [`service/harness/auth`](backend/internal/service/harness/auth);
   provider adapters supply only credential placement, validation, identity,
   and isolated login. MiniMax instead reads `MINIMAX_API_KEY` from each
   project's secret store, while Antigravity authenticates through `agy`
   inside one project and stores that state in its project-specific durable
   provider mount.
3. **Per-project membership.** A flat email access-list per project (`projectaccess/<id>.json`). Any member — not only admins — can read/write that project's secrets and edit its member list.

**Sessions** are stateless HMAC-SHA256 tokens (`{email, sub, iat, exp, sid}`, 30-day expiry) signed by a random key at `DATA_DIR/session.key` ([`session_codec.go`](backend/internal/features/auth/service/session_codec.go)). The cookie is `HttpOnly; Secure; SameSite=Lax` and **domain-scoped to the base host** so it reaches preview subdomains for `forward_auth`. By default there is still no server-side session store: logout only clears the cookie, and per-request `IsRegistered` checks are the only way a session is invalidated early.

An account can opt in, from Settings → Security, to a small tracked-session model layered on top of the same stateless cookie, via three independent per-account toggles held in `SessionRegistry` ([`session_registry.go`](backend/internal/features/auth/service/session_registry.go)): **single active session** (a new login supersedes the account's previous session id, checked inside `CurrentSession` alongside the existing local-admin-vs-Google rule), **sign-in history** (a bounded, newest-first record of past logins), and **recovery-code alert** (settable only while TOTP 2FA is also enabled; flags a login that used a recovery code instead of the authenticator app, surfaced on `/auth/me`). TOTP 2FA itself is a fourth, independent toggle (`twofactor.go`) that adds a second factor to the login flow (`/auth/2fa/verify`) without requiring any of the other three. None of the four toggles affects an account that has not turned it on: `CurrentSession`'s registry lookup, the history write, and the alert check are all short-circuited by the account's cached `SecurityPreferences`/2FA-enrollment state, so the stateless, zero-lookup path described above is exactly what unopted accounts still get.

**Request gating** ([`middleware/auth.go`](backend/internal/core/transport/middleware/auth.go)): the middleware covers `/api/*` and `/ws*` only. It requires a valid session for a registered user, then two setup preconditions: local admin claimed, and at least one module marked `SatisfiesAccessGate` ready. A no-auth gate module is ready immediately; managed code/device modules require an authenticated binding; external auth cannot be a gate because Remote has no authoritative status signal for it. The module-driven auth catalog and streams remain reachable while this gate is closed. Admin-only routes and project-membership routes re-check authorization per handler.

## Request lifecycle: a prompt

```mermaid
sequenceDiagram
    actor User
    participant SPA as Preact SPA
    participant WS as /ws/chat/{id}
    participant Prompt as runservice.Service
    participant Runtime as module.Runtime
    participant Provider as harness.Provider
    participant Prep as execution.Preparer
    participant Cmd as integration/harnesses/runtime
    participant Projects as harness.ProjectResolver
    participant LXD as LXD container
    participant CLI as Agent CLI

    User->>SPA: Type prompt, send
    SPA->>WS: {type:"prompt", text}
    WS->>Prompt: StartPrompt (single run per chat)
    Prompt->>Runtime: validate scope + lookup provider
    Prompt->>Provider: Run(provider-neutral request)
    opt Project chat
        Provider->>Prep: Prepare(project + selected features)
        Prep->>Projects: resolve + start/reconcile
        Projects->>LXD: enforce lifecycle
        Prep->>LXD: provision CLI, credentials, and assets
        Prep->>Projects: load project secrets
        Prep-->>Provider: prepared container target
        Provider->>Cmd: build common lxc exec envelope
    end
    Provider->>CLI: execute native host/container command
    CLI-->>Provider: provider-native stream/protocol
    Provider-->>Prompt: normalized agent events
    Prompt-->>WS: normalized events (persisted to JSONL, broadcast)
    WS-->>SPA: live text / reasoning / tool calls / usage
    opt Successful project run with managed credentials
        Provider->>LXD: best-effort credential sync to host
    end
```

The run hub ([`features/run/service/hub.go`](backend/internal/features/run/service/hub.go))
enforces **one run per chat**, persists every event through the chat repository,
and replays history to reconnecting subscribers by sequence number. Provider
adapters ([`integration/harnesses/claude`](backend/internal/integration/harnesses/claude),
[`integration/harnesses/codex`](backend/internal/integration/harnesses/codex),
[`integration/harnesses/minimax`](backend/internal/integration/harnesses/minimax),
[`integration/harnesses/kimi`](backend/internal/integration/harnesses/kimi), and
[`integration/harnesses/antigravity`](backend/internal/integration/harnesses/antigravity)) normalize each
provider's available output into a shared event stream. Antigravity print mode
provides plain streamed text rather than structured tool/usage events.

Harness composition uses the validated provider-owned factory contract in
[`service/harness/module`](backend/internal/service/harness/module). Each adapter
package exposes one `NewFactory()` from its local `factory.go` and is
compile-time checked against `module.FactoryBuilder`. The factory keeps public
descriptor metadata separate from its private provisioning profile and
project-preparation policy. `AuthNone` modules omit the binding; all other auth
modes require one. Project-capable modules must provide a profile; a host-only
module may provide one when it runs a locally installed CLI, or omit it for a
remote integration.

Catalog construction rejects duplicate or unsafe IDs, multiple defaults,
invalid auth/scope/feature combinations, and overlapping persistent-state
mounts before the server starts. `Catalog.Build` then returns one
`module.Runtime` that owns matching provider and authentication registries, so
consumers cannot combine state built from different catalogs. The provider
runtime contract itself stays narrow: identity, capability discovery, and
execution.

Provider-specific commands, protocols, parsers, credentials, capability
probes, and profiles live in the concrete
[`integration/harnesses`](backend/internal/integration/harnesses) adapters. Neutral
provider contracts belong to the services layer in
[`service/harness`](backend/internal/service/harness), and shared project
start/provision/secret orchestration lives in
[`service/harness/execution`](backend/internal/service/harness/execution), while
[`integration/harnesses/runtime`](backend/internal/integration/harnesses/runtime)
assembles the common process and `lxc exec` command shapes used by those
adapters. Each provider factory declares its small preparation policy and
retains native CLI argument and transport ownership.

The explicit composition root in
[`config/harnesses.go`](backend/internal/config/harnesses.go) only lists provider
`NewFactory` functions in deterministic order. There is no backend discovery or
package `init` registration. `service.New` passes application-facing
`module.BuildDependencies`—the narrow
[`ProjectResolver`](backend/internal/service/harness/project.go), full container ports,
and global credential-sync timeout—to `Catalog.Build`. For every project-scoped
module, `module.Factory` constructs `execution.Preparer` from a deep clone of
the validated profile and the provider's `ProjectPreparationPolicy`. It then
projects only `ProjectPreparer`, `CredentialCollector`, and the sync timeout
into the provider callback, alongside an independent validated profile clone.
Those factory dependencies do not expose project-service models or the full
container port set. Current adapters use the shared preparer; importing project
services directly or copying its CLI/workspace/browser/lifecycle workflow would
violate the integration contract.

When application authentication is enabled, service startup additionally
requires at least one managed or no-auth module that declares
`SatisfiesAccessGate`; this prevents a valid-looking catalog from leaving every
application route permanently behind an impossible onboarding gate.

The catalog also owns the provider default. At most one module may be marked
default, and it must support host execution; Codex is the current built-in
default. When no explicit provider is stored, chat creation, user settings,
and skill lookup ask the catalog for the default compatible with the requested
scope, falling back deterministically to the first compatible module.

A chat with **no project** ("loose chat") runs the CLI directly on the host instead of in a container. This path is convenient but removes the container boundary; its consequences are the subject of several threat-model entries.

## Data and persistence model

| Data                             | Location                                                         | Format              | Notes                                                                                       |
| -------------------------------- | ---------------------------------------------------------------- | ------------------- | ------------------------------------------------------------------------------------------- |
| Local admin                      | `DATA_DIR/local-admin.json`                                      | JSON                | argon2id hash, mode 0600                                                                    |
| Users / roles                    | `DATA_DIR/users.json`                                            | JSON                | admin/member rows                                                                           |
| Project metadata                 | `DATA_DIR/projects/<id>/meta.json`                               | JSON                | slug is the container name                                                                  |
| Project membership               | `DATA_DIR/projectaccess/<id>.json`                               | JSON                | flat email list                                                                             |
| Project secrets                  | `DATA_DIR/projectsecrets/<id>.json`                              | JSON                | **plaintext**, mode 0600, not encrypted at rest                                             |
| Public preview links             | `DATA_DIR/projectshares/<id>.json`                               | JSON                | SHA-256 token digests only, mode 0600                                                       |
| Conversations                    | `DATA_DIR/conversations.sqlite`                                  | SQLite              | authoritative metadata, events, branches and current native-session state; WAL transactions |
| Agent quota snapshots            | `DATA_DIR/agent-quota.json`                                      | JSON                | latest provider-reported plan windows per provider account, mode 0600                       |
| Legacy chat backup               | `DATA_DIR/chats/<id>/` after migration                           | JSON/JSONL          | inactive pre-cutover backup; never receives new writes                                      |
| Application agent receipts       | `DATA_DIR/application-turns/<instance-hash>/<request-hash>.json` | JSON                | accepted input, turn identity and execution results                                         |
| Application workflow state       | each backend instance's `DataDir`                                | application-owned   | Scheduled Tasks stores definitions, deadlines and claims in `tasks.json`                    |
| Push subscriptions               | `DATA_DIR/push-subscriptions/sha256-<hash>.json`                 | JSON                | one file per user, filename hashes the email                                                |
| Web Push signing key             | `DATA_DIR/webpush-vapid.json`                                    | JSON                | VAPID P-256 pair, mode 0600; rotating it invalidates every browser subscription             |
| Session key                      | `DATA_DIR/session.key`                                           | 32 random bytes     | mode 0600                                                                                   |
| Google OAuth secret              | `DATA_DIR/oauth.json`                                            | JSON                | plaintext, mode 0600                                                                        |
| SMTP credentials                 | `DATA_DIR/smtp.json`                                             | JSON                | Gmail address + app password, plaintext, mode 0600                                          |
| Provider tokens                  | `/root/.claude*`, `/root/.codex`, `/root/.kimi-code`             | provider files      | copied into every container                                                                 |
| MiniMax project state            | `/var/lib/remote/projects/<slug>/agent-home/minimax`             | Codex-harness files | bind-mounted to `/root/.minimax`; its API key remains in the project secret store           |
| Antigravity project auth/session | `/var/lib/remote/projects/<slug>/agent-home/antigravity`         | provider files      | bind-mounted to `/root/.gemini/antigravity-cli`; survives container replacement             |
| Workspace files                  | `/var/lib/remote/projects/<slug>/workspace`                      | on-disk tree        | bind-mounted to `/workspace`                                                                |
| Agent homes                      | `/var/lib/remote/projects/<slug>/agent-home/*`                   | on-disk tree        | bind-mounted to `/root/.claude` etc.                                                        |

Conversations use transactional SQLite with WAL, full synchronous durability,
foreign keys and an exclusive store lease. Event payloads, indexed grouping
fields, branch counters and relevant metadata commit together. Transcript
pages and message searches read the retained events directly.
Other JSON stores continue using temp-file + rename and do not share a
cross-store transaction. Application agent receipts and Scheduled Tasks
snapshots fsync both file and directory. The design still
assumes one backend process. The old disposable `transcript-index.sqlite` is
removed only after validated migration. See the
[conversation storage and migration guide](docs/dev/conversation-storage.md)
for cutover, recovery and supported backup procedures.

## Container model

Containers are **cattle**; durable state lives on the host and is bind-mounted in ([deep dive](docs/02-workspaces/03-projects-and-containers.md), [`lifecycle/service.go`](backend/internal/service/container/lifecycle/service.go)):

- **Six bind mounts per project:** `workspace` → `/workspace`, plus the
  provider-declared persistent directories for Claude, Codex, MiniMax, Kimi,
  and Antigravity. Antigravity mounts only `/root/.gemini/antigravity-cli`, not the
  whole `.gemini` tree. Host dirs are chowned to uid/gid `1000000` (the
  unprivileged-root idmap) via `os.OpenRoot`+`Lchown` to defeat symlink-swap
  races.
- **A managed LXD profile** (`futrx-workspace`, [`resources/manager.go`](backend/internal/integration/containers/resources/manager.go)) targets **4 GiB memory, 6 CPUs, 2000 processes** and sets `security.nesting=true` for nested-container workloads. Chromium currently launches with `--no-sandbox`, so that setting is not a Chromium sandbox guarantee. Default/profile resource convergence is best-effort because errors from the default `resources.Ensure` path are discarded; explicit per-project overrides fail launch when they cannot be applied. There is **no default disk quota.**
- **Networking:** containers share LXD's default bridge; Caddy reaches them by `<slug>.lxd:<port>` DNS. The bridge has no inter-container ACLs by default.
- **Everything else crosses via `lxc file push/pull` and `lxc exec`:** credentials, project secrets (as `environment.*` config and `--env` args), agent instructions, provider runtime assets, and skill links.

The rootfs is disposable — [`upgrade-workspaces`](backend/cmd/upgrade-workspaces/main.go) replaces containers wholesale onto a new base image, so anything installed outside `/workspace` and the agent homes is lost on upgrade.

## Application-owned agent workflows

Scheduled Tasks is an installable project application. Its backend owns the
clock, cron calculation, task definitions, claims, completion rules and next
occurrences. Its CLI, skill and UI ship in the package. New tasks are active;
the retired core scheduler's data is not automatically imported.

Core provides a generic installation-scoped `Runtime.AgentTurns` capability for
starting and reading ordinary agent turns, durable execution receipts, scoped
application tool calls and opt-in background backend recovery. The applications
service owns policy; the SDK and application process host provide the contract
and RPC transport; provider integration stays in `internal/integration/harnesses`.
Other applications use these same capabilities without scheduler dependencies.

See [Application agent runtime](docs/dev/installable-applications/25-application-agent-runtime.md)
for execution authority and recovery, and [Scheduled tasks](docs/02-workspaces/06-scheduled-tasks.md)
for the application-owned workflow.

## Previews and installed applications

Project containers expose these capabilities ([deep dive](docs/03-platform/06-previews-and-browser.md)):

- **App previews:** the backend runs `ss` inside the container to discover listening ports ([`listeners/scanner.go`](backend/internal/integration/containers/listeners/scanner.go), loopback binds excluded), and each becomes a `<slug>--<port>.dev.<host>` URL. No per-app proxy config is written — DNS + Caddy regex do the routing.
- **Installed application web services:** an application can declare a project port and a required `web.subdomain` label. The backend checks membership and installation status on every `<label>--<project-slug>.<host>` request. `/apps/<slug>/<application-id>/` only redirects to that isolated origin. No editor is installed by core.
- **Browser application:** an installable application ([`applications/browser`](https://github.com/futrx-com/remote-applications/tree/main/applications/b/browser/)) that runs one shared Chromium per project as an unprivileged user with its sandbox on, shown in a drawer and driven by agents over loopback CDP (`127.0.0.1:9222`). Core has no browser-specific code; the application owns its install, launcher, idle shutdown, and `browser` skill.

## Frontend

Remote's web app uses Preact and TypeScript. Vite builds it into
`backend/public`, and Go bundles those files into the server binary. The
app, HTTP API, and WebSockets share the same origin. The browser sends the
session cookie with authenticated requests.

### Frontend layers

In [`frontend/src/`](frontend/src/), `main.tsx` starts the app. `core/`
holds the sign-in gate, router, layouts, app-wide providers, and shared
infrastructure. `pages/` builds screens from feature code in `modules/`.
Each module keeps its components, API calls, hooks, and state together.
See the [frontend contributor guide](frontend/src/README.md).

```mermaid
flowchart TD
    app["core/ · app entry, routing, layouts, providers"]
    pages["pages/ · route screens"]
    modules["modules/ · feature code"]
    core["core/ · shared controls and infrastructure"]

    app --> pages
    app --> modules
    pages --> modules
    pages --> core
    modules --> core
```

### Feature modules

```mermaid
flowchart LR
    modules["modules/"]
    modules --> work["Daily work"]
    modules --> access["People and access"]
    modules --> apps["Agents and applications"]
    modules --> system["Server and settings"]

    work --> chat & workspace & projects
    access --> auth & users & permissions & audit
    apps --> agents & applications & extensions
    system --> settings & server & usage & email & notifications
```

### Inside a module

Modules use the same folder structure. The
[frontend guardrails](.development/guardrails/frontend/README.md) describe the
boundaries, and `npm run check:architecture` checks them. `ui/` holds Preact views, and `hooks/` connects them to services
and state. `services/` holds business logic. Backend requests live in
`transport/`, while `state/` holds in-memory state and browser storage.
Modules can organize files directly in `state/` or use subfolders such as
`memory/` and `persistent/`. Keep module-specific types in
`models/` and constants in `constants/`. Stateless helpers live in
`services/`. Put helpers shared across modules in `core/services/`.
Shared versions of these layers live in `core/`.

UI reaches services and state through hooks. Group related operations in a
service that owns their shared responsibility.

```mermaid
flowchart TD
    page["pages/settings/audit.tsx"]
    hooks["hooks/useAuditLog.ts"]
    factory["state/memory/audit.ts · creates the service and store"]
    service["state/memory/auditLogService.ts · runs commands through auditApi"]
    state["state/memory/ · audit state"]
    api["transport/http/ · sends requests"]
    backend["Go backend"]

    page --> hooks
    hooks --> factory
    factory --> service & state
    service --> api
    api --> backend
```

### Opening the audit settings page

```mermaid
flowchart TD
    url(["/settings/audit"]) --> router["router.tsx"]
    router --> layout["core/layouts/settings/GlobalSettingsLayout.tsx"]
    layout --> page["pages/settings/audit.tsx"]
    page --> hook["useAuditLog · loads and reads audit state"]
    page --> view["AuditLogSettings · renders the result"]
    hook -->|calls| service["AuditLogService"]
    service -->|fetches through| api["auditApi"]
    api --> backend["Go backend"]
```

### Where new code goes

```mermaid
flowchart TD
    start(["New code"]) --> route{"Adds a route?"}
    route -->|Yes| page["router.tsx and pages/"]
    route -->|No| feature{"Belongs to one feature?"}
    feature -->|Yes| module["modules/"]
    feature -->|No| frame{"Frames pages across features?"}
    frame -->|Yes| layout["core/layouts/"]
    frame -->|No| control{"Is a shared UI control?"}
    control -->|Yes| ui["core/ui/"]
    control -->|No| core["core/ for shared infrastructure"]
```

### State and updates

The URL determines which screen is open. Shared
contexts expose the session and user settings from the server. The
workspace module keeps project and chat summaries in a Zustand store and
updates them over the workspace WebSocket. The chat module loads the open
chat's transcript over HTTP and listens for new events on a separate
WebSocket. Drafts are stored per tab. The service worker handles push
notifications and caches the offline fallback page. See
[frontend state ownership](docs/03-platform/07-data-and-frontend-state.md#frontend-state-ownership).

```mermaid
flowchart LR
    URL["Browser URL"] --> router["Router"]
    server["Go backend"] -->|HTTP| context["Session and user settings contexts"]
    server -->|Workspace WebSocket| workspace["Workspace store"]
    server -->|HTTP transcript and chat WebSocket| chat["Active chat"]
    server -->|Web Push| worker["Service worker"]
    tab["Tab storage"] --- drafts["Composer drafts"]
```

**Agent sign-in.** The agents module reads the provider list and initial
sign-in state from the server. It keeps managed provider state up to date
over one WebSocket per provider. The sign-in gate and Settings read that
state through a shared interface. See
[agent authentication](docs/dev/agents/04-authentication-and-access.md).

**Application extensions.** The frontend declares named slots where
installed applications can add UI. The
[applications module](frontend/src/modules/applications/) loads their assets,
registers contributions, and uses the installation scope to decide which
contributions to show. Extension scripts render into the slots through
the DOM independently of Preact. See the
[extension API](docs/dev/installable-applications/06-extension-api.md).

## Catalog application backends

An installable application can also ship Go source in a `backend/` directory
([`docs/dev/installable-applications/15-application-backends.md`](docs/dev/installable-applications/15-application-backends.md)).
The server compiles it and runs it as a child process over
**hashicorp/go-plugin**, one process per installed instance, and forwards HTTP
calls to it at `/api/applications/<instance>/backend/<path>` — which the
application's own `ui/` reaches through `remote.backend.call(...)`. So an application can
add a _server-side_ feature rather than only a button that calls an endpoint
someone else had to write. The contract a backend implements is
[`pkg/applications`](backend/pkg/applications/), a dependency-free package of wire
types; the transport that carries it is `pkg/applications/rpc`, deliberately
go-plugin's net/rpc mode rather than gRPC, since backends are Go programs
built on this server against its own SDK and a language-neutral protocol would
buy nothing but protobuf codegen.

Applications ship **source, not binaries**, because a server runs on whatever
architecture it runs on, and because source is reviewable as a diff. Remote
builds none in: they are published from
[futrx-com/remote-applications](https://github.com/futrx-com/remote-applications)
and reach a server only as signed marketplace releases an administrator adds,
stored under `DATA_DIR/app-packages`
([application packages](docs/dev/installable-applications/16-uploaded-packages.md)). [`internal/features/applications/integration/backendhost`](backend/internal/features/applications/integration/backendhost/)
materializes an application's `backend/` beside a copy of the SDK into a generated
module whose dependency versions are read from the running binary's own build
info — so `go build` resolves entirely from the module cache the server's build
already populated, and the normal path needs no network. Binaries are cached by
a fingerprint of source, SDK, module files, and Go version, so a cold build
happens once per edit and every later start is a stat and a handshake. Backends
recover lazily on the next call by default. `backend.background` opts running
installations into startup and periodic recovery; stopped installations stay
stopped. The per-instance `DataDir` retains application state. Generic agent
execution receipts also survive separately under `DATA_DIR/application-turns`.

The trust boundary here is **admission to the catalog, not the request** —
marketplace review plus an administrator adding the release — for both halves, and it has to carry more weight for
the backend one. `ui/` assets are served from
`/api/applications/catalog/<application>/ui/<path>` to signed-in users only, so
extension code carries exactly the privileges of first-party frontend code and
is reviewed as such. `backend/` source comes from the same package and then _runs
as a child of the server process_, with the server's privileges and the
install's secrets, so it is reviewed as backend code. There is no sandbox for
either and none is implied; the server-side guarantees are narrower and
specific — the registry resolves asset paths inside one application's `ui/` and
nowhere else, responses are typed from the file extension with `nosniff`, and
on the backend path the caller identity is stamped from the session while the
caller's own `Cookie` and `Authorization` headers are withheld, so a backend can
authorize a user without being able to act as them. Process isolation buys
robustness rather than containment: a panicking or hanging backend costs one
call, not the server.

## Deployment and supply chain

Deployment is a single-box, root-driven, idempotent-converge model ([deep dive](docs/04-operations/09-deployment-and-operations.md)):

- **[`infra/install.sh`](infra/install.sh)** is both bootstrap and deployer. It
  clones/selects `/opt/remote.futrx`, re-executes the chosen checkout, then
  walks `infra/steps/00..07` (checkout guard, host deps, host agents/app build,
  Caddy, systemd service, base image, SSH hardening, network-heal timer). It is
  re-runnable without mixing manifests from the old and selected commits.
- **Host agent CLI installation is catalog-driven.** After selecting the target
  checkout, the application step runs `cmd/install-host-agents`, which
  converges every host-scoped module with
  a local profile using that profile's binary, provider-declared version
  arguments, exact semver pin, npm package or install script, timeout, and
  verification policy. Every installer mode targets the application-owned
  `data/host-clis` prefix; the installer, systemd service, and login-shell
  profile all put its `bin` directory first and verify that ordinary command
  resolution selects the same absolute executable that was installed. This
  prevents a stale host-global binary from shadowing a newly installed pin.
  Host-only remote integrations may
  omit a profile and install nothing. The base image and runtime repair consume
  the same profiles for project-scoped modules.
- **[`infra/update.sh`](infra/update.sh)** fetches and hard-resets to the
  requested tag/ref (default `origin/main`), rebuilds, and recycles containers
  onto a fresh base image. Busy-workspace detection is intended to skip active
  runs but is not currently reliable; use a maintenance window or
  `--skip-workspaces` when interruption is unacceptable.
- **CI publishes releases; it does not deploy production.**
  [`.github/workflows/release-on-tag.yml`](.github/workflows/release-on-tag.yml)
  creates a GitHub Release for a semantic-version tag after classifying it.
  Production changes are applied separately by an operator through Remote's
  updater or `infra/update.sh`.
- The backend embeds the [core version manifest](backend/internal/service/harness/provisioning/versions.env) for agent CLIs and the host toolchain. Infrastructure scripts source the same file through [infra/versions.env](infra/versions.env). Each marketplace application owns its dependencies. The [Browser package](https://github.com/futrx-com/remote-applications/tree/main/applications/b/browser) pins Chrome for Testing and verifies downloads from both upstream and the fallback mirror.

The security consequences of applying unsigned update refs as root and of
unverified upstream fetches are covered in the
[threat model](docs/threat-model.md).

## Trust boundaries at a glance

These are the boundaries the [threat model](docs/threat-model.md) reasons about:

1. **Internet → Caddy → backend.** External users hit only Caddy; the backend trusts Caddy's `X-Forwarded-*` headers because only loopback reaches it.
2. **Registered user → other users' projects.** Enforced per-resource in handlers and at `forward_auth`; project previews and application web routes check membership.
3. **Container → host, and container → sibling container.** Unprivileged LXC namespaces plus resource caps are the boundary; the shared bridge and in-container `auth: none` services are the soft spots.
4. **Agent → everything it can reach.** The agent runs as root inside its container (or on the host for loose chats) with safety rails off, so any content it ingests (web pages, files, attachments) is a potential injection vector.
5. **Host → upstreams.** The root-run installer, updater, and base-image build
   pull code and packages from GitHub and external registries; release CI is a
   separate publication path and does not deploy the host.

## Where to read next

- [`docs/01-overview/`](docs/01-overview/) — system overview and the code map
- [`docs/02-workspaces/`](docs/02-workspaces/) — auth, projects/containers, chat/agents, workspace tools
- [`docs/dev/agents/`](docs/dev/agents/) — agent module contracts and the complete extension guide
- [`docs/dev/installable-applications/`](docs/dev/installable-applications/) — the installable-application format, extension slots, and application backends
- [`docs/03-platform/`](docs/03-platform/) — previews & browser, data & frontend state, API & realtime
- [`docs/04-operations/`](docs/04-operations/) — deployment and operations
- [Threat model](docs/threat-model.md) · [Known limitations](docs/known-limitations.md)
