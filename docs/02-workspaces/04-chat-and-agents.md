# Chat and agents

A chat stores conversation metadata and an ordered event log. A prompt run selects one provider, starts or resumes its CLI, normalizes the provider output, persists events, and broadcasts them to connected clients.

## Chat lifecycle

```mermaid
stateDiagram-v2
    [*] --> New: create chat
    New --> Ready: metadata and event log exist
    Ready --> Running: send prompt
    Running --> Ready: complete or error, then sync unlocked
    Running --> Ready: cancel
    Ready --> Rewound: select branch before chosen prompt
    Rewound --> Ready: native fork or retained-history fallback on next prompt
    Ready --> Forked: create branch sharing history
    Forked --> Ready: native fork or retained-history fallback on next prompt
    Ready --> [*]: delete chat
```

Chats may belong to a project or be loose. Project chats inherit the project workspace directory and access rules. A loose chat is visible to every registered user and cannot use the project terminal, preview, or project-specific features. Its approval-free provider CLI currently runs directly as the backend's host service user—root in the production unit—with the host environment and filesystem rather than a project container. Loose chats are therefore outside the project-isolation contract.

## Prompt execution

```mermaid
sequenceDiagram
    actor User
    participant UI as Chat UI
    participant WS as Chat WebSocket
    participant Hub as Run hub
    participant Prompt as Prompt service
    participant Provider as Agent provider
    participant CLI as Claude, Codex, Kimi, or Antigravity CLI
    participant Store as Chat store

    User->>UI: Send prompt
    UI->>WS: {type: prompt, text, optional clientId}
    WS->>Prompt: Start prompt
    Prompt->>Hub: Acquire one-run-per-chat lock
    Hub-->>WS: Broadcast sync running=true
    WS-->>UI: sync running=true
    Prompt->>Store: Load metadata and prior events
    Prompt->>Hub: Emit user event
    Hub->>Store: Append user event
    Hub-->>WS: Broadcast user event
    WS-->>UI: Render user event
    Prompt->>Prompt: Apply mode, history, and selected skills
    Prompt->>Provider: Provider-neutral run request
    Provider->>CLI: Launch in selected host cwd or project /workspace
    CLI-->>Provider: Provider-native stream/protocol
    Provider-->>Prompt: Normalized agent events
    Prompt->>Hub: Emit normalized chat events
    Hub->>Store: Persist events with sequence numbers
    Hub-->>WS: Broadcast persisted events
    WS-->>UI: Render text, reasoning, tools, session, usage
    Prompt->>Hub: Finish run
    Hub-->>WS: Broadcast sync running=false
    WS-->>UI: sync running=false
```

Only one prompt may run in a chat while the current backend process owns its in-memory lock. A second send is queued in the browser until the run unlocks, or rejected by the server if another client races it. Provider children may survive a backend restart while that lock and cancellation state do not, so the control plane does not yet reattach to an orphaned run.

## Provider abstraction

```mermaid
flowchart LR
    Request["Provider-neutral run request"] --> Runtime["module.Runtime"]
    Runtime --> Provider["Selected internal/modules/harness/integration adapter"]
    Provider -->|project chat| Prep["Factory-owned ProjectPreparer"]
    Prep -->|prepared target + secrets| Provider
    Provider -->|project chat| Cmd["runtime.BuildContainerCommand"]
    Provider -->|loose chat| HostCmd["Provider-native host command/protocol"]
    Cmd --> ContainerCmd["Provider-native container command/protocol"]
    HostCmd --> CLI["Claude, Codex, Kimi, or agy CLI"]
    ContainerCmd --> CLI
    CLI --> Provider
    Provider --> Normalize["Normalized agent events"]
    Normalize --> ChatEvents["Persisted chat event stream"]
```

The run request contains the prompt, working directory, model, mode, prior
provider session ID, fork flag, project ID, reasoning effort, service tier,
browser and scheduled-tool enablement, and short-lived backend runtime
environment.

The compiled-in integrations are composed through validated provider-owned
factories. Each `backend/internal/modules/harness/integration/<id>/factory.go` attaches
the provider's provisioning `Profile()` separately from its public descriptor
and declares the provider-neutral extension contract: stable ID and label,
default-provider flag, host/project execution scopes, authentication
mode/instructions and access-gate policy, resume/fork support, skill strategy,
browser and scheduled-tool support, legacy skill roots, and the few
project-preparation differences it needs.

