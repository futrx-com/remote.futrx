# Architecture

This page shows how the backend, frontend, and host setup fit together, and where to find each part in the code.

```mermaid
flowchart LR
    Client -->|HTTPS| Caddy
    Caddy -->|main site and app origins| Server["Go server<br/>backend/cmd/remote"]
    Caddy -->|"dev URLs, after /auth/verify"| Container
    Server --> Data[("DATA_DIR")]
    Server -->|lxc| Container["Project container<br/>agent CLI, /workspace"]
```

## Backend

[`backend/`](../../backend/) is one Go module with three main layers.

- [`cmd/remote/`](../../backend/cmd/remote/) is the composition root. `main.go` opens the stores, builds every service, and serves HTTP. Each `<module>.go` file builds one module's routes. Modules are connected only here.
- [`internal/core/`](../../backend/internal/core/README.md) holds shared mechanisms: callers and permissions, the audit log, events, HTTP helpers and the auth middleware, config (the only package that reads the environment), atomic file writes, and the `lxc` runner.
- [`internal/modules/`](../../backend/internal/modules/README.md) holds one folder per feature. Each has layers such as `service/`, `storage/`, and `transport/`, and a README with its files, routes, and dependencies.

| Module | Owns |
| --- | --- |
| [`auth`](../../backend/internal/modules/auth/) | Sessions, the local administrator, Google sign-in, and two-factor |
| [`user`](../../backend/internal/modules/user/) | Registered users and their base role |
| [`usersettings`](../../backend/internal/modules/usersettings/) | Each user's theme and default chat settings |
| [`project`](../../backend/internal/modules/project/) | Projects: metadata, members, secrets, and lifecycle |
| [`vault`](../../backend/internal/modules/vault/) | Protected secrets, and the gateway agents use them through |
| [`container`](../../backend/internal/modules/container/) | Project containers, the base image, and the agent CLIs inside them |
| [`workspacefiles`](../../backend/internal/modules/workspacefiles/) | Reading and uploading files in a chat's workspace |
| [`workspaceaccess`](../../backend/internal/modules/workspaceaccess/) | Who may use the terminal, files, Git, and browser tools |
| [`previewaccess`](../../backend/internal/modules/previewaccess/) | The `/auth/verify` check Caddy runs before serving a dev URL |
| [`projectshare`](../../backend/internal/modules/projectshare/) | Time-limited share links for one preview |
| [`chat`](../../backend/internal/modules/chat/) | Chats, their history, search, and the chat WebSocket |
| [`run`](../../backend/internal/modules/run/) | Running one agent turn and streaming its events |
| [`harness`](../../backend/internal/modules/harness/) | The agent CLIs. See [Agent integrations](agents/README.md) |
| [`workspacehub`](../../backend/internal/modules/workspacehub/) | The live list of chats and projects in the sidebar |
| [`usage`](../../backend/internal/modules/usage/) | The token and cost ledger and the price table |
| [`applications`](../../backend/internal/modules/applications/) | Installable apps: packages, installs, app backends, and app events |
| [`push`](../../backend/internal/modules/push/) | Web Push notifications |
| [`email`](../../backend/internal/modules/email/) | The SMTP account and outgoing email |
| [`server`](../../backend/internal/modules/server/) | Self-update, host information, and the version |

The other programs in [`cmd/`](../../backend/cmd/) are host tools, such as `infra`, which installs and updates a host, and `build-base-image`. [`pkg/`](../../backend/pkg/) holds packages for app backends and their tests.

The rules for modules are in the [backend guardrails](../../.development/guardrails/backend/README.md).

## Frontend

[`frontend/src/`](../../frontend/src/README.md) starts at `main.tsx`, then `App.tsx`, `router.tsx`, and one folder per screen area in `pages/`.

- `modules/<feature>/` owns a feature's UI, hooks, services, state, and API clients. Each has a README, and most pair with a backend module.
- `core/` holds shared UI parts, hooks, and the base HTTP and WebSocket clients.

`npm run build` writes the app to `backend/public`, and [`backend/static.go`](../../backend/static.go) embeds it in the server binary. The layer rules are in the [frontend guardrails](../../.development/guardrails/frontend/README.md).

