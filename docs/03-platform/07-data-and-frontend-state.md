# Data and frontend state

Send a request from your laptop and open the same chat on your phone. Remote stores the conversation on the server. An unsent draft stays in the original tab.

| What you want to keep | Where it lives |
| --- | --- |
| Sent messages, events, branches and session bookmarks | Embedded SQLite database on the server |
| Files, uploads, agent sessions and the Browser profile | Persistent project directories on the server |
| Access lists, secrets, application data and account preferences | Remote's data directory on the server |
| Drafts and prompts waiting in your tab's queue | Browser session storage |

For a backup, include **both** server trees below. Use a consistent SQLite backup or stop writes before copying the database and associated files. Protect backups like the server itself. They can contain credentials and private conversations.

## Host storage layout

```text
/opt/remote.futrx/data/                 DATA_DIR
├── conversations.sqlite                authoritative conversation database
├── .conversations.lock                 backend/importer ownership lease
├── chats/<chat-id>/                     legacy import sources
│   ├── meta.json
│   └── events.jsonl                    retained until verified duplicate cleanup
├── projects/<project-id>/meta.json
├── projectaccess/<project-id>.json
├── projectsecrets/<project-id>.json
├── user-settings/sha256-<identity>.json
├── users.json
├── local-admin.json
├── oauth.json
├── smtp.json                           provider-neutral SMTP configuration; mode `0600`
├── agent-quota.json                    last reported plan windows per provider account
├── session.key
├── applications/data/<instance>/tasks.json  application-owned schedules and claims
├── application-turns/<instance-sha256>/<request-sha256>.json  generic agent execution receipts
└── uploads/tmp/                        tus chunks and sidecars

/var/lib/remote/projects/<slug>/
├── workspace/                          durable project files
│   ├── .env                             generated project secrets
│   ├── .uploads/                        chat attachments
│   ├── .browser/                        Browser application profile and log
│   └── ...                              user source and generated files
└── agent-home/                         durable provider-owned state
    ├── codex/                           mounted at /root/.codex
    ├── claude/                          mounted at /root/.claude
    ├── kimi/                            mounted at /root/.kimi-code
    ├── antigravity/                     mounted at /root/.gemini/antigravity-cli
    ├── withclaude/                      mounted at /root/.withclaude; a home per provider, such as minimax/
    └── withcodex/                       mounted at /root/.withcodex; a home per provider, such as minimax/
```

Application `DataDir` holds workflow state: Scheduled Tasks stores its own
definitions, claims, retries, and acknowledgments there. The separate
`application-turns/` store holds accepted SDK requests and agent execution
results, with hashed paths, private files, and atomic writes. Receipts survive
stop/start, upgrades, and server restarts; uninstall removes them. Applications
save their results before `AgentTurns.Forget`, which removes the receipt and
retains chat history. A server restart makes unfinished receipts interrupted;
retrying the same request can run it again. See
[Application agent runtime](../dev/installable-applications/25-application-agent-runtime.md).

Saved Claude, Codex, Kimi and Antigravity accounts provide credentials to a selected run. A new project terminal can still ask you to sign in. For supported saved accounts the provider home holds separate `run-accounts/<scope>` directories. The scope includes the account, project and original native conversation identity. A native fork keeps the source scope so that it can resume inherited state. Shared settings, instructions and skills can link back to the main provider home.

Access checks control future use of a saved account. Rotate the upstream credentials if someone with access to a project may have copied them.

## Entity relationships