`Catalog.Build` receives application-facing `BuildDependencies` containing the
project resolver, full container ports, and global credential-sync timeout.
For every project-scoped module, `module.Factory` constructs the shared
`ProjectPreparer` from the exact validated profile and its
`ProjectPreparationPolicy`. It then invokes the provider build callback with
only that preparer, the optional post-run `CredentialCollector`, the sync
timeout, and an independent validated profile clone. Those callback
dependencies do not expose project-service models or the full container port
set. Current adapters use the shared preparer; direct project-service imports
or copied CLI/workspace/browser/lifecycle orchestration would violate the
integration contract. The callback creates the runtime provider and optional
auth binding; mutable runtime and auth state is fresh for every catalog build.

`AuthNone` modules omit the binding; all other modes require one. Startup
validation rejects inconsistent IDs, auth bindings, multiple defaults, project
modules without profiles, invalid preparation policy, fork without resume,
external-auth gate providers, and duplicate or overlapping persistent mounts.
Registration order is explicit in `builtin.CLIs` (`internal/modules/harness/integration/builtin`) and is preserved
in provisioning, runtime, authentication, and capability views.
`Catalog.Build` exposes those live views through one `module.Runtime`; adding
an integration does not depend on package `init` hooks. Every registered
function satisfies `module.FactoryBuilder` at compile time.
Authenticated service startup also requires at least one managed or no-auth
module marked as an access-gate provider, so onboarding cannot deadlock behind
a catalog that has no observable way to become ready.
For a project-capable agent, the profile is the concrete container contract:
CLI binary, strict semver pin, version-command arguments, install/repair
policy, credential synchronization, persistent directories,
shared instruction destination, workspace-skill compatibility links, and any
non-secret runtime assets or browser MCP templates. The built-ins define their module and provisioning
policy in protected provider-local `factory*.go`, `profile*.go`, `install*.go`,
`provisioning*.go`, `constants.go`, and `assets/` paths under
`internal/modules/harness/integration`.
Changes there require a minor/major full-infrastructure release.

Execution scope is enforced at the service boundary. `host` permits loose-chat
execution and host capability discovery; `project` permits project chats,
project skills, and container provisioning. Project-capable modules must have
a profile. A host-only module may include a profile when it runs a local CLI,
or omit one when it calls a remote integration. Codex is the current explicit
built-in default; if no default is declared, the catalog chooses the first
compatible module in stable registration order.

Each provider has its own command builder and parser. Claude, Codex,
and Kimi produce structured streams. Claude Code and Codex with other
providers' models, such as MiniMax (Claude) and MiniMax (Codex), share Claude's
stream-json and Codex's app-server transport while retaining their own
provider identity and isolated home.
Tracked Antigravity runs send structured input through stdin and consume
newline-delimited JSON events. Its init event supplies the native conversation
ID, and a completed `user_input` step acknowledges input acceptance. Legacy
direct calls retain plain-text output and brain-directory ID discovery. The shared
layer sees whichever normalized session, text, reasoning, tool, completion,
usage, and error events that provider can supply.

## Modes

Remote does not define workflow prompts. The mode selector contains the
provider-native modes reported by the selected provider adapter. Codex, Kimi,
and Antigravity derive availability from CLI output; Claude and Claude Code or
Codex with other providers' models declare their known native Default and
Plan modes:

| Mode | Behavior |
| --- | --- |
| Default | Use the provider's normal agent behavior |
| Plan | Use the provider's native planning mode; shown when the adapter reports it |

The selector is hidden when Default is the provider's only available mode.
Codex modes, also with other providers' models, are sent through app-server
collaboration modes. Claude, also with other providers' models, and
Antigravity receive their native Plan CLI flag. Kimi currently advertises Plan
from CLI help, but the currently pinned Kimi CLI rejects `--plan` together with
the prompt mode Remote requires; Kimi runs must use Default until that
integration is changed.

Model, reasoning, and speed controls are stored per chat. The user's last
selection also becomes the default for new chats. Codex forwards service tiers
through app-server; Claude Fast mode is applied per run through CLI settings
for Auto and Opus selections.

## Capability discovery