## Infrastructure

- [`infra/install.sh`](../../infra/install.sh) and [`infra/update.sh`](../../infra/update.sh) install Go, then hand over to `remote-infra` ([`backend/cmd/infra`](../../backend/cmd/infra/)). It sets up the host: packages, Node, Caddy, LXD, the systemd unit, the host agent CLIs, and the base image.
- The [Caddyfile](../../backend/cmd/infra/templates/Caddyfile.tmpl) and [systemd unit](../../backend/cmd/infra/templates/remote.futrx.service.tmpl) are templates there.
- [`infra/versions.env`](../../infra/versions.env) pins the agent CLIs, Node, and Go. See [Updating pinned versions](../../.development/updates/README.md).

## How a request flows

1. Caddy serves HTTPS. On the main host it forwards every request to the Go server on `127.0.0.1:7682`, and refuses `/internal/*` from outside.
2. The [auth middleware](../../backend/internal/core/transport/middleware/auth.go) wraps every request. For `/api/` and `/ws` paths, it requires a registered user's session and stores the caller on the request.
3. [`router.go`](../../backend/cmd/remote/router.go) sends the request to a module's `transport` handler, which reads the caller and calls the module's service.
4. The service checks permissions and does the work. Any other path serves the embedded web app.

Dev URLs (`<slug>--<port>.dev.<host>`) work differently. Caddy asks `/auth/verify` first, then proxies straight to the project container. App origins (`<label>--<project>.<host>`) go through the Go server, which checks the session before it proxies to the app.

### Realtime

The main WebSockets are:

- `/ws/workspace` (`workspacehub`): the sidebar's chats and projects, then each change.
- `/ws/chat/{id}?since=` (`chat` and `run`): the chat's stored events after `since`, then live events. The client also sends prompts, cancels, and answers here.
- `/ws/agent-auth/<provider>` (`harness`): live sign-in state.

The run module writes every event before it broadcasts it, so a reconnect with `since` catches up. How a turn reaches the agent CLI is in [Agent integrations](agents/README.md#how-a-turn-runs).

## Where data lives

- `DATA_DIR` (default `/opt/remote.futrx/data`) holds the server's files. Most are JSON files that [`core/storage`](../../backend/internal/core/storage/) replaces atomically. Each module README lists its files.
- Chats, their events, and each agent's native session live in SQLite at `DATA_DIR/conversations.sqlite`. See the [chat module](../../backend/internal/modules/chat/README.md#storage).
- Project workspaces live on the host under `/var/lib/remote/projects/` and appear as `/workspace` in the container. Agent state sits in the project's `agent-home/` folder. Both survive container replacement.
- LXD holds the containers and the base image.

## Lifecycle events

[`internal/core/events`](../../backend/internal/core/events/README.md) has in-process event streams. `UpdatePublisher` reports self-updates. `ApplicationPublisher` reports app catalog and install changes, and a bridge turns them into public events on the `ApplicationBus`, which delivers them to app backends. Events live in memory only. `cmd/remote/main.go` connects publishers to subscribers.

## Permissions

[`internal/core/access`](../../backend/internal/core/access/) decides who may do what. Each owning service declares its permissions in a `permissions.go` file, such as [`chat/service/permissions.go`](../../backend/internal/modules/chat/service/permissions.go). [`cmd/remote/permissions.go`](../../backend/cmd/remote/permissions.go) registers them all. Handlers pass the caller to the service, and the service asks for a decision. Administrators are always allowed. For anyone else, a matching deny wins over an allow. With no match, the built-in member role and then the permission's baseline decide, and otherwise the answer is no. Roles and grants are stored in `DATA_DIR/permissions.json`.

## Push notifications

The [`push`](../../backend/internal/modules/push/README.md) module sends Web Push. Its frontend pair is `frontend/src/modules/notifications` with the service worker in [`frontend/public/sw.js`](../../frontend/public/sw.js). Each appended chat event passes through [`notifying_repositories.go`](../../backend/cmd/remote/notifying_repositories.go) to push. Push notifies only for agent questions and finished or failed runs, and skips users who are watching the chat. Without a VAPID key, push stays off.