```mermaid
erDiagram
    USER ||--o{ PROJECT_ACCESS : "is listed in"
    PROJECT ||--o{ PROJECT_ACCESS : "grants"
    PROJECT ||--o{ PROJECT_SECRET : "owns"
    PROJECT ||--o{ CHAT : "contains"
    PROJECT ||--|| WORKSPACE : "maps to"
    PROJECT ||--o| CONTAINER : "runs as"
    PROJECT ||--o{ SCHEDULED_TASK : "contains"
    CHAT ||--o{ CHAT_EVENT : "records"
    CHAT ||--o{ SCHEDULED_TASK : "owns"
    USER ||--|| USER_SETTINGS : "has"
    USER ||--o{ SCHEDULED_TASK : "creates"

    USER {
        string email PK
        string role
        int addedAt
    }
    PROJECT {
        string id PK
        string slug
        string cwd
        string status
        string containerName
    }
    CHAT {
        string id PK
        string projectId FK
        string provider
        string cwd
        string sessionIds
    }
    CHAT_EVENT {
        int seq
        int timestamp
        string type
        json payload
    }
    PROJECT_ACCESS {
        string projectId FK
        string email FK
    }
    PROJECT_SECRET {
        string projectId FK
        string key
        string value
    }
    SCHEDULED_TASK {
        string id PK
        string projectId FK
        string chatId FK
        string ownerEmail
        string kind
        string status
        int nextRunAt
    }
```

A chat's project relationship is optional. Project membership is stored as normalized email strings rather than a database foreign key.

## Chat persistence

```mermaid
flowchart LR
    Run["Prompt run"] --> Append["SQLite transaction"]
    Append --> Events["Ordered events, grouping fields and metadata"]
    Events --> Replay["Replay live events after seq"]
    Events --> Transcript["Assemble requested transcript page"]
    Replay --> Client["Chat UI"]
    Transcript --> Client
    Client --> Search["Search request"]
    Search --> CatchUp["Index saved events since checkpoint"]
    Events --> CatchUp
    CatchUp --> Index["Derived full-text index"]
    Index --> Matches["Matching history previews"]
    Matches --> Client
```

Chat metadata includes title, provider, provider session IDs, working directory, project ID, read markers, model/mode controls, skills selected for the next message, skills already loaded in the conversation, and fork state. The `running` flag and cancellation handle are computed from the in-memory run hub and are not persisted. Provider child processes may survive a backend restart, so the restarted control plane cannot automatically rediscover or cancel them.

Ordered SQLite events supply live reconnects. Indexed fields on each event
locate its turn and display item, using `turnId` or legacy `user` boundaries.
History reads assemble the requested items on demand and coalesce adjacent
streaming text/reasoning deltas. Cursors remain event sequences. The browser
initially requests up to 10 turns and older history in pages of up to 20 turns;
a byte budget can end a page within a large turn. Search catches up from saved
events separately from the message-save transaction.

Upgrades perform a one-time streaming migration while the old backend is
stopped. The new database must never be deleted as a cache: it is the source
of truth. Corruption fails closed, and no runtime path falls back to legacy
JSONL. The old offset database is removed after validated cutover. See
[conversation storage and migration](../dev/conversation-storage.md) for
schema ownership, resume checkpoints, backups and rollback compatibility.

Scheduled-task definitions live in each installed application’s host `DataDir`
as `tasks.json`. The application atomically persists definitions and active run
claims before emitting due messages. Claims are retried after a backend restart;
core acknowledges agent results. Stop/start and upgrades retain state; uninstall
removes it.

Rewind selects a new branch with a retained history prefix. Forks also share a
prefix rather than copying the full event log. Their next runs prefer a native
fork at a successful checkpoint retained in that history, then receive only
the missing suffix. Without a usable checkpoint, they start fresh with retained
history. Source native sessions stay intact, and workspace files are not rolled
back. Deleting a chat removes its active database
records; historical branches required by another fork must remain reachable.

## Agent quota snapshots

Subscription windows follow a separate path from the usage ledger. Claude's
adapter owns its stream normalization in `claude/quota.go`. Live Codex runs
use `codex/app_server_quota.go` for the `account/rateLimits/updated`
notifications the app server sends with every token count that carries rate
limits. Only the Codex product's recognized five-hour and seven-day durations
become plan windows; other products and durations are ignored, and a window
that an update leaves out keeps its last reading. A run never requests
`account/rateLimits/read` itself: the app server finishes in-flight requests
before it exits, so an unanswered read would delay the end of the turn.