`GET /api/agent-capabilities` returns one provider-neutral catalog built from
the registered backend agents. With `projectId=<id>`, the request is authorized
against that project and probes the CLIs inside its current container through
`lxc exec`; without `projectId`, it probes the host CLIs for a loose chat.
Adding `refresh=1` requests fresh discovery for that scope. Discovery does not
start a stopped or missing project container; start the project before probing
it or the provider adapters will return degraded results.

On a cache miss, the backend probes all registered providers compatible with
the selected host/project execution scope concurrently and
preserves registry order in the response. One global
`AGENT_CAPABILITY_TIMEOUT` bounds each provider's complete discovery operation
(30 seconds by default; `0` disables the deadline). Each adapter normalizes
the CLI-specific output into models, per-model reasoning
efforts, service tiers, and provider-native modes. A failed probe can return a
conservative fallback. A partial probe preserves usable live data when possible
and attaches a concise `warning`; provider failures do not make the whole
catalog request fail.

Each provider owns its catalog adapter because the CLIs expose different
surfaces and a provider may instead declare a stable catalog. The table
describes each primary source; failures can produce a smaller fallback catalog
or partially resolved labels and controls.

| Provider | Discovery source |
| --- | --- |
| Codex | Every page of app-server `model/list` plus `collaborationMode/list`, with `codex debug models` as a structured fallback |
| Claude Code or Codex with other providers' models | A fixed model list per provider from Remote's vendor catalog, such as `MiniMax-M4`, `MiniMax-M3.1-Flash`, and `MiniMax-M3` for MiniMax; Codex also receives it as a published model catalog at launch |
| Claude | The `/model` selection list, with each alias resolved through the CLI to a versioned label; `/effort` is queried in parallel, with `--help` as its fallback; native Default/Plan and eligible Auto/Opus Fast controls are declared by the adapter |
| Kimi | Configured aliases, display/provider models, and effort metadata from `kimi provider list --json`; the plain listing supplies the active default and CLI help supplies the Plan-mode hint |
| Antigravity | Display names from `agy models`; effort and mode choices from `agy --help` |

The normalized model record owns its reasoning-effort and service-tier lists,
so the frontend can update dependent selectors when a model changes without a
compiled model catalog. Mode discovery is reduced to Default plus a native
Plan mode when the provider adapter reports one; Remote does not add mode
prompts.
Provider-required aliases remain model IDs, while the user-facing labels carry
the resolved version and variant. This is particularly important for dynamic
Claude aliases and Antigravity's parenthesized thinking variants.

Each provider result also carries descriptor metadata: the module default flag,
execution scopes,
authentication mode and optional instructions, session resume/fork support,
skill strategy, browser-tool support, and scheduled-tool support. An adapter
can provide a structured `unavailableReason` for a provider that is installed
but cannot currently run; this is separate from partial-discovery warnings.
The catalog uses the registered provider's ID and the descriptor's label as
authoritative rather than trusting CLI output for identity.

Discovery and launch support are not identical for every provider. Kimi's
per-model effort metadata is returned to the frontend, but the current Kimi run
adapter does not forward a selected Thinking value. It relies on the chosen
Kimi model/configuration default. Its advertised Plan choice is also
incompatible with Remote's required prompt mode in the currently pinned Kimi
CLI, as noted above.

### Capability cache and refresh

The authoritative cache lives only in the backend process and is keyed by the
execution environment:

- `host` for loose-chat discovery;
- `project:<project-id>:<container-name>` for project discovery.

A catalog in which every provider is live and warning-free is cached for 24
hours. If any provider uses fallback data or carries a warning, the entire
scope is cached for 2 hours so Remote retries sooner. Expired entries are
removed lazily on the next request. Concurrent discovery requests for one
scope share the same in-flight work, and stored/returned results are cloned so
callers cannot mutate the shared entry.

There is no persistent cache and no separate cache-delete endpoint. A backend
restart or deployment clears every entry. `refresh=1` bypasses a completed
entry; if discovery for the same scope is already running, the request joins
that flight, whose result replaces the entry.
Changing a CLI version, CLI configuration, or account entitlement does not by
itself notify the backend cache.

The frontend separately retains the last response in page memory, keyed by
normalized user plus host/project scope. It always consults the backend when a
scope mounts, keeps the previous response visible during a request, and
coalesces duplicate requests in that page. This browser state does not set the
catalog TTL and disappears on reload.

