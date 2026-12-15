# Chat and agents

Open a project chat and choose an agent. Claude Code can compare three
suppliers and save a spreadsheet. Ask Codex to check the totals using the same
files. You can switch agents in the conversation, or open a second chat if
you want a separate discussion.

| What you want to keep | What to do |
| --- | --- |
| The conversation and files | Continue in the same project chat from any device. |
| The files, with a new conversation | Start another chat in the same project. Tell the agent which files to use. |
| An alternative draft based on earlier messages | Fork the conversation. Save drafts under different filenames because both branches share the workspace. |
| Different files, accounts or team access | Create a separate project. |
| A check that runs later | Set up [Scheduled Tasks](06-scheduled-tasks.md) and confirm its schedule. |

**Send a prompt before closing your browser.** A run the server has
accepted can continue. Unsent drafts and queued messages belong to the
current browser tab. They do not follow you to a second device.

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

Project chats use the project's workspace and permissions. A loose chat
has no project. All registered users can see it, and its agent runs as the
host service user, normally root. Keep team work inside projects. Restrict
server access to people you trust with the host.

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

Remote runs one prompt at a time in each chat. A second prompt in the same
tab waits for the current turn. Another device may receive a busy response.
Check the chat before resending. Even in separate chats, a shared provider
login can make runs wait for each other.

The backend tracks active runs in memory. A provider process can survive a
backend restart without Remote retaining the controls to cancel or reconnect
to it. Check existing output and running jobs before repeating work.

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

Remote calls the tool that runs an agent a **harness**. The chat picker
shows the options available to the current account and project. A model
provider can supply the model behind a harness. For example, an administrator
can connect a MiniMax key for use with Claude Code or Codex.

A run carries the prompt, working directory, previous session, selected
model, mode, reasoning effort and available tools. Each adapter translates
the request and converts replies into the chat's standard events. Some
agents report richer usage or tool details than others.

| Integration | How Remote receives results |
| --- | --- |
| Claude Code | Structured CLI messages, including its final result |
| Codex | App-server events |
| Kimi | Structured CLI messages |
| Antigravity | Tracked runs use structured input and a stream of JSON events. Legacy direct calls can use plain text. |
| Claude Code or Codex with another model provider | The same underlying harness, with a distinct identity and provider home |

The [built-in catalog](../../backend/internal/modules/harness/integration/builtin/builtin.go)
defines the available integrations and their order. Codex is the default.
A module can support the host, a project, or both. Project modules need a
[provisioning profile](03-projects-and-containers.md#container-launch-contents)
that describes installation, durable state and preparation. The catalog
validates profiles, authentication methods and session features at startup.
Adding a native integration requires a Remote release. A separate [app](05-workspace-tools.md)
can add a tool or skill to an existing agent.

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
and skill strategy. An adapter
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
invalidation. After a manual terminal login, select **Refresh models**. Remote cannot observe a sign-in completed outside its own login flow.

Connect Antigravity with a Google account in [Settings → Harnesses](02-auth-users-and-access.md#agent-provider-authentication). Each saved account can be used in a host or project chat, subject to permissions.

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

A skill supplies instructions for a task. Open the skill picker and select
the one to use with the next prompt. For example, the Browser app supplies
instructions for working in the project's shared browser. Check who can
access a signed-in session before opening an account there.

Remote checks the chat's location and your access before looking for skills.
Host chats use the host's folders. Project chats use the project's skill
folders, Remote's instructions and skills contributed by installed apps.
Changing agents can clear incompatible selections.

| Agent | How a selected skill is named |
| --- | --- |
| Claude Code and Antigravity | `/name` |
| Codex | `$name` |
| Kimi | `/skill:name` |

Claude Code and Codex use their usual forms when paired with other model
providers. A skill describes how to use a tool. An app still needs to be
installed and allowed to perform the requested action.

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

The Scheduled Tasks app stores the schedule and asks Remote to start a
normal turn in the original chat. The server checks the owner's access and
the chat's project. The run uses the chat's settings and produces the same
kind of updates as an interactive request. Check the [delivery rules](06-scheduled-tasks.md)
before scheduling work that changes external data.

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

## Prompt authors

Each new prompt and its persisted run events record the initiating Remote
account's email, and the chat shows that account name below the user message.
Email is Remote's current registered-user identifier; this does not introduce a
second username directory. The server takes it from the authenticated connection,
not from a client-supplied author field. An application-started prompt carries the recorded owner and application identity. Older scheduled events can retain a separate schedule marker.

Attribution stays with the event history across reloads, history reads and
forks, even if the user is removed later. Usage-ledger rebuilds recover it from
new completion events. Old prompts without author data show `Unknown user`;
Remote does not guess who wrote them. Attribution follows chat-history retention:
deleting a chat or rewinding away messages removes them from its visible history.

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
- Frontend chat hook: [`frontend/src/modules/chat/hooks/useChat.ts`](../../frontend/src/modules/chat/hooks/useChat.ts)