The Usage tab also reads plan limits on demand, the way Claude Code's `/usage`
and Codex's `/status` do. Providers that can do this implement
`harness.PlanUsageReader`, and `harnessmodule.Runtime.PlanUsageReaders` lists them.
Claude's reader in `claude/plan_usage.go` runs the CLI headless and sends one
`get_usage` control request; Codex's in `codex/plan_usage.go` starts an app
server of its own and sends `account/rateLimits/read`. Each saved account is
read in a private CLI home made from its vault credential, one account at a
time, and a login the CLI refreshed is offered back through
`CaptureRunCredential`. The host login is read in place, and only while the
provider has no active saved account. No prompt or turn is sent.
MiniMax (Claude) and MiniMax (Codex) share one reader,
`vendors.TokenPlanQuota` in `vendors/minimax_token_plan.go`, which calls
`/v1/token_plan/remains` once for each saved Token Plan (`sk-cp-…`) key and
uses the coding bucket's explicit remaining percentages; a pay-as-you-go key
has no plan limits to read. It does not
infer a percentage from the API's ambiguous count fields.

A plan belongs to one provider account. For a saved-account run, the Claude
and Codex adapters wrap the run's event callback with
`harnessruntime.EmitForAccount`, which stamps the saved account ID on every
event. A run on a provider's current host login, which chats without a
pinned account use while no saved account is active, leaves `AccountID`
empty. The prompt service's run event relay
records `EventQuotaUpdated` through its `QuotaRecorder` contract with the
provider and account; quota events are not chat transcript events, and a
cancelled prompt still records readings that arrived before the cancel.
`harness/service/quota` owns the latest session and weekly readings per
provider account and lists them by provider and then account ID. It keys
readings only by account ID; which saved accounts exist and what they are
called stays with the saved-account service. Its `Refresh` asks every plan
reader at most once per `PlanUsageRefreshInterval`; callers within the
interval, or while a read runs, share one answer, and the read continues,
bounded by `PlanUsageReadTimeout`, after a caller stops waiting. A live answer
replaces the account's windows. A failed read keeps them and records why; that
error is kept in memory only and returned beside the account.

The harness's `storage.QuotaStore` persists `{"accounts": [...]}` to
`DATA_DIR/agent-quota.json` using a mode-`0600` temporary file and rename.
Updates and their synchronous, best-effort writes are serialized so an older
save cannot overwrite a newer snapshot. Reads use a separate lock and do not
wait for file writes. Inputs, loaded data, saved snapshots, and returned views
have independent window and percentage values. Missing or unreadable
snapshots, including files from before readings were kept per account, load
as empty and do not prevent startup. Without a repository, readings remain
available for the lifetime of the process.

`GET /api/agent-quota` refreshes and returns the plan readings. The route
requires sign-in when application authentication is enabled and sends responses
without caching.

With Usage open, `usePlanQuota` waits 15 seconds after each request finishes
before starting the next one. Requests time out after 45 seconds and stop when
you leave the page. A failed request leaves the previous readings in place.
A successful empty response clears them.

Usage matches readings to accounts in the auth catalog. It shows saved
accounts with a reading or a read error, along with their name, plan, and
active status. The provider's current login appears while no saved account is
active. When it appears beside saved accounts, Usage labels it **Current
login**. Removing an account also removes it from the view.

Claude displays the percentage used, rounded down. Codex, MiniMax (Claude),
and MiniMax (Codex) display the percentage left, rounded to the nearest whole number. A window with no
percentage has no bar. A reported zero has an empty bar, and anything over
100 fills the bar. Reset times use the viewer's time zone, with the date added
for resets outside today. After the reset time passes, Usage waits for a new
reading. It shows a reading's age after five minutes and updates ages and
countdowns every 15 seconds, even after a refresh fails.

## Project persistence

Project metadata and workspaces are separate:

- `data/projects/<id>/meta.json` stores identity, slug, container name, status, order, resource overrides, and timestamps.
- `/var/lib/remote/projects/<slug>/workspace` stores durable project content.
- `/var/lib/remote/projects/<slug>/agent-home/*` stores durable provider configuration, authentication, and session state.
- `/var/lib/remote/projects/<slug>/agent-home/withclaude` and
  `agent-home/withcodex` store a home per provider used through Claude Code or
  Codex, such as `withclaude/minimax`, with its sessions and, for Codex, its
  model catalog; the host injects the chat's managed API key only when
  starting that provider's run.