The composer **Refresh models** action uses `refresh=1`. A managed provider's
authenticated flag changing, or a login reaching completed with a new start
revision, requests a refresh for the scopes currently open in that browser;
intermediate login-status changes do not. Using the sidebar's project **Start**
action requests one for that project. The Project workspaces Start/Restart
actions do not invalidate this cache. The project probe still sees the
credentials and configuration currently present inside the container;
credential propagation performed later during a run has no follow-up
invalidation. A login performed manually in a project terminal, including
Antigravity login, is not observable by the frontend; use **Refresh models**
afterward.

For loose chats, the Antigravity adapter probes host `agy` state. Remote has no
host Antigravity sign-in UI, and a loose chat has no project Terminal, so the
supported interactive sign-in flow is a project chat. An operator can prepare
host `agy` outside Remote, but that is host-level execution outside the
project-local authentication and isolation workflow.

## Event model

```mermaid
flowchart TD
    Provider["Provider output"] --> Parser["Provider parser"]
    Parser --> Session["session"]
    Parser --> Text["assistant_text"]
    Parser --> Thinking["thinking"]
    Parser --> ToolStart["tool_use_start"]
    Parser --> ToolEnd["tool_use_end"]
    Parser --> System["system"]
    Parser --> Complete["complete with usage"]
    Parser --> Error["error"]
    User["Submitted prompt"] --> UserEvent["user"]
    Hub["Run lock"] --> Sync["transient sync"]
```

Persisted events receive a monotonic `seq`. On reconnect, the UI sends its last sequence so the server can replay only missed events. A transient `sync` event communicates the current run lock without entering history.

The UI groups text, reasoning, and tool events into readable assistant messages. Consecutive reasoning deltas become one live-updating disclosure that is collapsed by default and remains expandable while the run streams. Known read, write, edit, search, shell, and question tools receive specialized renderers; unknown tools use a generic view.

The thread also provides Markdown and syntax-highlighted code, grouped tool calls, expandable reasoning blocks, token-usage totals, a working indicator, older-history loading, jump-to-latest behavior, and an error block. An `AskUserQuestion` tool call becomes a paged answer form whose submitted answer is sent as the next prompt.

Tracked Antigravity runs use the CLI's stdin/stream-JSON interface and expose
session identity, text, tool calls/results and completion/error state. Native
quota fields are not treated as per-turn token usage.

## Skills

```mermaid
flowchart LR
    Picker["Skill picker"] --> Catalog["Host and project skill catalog"]
    Catalog --> Selected["Selected skill refs in chat metadata"]
    Selected --> Trigger["Provider-specific prompt trigger"]
    Trigger --> Claude["Claude: /skill-name"]
    Trigger --> Codex["Codex: $skill-name instruction"]
    Trigger --> Other["Kimi/Antigravity: SKILL.md instruction paths"]
    Selected --> Browser{"browser selected?"}
    Browser -->|"Yes"| MCP["Enable browser MCP and activity keepalive"]
```

The catalog reads the skill folders the chat's agent reads, as its harness
declares them, after checking execution scope and project access: on the
server for a host chat, and in the project, with Remote's own skills, for a
project chat. Provider changes clear incompatible selected skills. Each
harness invokes the selected skills as its CLI documents: Claude starts the
message with `/name`, Kimi names each as `/skill:name`, Antigravity starts
the message with `/name` for each, and Codex mentions each as
`$name`; Claude Code and Codex with other providers' models do as Claude and
Codex do. The
**Scheduled Tasks** skill also receives a scoped schedule capability. Browser
MCP preparation is a separate feature flag and is currently declared only by
Claude and Codex.

## Conversation controls

| Control | Behavior |
| --- | --- |
| Rename | The API can patch the chat title; the current UI has no manual rename control |
| Read/unread | Updates `lastReadAt` for sidebar indicators |
| Cancel | Cancels the active provider context and releases the run lock |
| Queue | Per-tab `sessionStorage` queue sends prompts one at a time after each run unlocks and removes one only after server acceptance |
| Fork | Creates a branch sharing retained history; next run prefers a native fork at a retained checkpoint |
| Rewind | Creates a branch retaining events before the selected point; unavailable while running |
| Delete | Cancels an active run, then removes chat metadata and history |
| Load older | Assembles older SQLite events into prompt turns, subject to turn and byte budgets |

Draft text and queued prompts are mirrored into per-tab `sessionStorage` by
chat ID. They survive switching chats, navigation, and reloads in the same tab,
but are not server-authoritative and do not cross tabs, browsers, devices, or
users. A background chat's queue waits until that chat is active again.