- `/var/lib/remote/projects/<slug>/agent-home/antigravity` stores durable
  Antigravity state and is mounted at `/root/.gemini/antigravity-cli`.
- Access and secrets use separate mode-`0600` files.
- Metadata writes use a temporary file and rename where implemented.

## Authentication and settings persistence

| File | Content |
| --- | --- |
| `local-admin.json` | Local administrator email and password hash |
| `oauth.json` | Google OAuth client ID and secret |
| `smtp.json` | Provider-neutral SMTP configuration (host/port/TLS/auth, sender address); mode `0600` |
| `agent-api-keys.json` | Legacy singleton provider API keys; an API-key provider migrates its entry into a named account on first use; mode `0600` |
| `agent-accounts.json` | Saved Claude, Codex, Kimi and Antigravity credentials and named API keys for other providers' models, such as MiniMax's, grouped by provider with an active/default account ID; mode `0600`; credentials are never returned by the API |
| `session.key` | Random key used to sign platform sessions |
| `users.json` | Registered emails, roles, inviter, and timestamps |
| `user-settings/sha256-*.json` | Theme and default chat provider/model/mode/reasoning/tier |

The user-settings filename hashes the authenticated identity key so an email or subject is not used directly as a path.

## Frontend state ownership

```mermaid
flowchart TD
    App["App"] --> Auth["AuthContext"]
    Auth --> Settings["UserSettingsContext"]
    Settings --> Gate["AuthGate"]
    Gate -->|opens router| Router["AppRouter"]
    URL["Current URL"] --> Router
    Router --> Workspace["Workspace route and provider"]

    Workspace -->|opens| Socket["Workspace WebSocket"]
    Socket -->|updates| Store["Workspace store: project and chat summaries"]
    Workspace --> Chat["Active chat"]
    Chat --> Transcript["HTTP transcript and live chat events"]
    Chat --> Composer["Composer drafts, queue, and attachments"]
    Chat --> Drawers["Chat drawers"]
```

The browser reads authentication and user settings from the server at startup.
Once sign-in and setup are complete, the browser opens a WebSocket for the
workspace. Updates from that connection keep the shared project and chat
lists current. When you create or fork a chat, the app puts it in the sidebar
as soon as the create request returns. That way you can open it even if the
WebSocket update is still on its way.

The URL tells the app which page or chat to open. The chat view fetches its
initial transcript over HTTP, then listens for live events and picks up where
it left off after reconnecting. Agent sign-in starts with the
`GET /api/agent-auth` snapshot and receives updates through one socket for
each managed provider.

| What the browser keeps | Where it lives |
| --- | --- |
| Drafts and queued prompts | In memory and in `sessionStorage`, per tab and chat. An unsent attachment needs to be added again after a reload. |
| Last provider, account, and model selection | User settings keep separate preferences for host and project chats. |
| Model catalog | In page memory by user and host or project scope. The server decides when its discovery results expire. |
| Application drawer widths and answered-question summaries | In `localStorage`. |
| Last build the tab reloaded for | In `sessionStorage`. See [how tabs pick up a deployment](../04-operations/09-deployment-and-operations.md#frontend-build-after-a-deploy). |
| Offline page | In the service worker cache. Chats, project files, and the rest of the app still need the network. |

See the [frontend contributor guide](../../frontend/src/README.md) for where
to find the router, shared stores, and feature code.

## Agent capability cache ownership

Agent models and their dependent controls are runtime discovery data, not
durable application records. The backend keeps one process-local entry for the
host and one for each project ID plus current container name. Live,
warning-free catalogs expire after 24 hours; a fallback or warning anywhere in
the catalog reduces its TTL to 2 hours. Expiry is lazy, manual refresh replaces
the entry, and a backend restart clears all entries. Overlapping requests for
one scope share a single discovery operation.

The frontend keeps the latest response for each normalized user and scope in
the current page. It shows that response while requesting an update and
coalesces duplicate requests. The browser does not persist the catalog or
control its freshness. The backend refreshes subscribed scopes when a managed
provider's `authenticated` flag changes or a login completes with a new start
revision. Intermediate login-status changes do not trigger a refresh. The
sidebar's project **Start** action refreshes that project; the Project
workspaces lifecycle actions do not. Requests already in flight remain
coalesced. After signing in through a project terminal,
choose **Refresh models**.

The capability payload also exposes immutable module metadata alongside live
CLI discovery: execution scopes, authentication mode and instructions,
resume/fork support, skill strategy, and browser/application-tool feature flags.
This metadata is decorated from the validated backend module catalog; it does
not originate from provider CLI output.

## Workspace synchronization

```mermaid
sequenceDiagram
    participant UI
    participant WS as /ws/workspace
    participant Hub as Workspace hub
    participant Store as Repositories

    UI->>WS: Connect after auth gate opens
    WS->>Store: List chats and projects
    WS-->>UI: workspace.snapshot
    Hub-->>WS: chat.upsert or chat.delete
    Hub-->>WS: project.upsert or project.delete
    WS-->>UI: Incremental event
    UI->>UI: Upsert, remove, and sort local arrays
```

Members receive a snapshot of their projects, those projects' chats and loose chats. Administrators can see every project. Live project updates recheck membership and change the connection's list of permitted projects. Losing access produces a removal event. Chat updates use that list, while deletion events can carry an ID even for an item outside it. Opening a protected resource still requires a separate access check.

## Current deletion behavior

| Delete action | Data removed |
| --- | --- |
| Delete chat | Chat metadata and event log; active run is canceled first |
| Delete chat | Does not cascade-delete scheduled tasks; a later fire moves the orphaned task to an error state |
| Delete project | Container, project metadata, host project root containing workspace and provider homes, access list, and secrets |
| Delete project | Does not currently cascade to separate chat records that reference it |
| Delete secret | Authoritative secret entry; removal from generated `.env` and LXD environment is attempted best-effort, so stale copies are possible on sync failure |
| Delete user | User-directory entry; project access records are not globally swept |

## Code map

- Store composition: each feature's service opens its own storage (`Open`); see [Backend guardrails](../../.development/guardrails/backend/README.md)
- Chat store: [`backend/internal/modules/chat/storage/store.go`](../../backend/internal/modules/chat/storage/store.go)
- Project store: [`backend/internal/modules/project/storage/store.go`](../../backend/internal/modules/project/storage/store.go)
- Scheduled-task persistence and clock: [`applications/s/scheduled-tasks/backend/internal/tasks/`](https://github.com/futrx-com/remote-applications/tree/main/applications/s/scheduled-tasks/backend/internal/tasks/)
- Workspace context: [`frontend/src/modules/workspace/state/memory/WorkspaceContext.tsx`](../../frontend/src/modules/workspace/state/memory/WorkspaceContext.tsx)
- Workspace data hook: [`frontend/src/modules/workspace/hooks/useWorkspaceData.ts`](../../frontend/src/modules/workspace/hooks/useWorkspaceData.ts)
- Per-tab composer persistence: [`frontend/src/modules/chat/state/persistent/composerSessionStore.ts`](../../frontend/src/modules/chat/state/persistent/composerSessionStore.ts)
- Frontend build sync: [`frontend/src/modules/server/hooks/useFrontendBuildSync.ts`](../../frontend/src/modules/server/hooks/useFrontendBuildSync.ts), [`frontend/src/modules/server/services/frontendBuildReloadState.ts`](../../frontend/src/modules/server/services/frontendBuildReloadState.ts), [`frontend/src/modules/server/state/memory/frontendBuildStore.ts`](../../frontend/src/modules/server/state/memory/frontendBuildStore.ts), and the stamp plugin in [`frontend/vite.config.ts`](../../frontend/vite.config.ts)
- Scheduled-task UI: [`applications/s/scheduled-tasks/ui/`](https://github.com/futrx-com/remote-applications/tree/main/applications/s/scheduled-tasks/ui/)