Live replay remains event-based and sequence-addressed. Historical reads use
indexed grouping fields on the saved events: new runs carry a durable `turnId`,
and legacy histories fall back to `user` event boundaries. Pages are assembled
on request, with adjacent assistant/reasoning deltas coalesced before sending.
The byte budget can end a page between display items within a large turn.

## Scheduled turns

The host scheduler starts a due task through the same prompt service and run
hub used by an interactive WebSocket prompt. It persists the scheduled
envelope as a user event, resumes the chat's selected provider session, and
broadcasts ordinary chat events.

Interactive project turns receive a short-lived `manage` capability when the
Scheduled Tasks application is installed and running. Select the
`scheduled-tasks` skill to include its instructions. Scheduled turns receive a
narrower `complete-self` capability tied to one task and run. Newly created tasks
are active immediately. See
[Scheduled tasks](06-scheduled-tasks.md).

## Harness switching, rewind, and native continuation

SQLite tracks history delivery for each branch, provider/account and native
session. Returning to a synchronized session supplies the intervening history
with the next prompt. A fresh session receives the retained branch history.
Each harness adapter formats this as explicitly historical context, including
available user/assistant messages and exposed tool records; it does not import
those records as native past turns or replay old tool calls.

Rewind and fork create new branches and clear current mappings. Their next run
prefers the selected harness/account's latest successful checkpoint within the
retained history. The adapter creates a native fork at that boundary, preserving
the source session, and Remote supplies only the retained suffix after it.
Claude uses an assistant UUID; Codex uses a verified completed turn. Claude
Code and Codex with other providers' models fork the same way.
Missing or unsupported checkpoints use a fresh session with retained history.
Workspace files and earlier tool effects are unchanged.

Failed, interrupted or unconfirmed runs leave their native mapping uncertain;
the next attempt starts fresh. There is no silent
24 KB history truncation. Very large histories can still exceed a harness's
input limit, which is reported as a failure. Harnesses retain ownership of
their compaction and native session state.

Migration assumes the last selected harness already owns the imported prefix
and records `legacy_assumed`. It does not repair earlier mixed-provider gaps.
See [conversation storage](../dev/conversation-storage.md).

## Code map

- Chat service: [`backend/internal/modules/chat/service/service.go`](../../backend/internal/modules/chat/service/service.go)
- Run service: [`backend/internal/modules/run/service/service.go`](../../backend/internal/modules/run/service/service.go)
- Run hub: [`backend/internal/modules/run/service/hub.go`](../../backend/internal/modules/run/service/hub.go)
- Harness runtime contracts: [`backend/internal/modules/harness/service/provider.go`](../../backend/internal/modules/harness/service/provider.go)
- Harness module contract and runtime: [`backend/internal/modules/harness/service/module/`](../../backend/internal/modules/harness/service/module/)
- Harness authentication: [`backend/internal/modules/harness/service/auth/`](../../backend/internal/modules/harness/service/auth/)
- Harness registration: [`backend/internal/modules/harness/integration/builtin/builtin.go`](../../backend/internal/modules/harness/integration/builtin/builtin.go)
- Provider-owned adapters and factories: [`backend/internal/modules/harness/integration/`](../../backend/internal/modules/harness/integration/)
- Project-run preparation: [`backend/internal/modules/harness/service/execution/`](../../backend/internal/modules/harness/service/execution/)
- Capability catalog: [`backend/internal/modules/harness/service/capability/`](../../backend/internal/modules/harness/service/capability/)
- Frontend chat hook: [`frontend/src/modules/chat/hooks/useChat.web.ts`](../../frontend/src/modules/chat/hooks/useChat.web.ts)

### Prompt authors

Each new prompt and its persisted run events record the initiating Remote
account's email, and the chat shows that account name below the user message.
Email is Remote's current registered-user identifier; this does not introduce a
second username directory. The server takes it from the authenticated connection,
not from a client-supplied author field. Scheduled prompts record the task owner's
stored email and retain their scheduled-task marker.

Attribution stays with the event history across reloads, history reads and
forks, even if the user is removed later. Usage-ledger rebuilds recover it from
new completion events. Old prompts without author data show `Unknown user`;
Remote does not guess who wrote them. Attribution follows chat-history retention:
deleting a chat or rewinding away messages removes them from its visible history.
