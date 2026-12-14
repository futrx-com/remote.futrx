# Runtime and event parsing

This chapter follows one prompt from the chat WebSocket to a provider CLI and
back into Remote's persisted event stream. Provider packages own CLI syntax and
wire-protocol parsing. The service layer sees only the contracts in
[`internal/features/harness/service`](../../../backend/internal/features/harness/service/provider.go).

## End-to-end run path

```mermaid
sequenceDiagram
    actor Browser
    participant Socket as ChatSocket
    participant Hub as runservice.Hub
    participant Prompt as runservice.Service
    participant Runtime as module.Runtime
    participant Provider as harness.Provider
    participant Prep as execution.Preparer
    participant Cmd as features/harness/integration/runtime
    participant CLI as Provider CLI
    participant Store as Chat repository

    Browser->>Socket: {type: "prompt", text, clientId?}
    Socket->>Prompt: Start(StartInput)
    Prompt->>Hub: StartRun(chatID, cancel)
    Hub-->>Browser: transient sync running=true
    Prompt->>Store: load metadata and prior events
    Prompt->>Store: persist user event
    Prompt->>Runtime: Lookup(selected provider ID)
    Prompt->>Provider: Run(ctx, RunRequest, emit)
    opt Project chat
        Provider->>Prep: Prepare(project + selected features)
        Prep-->>Provider: container target + project secrets
        Provider->>Cmd: BuildContainerCommand
    end
    Provider->>CLI: execute host process or lxc exec
    CLI-->>Provider: provider-native output
    Provider-->>Prompt: normalized harness.Event values
    Prompt->>Store: update session metadata and persist ChatEvent
    Prompt-->>Browser: broadcast sequenced ChatEvent
    Prompt->>Hub: FinishRun(chatID, runID)
    Hub-->>Browser: transient sync running=false
```

The concrete entry points are:

1. [`ChatSocket.handle`](../../../backend/internal/features/chat/transport/socket.go)
   validates the chat and caller, subscribes to replay plus live events, and
   accepts `prompt` and `cancel` messages.
2. [`runservice.Service.Start`](../../../backend/internal/features/run/service/service.go)
   acquires the process-local, one-run-per-chat lock in
   [`runservice.Hub`](../../../backend/internal/features/run/service/hub.go). A racing
   start returns `ErrPromptAlreadyRunning`; `clientId` acknowledgements are
   connection-local and are not persisted.
3. [`runservice.Service.runPromptAs`](../../../backend/internal/features/run/service/service.go)
   resolves chat state, prepares a provider-neutral request, looks up the
   registered runtime, and calls `Provider.Run`.
4. The provider launches and parses its own CLI. It emits
   [`harness.Event`](../../../backend/internal/features/harness/service/provider.go) values without
   importing chat, transport, store, or frontend types.
5. [`emitAgentEvent`](../../../backend/internal/features/run/service/relay.go)
   persists session identity, projects recognized agent events into chat
   events, and sends them through the run hub. The hub appends them to the
   store before broadcasting them.

The run lock, subscriptions, and cancellation state are backend-memory state.
They disappear on restart, and Remote does not reattach to a provider process
that survives the backend.

## How `RunRequest` is built

[`harness.RunRequest`](../../../backend/internal/features/harness/service/provider.go) is the only run
input a provider receives.

| Field | Source and meaning |
| --- | --- |
| `Provider` | Normalized chat provider ID. Chat creation/update and the prompt boundary both enforce module membership and host/project scope. |
| `ConversationID` | Remote chat ID, used to correlate events and logs. It is not the provider-native session ID. |
| `Prompt` | Current prompt including provider-specific skill triggers; the adapter composes any shared history handoff. |
| `Cwd` | `/workspace` for project chats; otherwise the stored chat cwd, then host home as a fallback. |
| `Model` | Saved model ID. The adapter must validate or safely pass it as one process/protocol argument. |
| `Mode` | Provider-neutral `default` or `plan`; the adapter translates it to native flags or protocol settings. |
| `ResumeID` | Session ID stored for the selected provider, but only when the descriptor declares resume support. |
| `Fork` | Native fork requested at a retained checkpoint; allowed only when the descriptor declares fork support. |
| `NativeCheckpoint` | Adapter-owned exact cursor from a successful retained run, used with `Fork` and `ResumeID`. |
| `NativeConversationID` | Original conversation scope of the native account home; distinct from the current Remote chat ID after a fork. |
| `ProjectID` | Empty for a loose host chat; otherwise identifies the workspace container. |
| `Preferences` | Saved reasoning effort, service tier, approval policy, and sandbox policy. Adapters decide which supported values to forward. |
| `RuntimeEnv` | Short-lived backend-issued schedule API URL and grant. Invalid environment names are discarded and these values override same-named project secrets. |
| `InteractionResponses` | Run-scoped channel carrying explicit UI responses to provider-initiated requests. Providers without interactive protocols may ignore it. |

The SQLite run/session mapping identifies the missing branch-history range.
The selected harness adapter composes available shared records as historical
context alongside the current prompt. Fresh sessions receive the retained
prefix; resumed sessions receive the missing suffix. This is prompt context,
not insertion of arbitrary native historical turns. No shared layer summarizes
or silently truncates the history. The run and handoff input are persisted
before execution; native acceptance evidence and terminal status determine
whether the session bookmark can advance. See
[conversation storage](../conversation-storage.md).

Selected skills travel as `RunRequest.Skills`, by the name the CLI invokes
them by; the prompt is left alone. Each harness invokes them its CLI's way,
ahead of any history a handoff put in the prompt: the adapter bridge hands an
adapter's run its skills as `PartSkill` parts of the message
(`Message.Skills`), and Claude, Kimi, and Antigravity write them as their
CLIs document (see the adapter README's Skills section); Codex and the
`withcodex-*` harnesses mention them with `codex.PromptWithSkills`. A module whose strategy is
`none` gets none.

## Host and project execution

Every built-in provider has a provider-local command builder. A factory and
profile declare policy, but they do **not** automatically implement the
provider's native run command. A new adapter must translate `RunRequest`; for
project execution it receives the shared
[`harness.ProjectPreparer`](../../../backend/internal/features/harness/service/project.go) port
constructed by `module.Factory` through
[`harness/service/execution`](../../../backend/internal/features/harness/service/execution).

For a loose chat, built-ins execute the provider binary directly on the host
with the requested working directory and a filtered/augmented environment.

For a project chat, `execution.Preparer` owns this common workflow:

1. Resolve the project through [`harness.ProjectResolver`](../../../backend/internal/features/harness/service/project.go)
   and reject a missing container name.
2. Call `ProjectResolver.Start` even when stored state says `running`. This
   reconciles a container deleted or replaced outside the process.
3. Validate that [`provisioning.ContainerDependencies`](../../../backend/internal/features/harness/service/provisioning/container_dependencies.go)
   is either completely wired or completely zero. Production supplies the
   complete set.
4. Use the exact validated provider profile to ensure the CLI and, where
   supported, credentials. Publish shared instructions, the selected profile's
   non-secret runtime assets, and skill compatibility links; enable LXD boot autostart.
5. Load project secrets. Failure is currently best-effort and yields an empty
   secret list.

Before reconciliation the preparer emits `system/container_starting` only when
the stored project status is not running; it still calls `Start` on every
preparation. It emits `system/container_preparing` only when a nonzero set of
container ports enters the provisioning phase.

The preparer returns only the stable project/container target and secrets. The
adapter then calls
[`runtime.BuildContainerCommand`](../../../backend/internal/features/harness/integration/runtime/container_command.go)
to assemble `lxc exec`, normally from `/workspace`. Provider-owned fixed
environment entries come first, then project secrets, provider-forced entries,
and finally sorted backend runtime variables. Runtime keys mask same-named
secrets even when the runtime key is later discarded as invalid. The adapter
still owns its binary, arguments, stdin or positional prompt, and execution
protocol.

After a successful run, Claude, Codex, and Kimi make a best-effort credential
sync from the container. Its application-wide timeout currently defaults to
30 seconds through `config.HarnessOptions`. For Claude and Kimi, the adapter
bridge does it because their logins are `Refreshed`, one run at a time; a
Claude run on a saved account copies its isolated home's login back and
offers it to that account. Antigravity's login is not refreshed, so nothing
is copied back.

Factories express only real policy differences:

| Provider | Credentials | Skill-link failure | Browser assets | Browser MCP/core |
| --- | --- | --- | --- | --- |
| Claude | Seed `.credentials.json` and `.claude.json` from the host, also when the container starts, newer copy winning, after removing the old `claude-auth` device; a saved account's isolated home instead (built by the adapter bridge from `Credentials.Files`, `SeedOnLaunch`, and `LegacyDevices`) | Best effort | Not used | Not used |
| Codex | Reject host API-key auth, then seed | Fatal | Best effort | Required when Browser is enabled |
| Claude Code or Codex with another vendor's models (`withclaude-*`, `withcodex-*`) | No login files; the chat's saved API key reaches the run in a variable (`ANTHROPIC_AUTH_TOKEN` for `withclaude-*`, the vendor's key variable for `withcodex-*`) | Fatal for `withclaude-*`; best effort for `withcodex-*` | Not used | Not used |
| Kimi | Seed/synchronize its login folder, newer copy winning (built by the adapter bridge from `Credentials.Directory`) | Best effort | Best effort | Not used |
| Antigravity | Copy the host login file, host-authoritative, when there is one | Best effort | Not used | Not used |

Failures to list project secrets are currently ignored and the run continues
without them. Backend-issued runtime variables win over project secrets with
the same key. Codex additionally removes `OPENAI_API_KEY` and rejects a host
auth record explicitly marked as API-key authentication. It does not currently
pre-inspect a newer project-local auth record before launch. Its intended flow
is ChatGPT subscription authentication; see
[Authentication and access](04-authentication-and-access.md#current-provider-behavior)
for the current readiness-check limitation.

The provider-specific implementations are in:

- [`claude/adapter.go`](../../../backend/internal/features/harness/integration/claude/adapter.go) (`Launch`) and [`claude/command.go`](../../../backend/internal/features/harness/integration/claude/command.go)
- [`codex/adapter.go`](../../../backend/internal/features/harness/integration/codex/adapter.go) (`Launch`) and [`codex/configuration.go`](../../../backend/internal/features/harness/integration/codex/configuration.go)
- [`withclaude/adapter.go`](../../../backend/internal/features/harness/integration/withclaude/adapter.go) (`Launch`) and [`withcodex/adapter.go`](../../../backend/internal/features/harness/integration/withcodex/adapter.go) (`Launch`), with each vendor's endpoint and models in [`vendors/`](../../../backend/internal/features/harness/integration/vendors/)
- [`kimi/adapter.go`](../../../backend/internal/features/harness/integration/kimi/adapter.go) (`Launch`)
- [`antigravity/adapter.go`](../../../backend/internal/features/harness/integration/antigravity/adapter.go) (`Launch`)

The shared orchestration and command construction are in:

- [`harness/service/execution/preparer.go`](../../../backend/internal/features/harness/service/execution/preparer.go)
- [`features/harness/integration/runtime/container_command.go`](../../../backend/internal/features/harness/integration/runtime/container_command.go)

## Runtime and parser contracts

[`harness.Provider`](../../../backend/internal/features/harness/service/provider.go) deliberately has
only three responsibilities:

```go
type Provider interface {
    ID() ProviderID
    Capabilities(context.Context, CapabilityRequest) (Capabilities, error)
    Run(context.Context, RunRequest, func(Event)) error
}
```

`Parser(req)` is **not** part of `harness.Provider`. Structured-stream adapters
may implement [`harness.LineParser`](../../../backend/internal/features/harness/service/parser.go)
and use [`runtime.RunProcess`](../../../backend/internal/features/harness/integration/runtime/process.go),
but a provider may own a different protocol loop.

`RunProcess` scans non-empty stdout lines, logs and skips individual parse
errors, emits every parsed event, and stops accepting additional stderr lines
for its `ProcessError` capture after the buffer reaches 64 KiB. Its default
stdout line limit is 16 MiB and stderr line limit is 1 MiB. Cancellation is
treated as a normal stop and returns `nil`. If the parser emitted `run.failed`
and the process then exits non-zero, it returns `harness.ErrRunFailed`;
otherwise a non-zero exit is returned as a process error.

An adapter must ensure that a successful native run produces a normalized
`run.completed` event. The shared line runner does not synthesize one merely
because a process exits zero. An adapter that already emitted `run.failed`
should return an error wrapping `harness.ErrRunFailed`; this prevents the prompt
service from appending a second generic `<provider> exit` error.

## Normalized agent events

The provider boundary uses [`harness.Event`](../../../backend/internal/features/harness/service/provider.go).
The prompt projection currently recognizes the following types:

| Agent event | Persisted chat event | Required fields or behavior |
| --- | --- | --- |
| `session.updated` | `session` | Set `SessionID`; provider defaults to the selected provider when omitted. The ID is also saved in chat metadata. |
| `system` | `system` | Use `Subtype` and optional JSON `Data`; `Message` is not projected for system events. |
| `assistant.delta` | `assistant_text` | Put only newly produced text in `Text`. |
| `reasoning.delta` | `thinking` | Put only newly produced reasoning text in `Text`. |
| `tool.started` | `tool_use_start` | Set stable `ItemID`, `ToolName`, and JSON `Input`. |
| `tool.completed` | `tool_use_end` | Reuse `ItemID`; set `Output` and `IsError`. |
| `interaction.request` | `interaction_request` | Retain the original request ID, method, input, native IDs, and interaction kind until the UI or server resolves it. |
| `interaction.resolved` | `interaction_resolved` | Reuse the interaction ID and preserve resolution status without persisting secret response values. |
| `turn.status` or `run.interrupted` | `turn_status` | Preserve waiting/active/terminal status; interruption must not become successful completion. |
| `collaboration` | `collaboration` | Preserve provider-native subagent identity, state, and final messages. |
| `provider.native` | `provider_event` | Persist and render a generic fallback for valid provider activity without a typed projection. |
| `usage.updated` | `usage_update` | Publish the provider's latest normalized running usage. |
| `run.completed` | `complete` | Put normalized token data in `Usage` when the provider supplies it. |
| `run.failed` or `error` | `error` | Put safe user-facing text in `Message`. |

`run.started` exists in the agent enum but is not projected by
[`chatEventFromAgentEvent`](../../../backend/internal/features/run/service/agent_event.go),
so current adapters must not rely on it for user-visible state.
`harness.Event.Raw` remains diagnostic-only. A provider that needs native data to
survive persistence must put a bounded, safe payload and its correlation IDs
in `harness.Event.Native`.

## Background jobs

Adapters with `Turns.BackgroundJobs` use `EventJobStarted` and
`EventJobFinished` to hold the session across a foreground reply.
`adapter.Job.Event` attaches a replayable `system/background_task` snapshot.
The transcript retains the latest snapshot per job in each turn. The runner
emits `system/background_wait` when a turn ends with jobs open. Remote keeps
the run lock until the process exits, so another prompt waits in the existing
queue. A job that loses tracking has an unknown outcome even if its parent
turn succeeded.

The activity panel also shows foreground delegations from loaded turns.
They do not register background jobs or keep the run open. Tool calls use
`parentToolUseId` to identify their delegation. A launch result can provide
`agentId` to connect a Claude delegation to its job. When reading older
transcripts, the projection extracts these IDs from stored Claude messages
without sending their raw envelopes to the client. A Kimi launch receipt
links the job directly to its tool call. Codex exposes tools per child thread.

- Claude and paired Claude providers use `background_tasks_changed` for
  membership, excluding ambient watchers. Task notifications supply outcomes.
  A follow-up request can cancel the runner's normal exit grace period.
- Codex and paired Codex providers retain open command items with a process ID
  and active child turns. The runner polls terminal membership every two
  seconds during background work. Two complete snapshots missing an item
  resolve it as unknown. Servers without the list RPC rely on completion
  notifications. Subagents reuse the existing collaboration snapshots.
- Kimi print mode exposes launch receipts and sometimes subsequent task
  records. A resume hint alone cannot confirm the outcome.
- Antigravity headless tool steps provide no verified background lifecycle.

## Provider parsing behavior

### Claude

Claude runs on the adapter contract. Its
[`Adapter`](../../../backend/internal/features/harness/integration/claude/adapter.go)
launches `claude -p --output-format stream-json --include-partial-messages
--verbose` with `IS_SANDBOX=1`, writes the prompt on stdin, and closes it;
the bridge in
[`integration/runner`](../../../backend/internal/features/harness/integration/runner/bridge.go)
runs it. Project instructions are appended to the system prompt, in a
temporary file with `--append-system-prompt-file` when they are too large
for one argument or hold a NUL byte, and project runs turn off the system
prompt snapshot because project rules can change between turns.

Its [`protocol`](../../../backend/internal/features/harness/integration/claude/protocol.go)
maps:

- a changed `session_id` to the session, with the model the CLI names, so
  a chat that chose none learns its model;
- `rate_limit_event` lines to plan-limit readings, filed under the saved
  account the run used;
- `stream_event` text deltas to `assistant.delta`;
- assistant `thinking` and `tool_use` blocks to reasoning/tool-start events;
- user `tool_result` blocks to tool completion;
- `system` records to normalized system events;
- `result` to the turn's completion, with usage and Claude's own price, or
  to its failure when `is_error` is true, typed by the assistant message
  before it (`authentication_failed` is `ErrNotSignedIn`, `rate_limit`
  `ErrRateLimited`, `prompt_too_long` `ErrContextLimit`).

Successful completion also carries the last terminal main-thread assistant
UUID as `NativeCheckpoint`, and the last main-thread inference's size as its
context tokens. Subagent, tool-only, error and stream-envelope UUIDs are not
usable checkpoints. Native branch requests combine `--resume`,
`--fork-session` and `--resume-session-at=<UUID>` to preserve the source while
loading only the retained native prefix; such a request tracks input
acceptance, so a failure can tell whether the CLI took the input. Before
that, Claude's own "No message found with message.uuid of: <checkpoint>",
or an older CLI's unknown `--resume-session-at`, is
`ErrNativeCheckpointUnavailable`, and "No conversation found with session
ID: <id>" for the resumed session `ErrSessionNotFound`; a missing login
tells the user how to sign in.

A context export reads the source transcript through the `Machine`, up to
the checkpoint when set, without starting the CLI; a compaction runs
`/compact` in a fork of the session with a `PostCompact` hook writing a
receipt to a private folder, checks the fork's compact boundary and the
summary against the receipt, reports the compaction's usage and plan
limits, and deletes the fork. Claude Code 2.1.331 reports a compaction it
could not do in a status line (`compact_result: "failed"`), whose reason
the export returns.

Malformed top-level JSON is logged and skipped. Malformed nested messages
are ignored after any session event already derived from that line.

### Codex and `withcodex-*`: production app-server path

Codex and the `withcodex-*` harnesses run through their adapters on the
`runner` bridge: the bridge starts one fresh `codex app-server` process per
turn and drives it with
[`codex.NewProtocol`](../../../backend/internal/features/harness/integration/codex/protocol.go),
which does no I/O. A `withcodex-*` adapter adds the vendor's Responses
endpoint as a model provider, its key variable, a published model catalog of
the vendor's fixed models, and the vendor's `CODEX_HOME` under
`/root/.withcodex`, and picks the run's model among the vendor's before the
launch.
The process is ephemeral, while a persisted thread can still be resumed or
forked.

The normal JSON-RPC sequence is:

1. send `initialize` with Remote client information and experimental API
   support;
2. after its response, send `initialized` and `thread/start`, `thread/resume`,
   or `thread/fork`;
3. require a non-empty returned thread ID and model; for a checkpoint fork,
   verify its latest completed turn through `thread/turns/list` before input;
   emit `session.updated` for a new/different thread, then send `turn/start`;
4. retain the returned native turn ID, then select concurrently over App Server
   output, user interaction responses, and Remote cancellation;
5. consume notifications through `turn/completed`. On success, drain any
   outstanding background jobs before closing stdin and reporting completion.

[`appServerEventParser`](../../../backend/internal/features/harness/integration/codex/app_server_events.go)
maps agent/plan deltas, reasoning deltas, command execution, file changes, MCP
and dynamic tools, collaboration tools, web search, last-turn token usage, and
terminal turn state. It retains a versioned native envelope on typed events and
emits `provider.native` for unknown valid methods or item types. It tracks text
already emitted for each item so completed whole-text snapshots contribute
only the missing suffix.

[`appServerRequestHandler`](../../../backend/internal/features/harness/integration/codex/app_server_requests.go)
keeps every server-to-client request pending by its original string or numeric
JSON-RPC ID. The request is persisted and rendered as an interaction card.
The browser sends an explicit `interaction_response` WebSocket message, the
prompt service routes it to the active run, and the handler answers the same
App Server request. Remote does not infer a decision from Default or Plan mode.

Cancellation also remains inside the native lifecycle. The provider keeps the
process alive after the Remote context is cancelled, the harness sends
`turn/interrupt` once it knows both native IDs, and it waits for
`turn/completed(status=interrupted)`. Process termination is reserved for
protocol failure or interrupt timeout.

A failed `thread/resume` or `thread/fork` whose message contains `not found` or
`no rollout` becomes `harness.ErrSessionNotFound`. Unsupported or mismatched
native fork boundaries become `harness.ErrNativeCheckpointUnavailable` before
input starts. Other protocol errors are
wrapped in `runtime.ProcessError` with captured stderr.

See [Codex App Server architecture](08-codex-app-server-architecture.md) for
the complete component, interaction, persistence, cancellation, subagent, and
capability-discovery flows.

### Kimi

Kimi runs on the adapter contract too. Its
[`Adapter`](../../../backend/internal/features/harness/integration/kimi/adapter.go)
launches `kimi -p <prompt> --output-format stream-json`, with `--model`, and
`--session` to resume or `--agent-file` with Remote's project agent on a new
project session. A prompt over 120 KiB goes on stdin instead: the launch
spec's `Program` is `sh`, which runs kimi's Node entry with a module that puts
the prompt back in its arguments, since the pinned CLI reads `-p` only from
`process.argv`.

The [`protocol`](../../../backend/internal/features/harness/integration/kimi/protocol.go)
maps Kimi's OpenAI-chat-shaped JSONL: assistant content and tool calls, tool
results, and the final `role=meta,type=session.resume_hint` record, which
supplies a changed session ID, input acceptance when tracked, and the turn's
completion; the CLI prints no separate completion, reasoning, or usage line
(2.7.3 starts with a `system.version` meta line, which carries nothing). The
run completes only when kimi also exits cleanly. Failures are classified from
kimi's first `error: ` line on stderr, past the warnings Node prints before it
(2.10.0 warns that SQLite is experimental): a full context window is
`ErrContextLimit`, "No model configured" (no login) or Kimi's login and
provider-authentication errors `ErrNotSignedIn`, `Session "<id>" not found.`
before the turn started `ErrSessionNotFound`, so Remote starts a fresh
session, and a provider rate limit `ErrRateLimited`. 2.10.0's
`<code>: <message>` form maps by code: `context.overflow`, `provider.rate_limit`,
and `provider.auth_error` with HTTP 401 as above, and any other code is
`ErrReported`. Each failure shows kimi's own message.

When a provider refuses a turn, 2.10.0 prints only `Prompt turn ended with
reason: failed` and keeps the error in the session's wire record. The adapter
is then a `FailureReader`: through the run's `Machine` it lists the sessions in
the run's folder (`kimi session list --json`), takes the one the run resumed or
else the most recently updated one whose last turn failed, and maps the error
of the last `turn.ended` record in its `agents/main/wire.jsonl` by code. An
account whose plan has no Kimi Code gets HTTP 403 `provider.auth_error`, so
the chat shows Kimi's "Your current subscription does not have access to Kimi
Code" message rather than asking to sign in again.

A context export forks and, unless it only reads, compacts the session over
`kimi acp`, through the `Machine`: the ACP client writes its requests between
lines (`adapter.Pusher`), waits for the fork's journal to record the
compaction (woken by Kimi's "Compaction completed." notice), reads the
fork's model view from `kimi vis` with a one-time token through
`Machine.Fetch`, inlines the session's media blobs, and deletes the fork.
`kimi vis` serves every session of the home it is given, so it runs with
`KIMI_CODE_HOME` set to a private folder holding only a link to the fork
(`Machine.PrivateDir` and `Machine.Link`): its token reaches no other
session, and removing the folder removes the link, never the session.
Because Kimi forks only a session's current end, forked chats start fresh.

### Antigravity

Antigravity is the first harness on the adapter contract
([`service/adapter`](../../../backend/internal/features/harness/service/adapter/README.md)).
Its [`Adapter`](../../../backend/internal/features/harness/integration/antigravity/adapter.go)
describes `agy` and translates; the bridge in
[`integration/runner`](../../../backend/internal/features/harness/integration/runner/bridge.go)
runs it: access, project preparation, the process, and the run's lifecycle.

Every run uses `--input-format stream-json --output-format stream-json`
(never `-p`, which asks for an interactive login when signed out). The
[`protocol`](../../../backend/internal/features/harness/integration/antigravity/protocol.go)
writes the user event on stdin and closes it to run one turn. The native
`init` event and each step supply the conversation ID, a completed
`user_input` step is acceptance evidence when the request tracks it, and step
updates become tool calls/results and assistant text with their native
payloads kept. The terminal result supplies completion, cancellation, or the
error; a sign-in error (`authentication failed or timed out`) becomes
`ErrNotSignedIn` and a full context window `ErrContextLimit`, and the CLI's own
words become the run's failure message. Quota fields are not reported as turn
usage.

Antigravity and Kimi both clear resume state for requested forks because they
do not declare native fork support; the adapter bridge does it for them.
Claude declares forks, also at a checkpoint, and runs them natively.

## Sessions, forks, and recovery

SQLite `chats.sessions_json` stores native identity and history boundaries for a
branch/provider/account. Hidden `system/native_checkpoint` events retain safe
native cursors for branch continuation. `Meta.Sessions` and its four named
session fields
remain compatibility metadata for older records and clients, not proof of
successful history delivery. A new provider needs no new storage field. See
[`chat.Meta.NormalizeSessions`](../../../backend/internal/features/chat/chat.go)
and [`sqlitechat` sessions](../../../backend/internal/stores/sqlitechat/handoffs.go).

The module descriptor controls orchestration:

- without `Resume`, the prompt service never passes the saved ID;
- `Fork` is invalid unless `Resume` is also true;
- Remote branch forks and rewinds select the latest successful checkpoint for
  the chosen provider/account within retained history, create a native fork
  at its exact boundary, and transfer only the retained suffix after it;
- without a supported safe checkpoint, they start fresh with retained history;
- a `session.updated` event clears `ForkPending` and may populate an empty chat
  model from the provider's reported model.

An adapter may return `harness.ErrSessionNotFound` or
`harness.ErrNativeCheckpointUnavailable` before the current input is accepted
or executed. When it does so during a resume, the prompt service clears only that provider's saved session, clears
the pending fork, persists a `system/session_recovered` event, rebuilds a
retained shared history, and retries the turn once without `ResumeID` or native
fork arguments. It preserves the pre-prompt cutoff so the current prompt is
not duplicated. Source native sessions and workspace files stay intact.

## Failure and cancellation rules

- The WebSocket `cancel` path calls the run's context cancellation. Providers
  must launch children with that context; the in-memory run lock is released
  when the run goroutine returns.
- A cancellation is not persisted as an error by the shared process runner.
- Parser errors for individual structured lines are logged and skipped so one
  malformed provider message does not discard the rest of the turn.
- If a provider returns an error other than `harness.ErrRunFailed`, the prompt
  service persists `<provider> exit: <error>`.
- A provider-emitted `run.failed`/`error` is already persisted through the
  normal event projection. Return `harness.ErrRunFailed` to avoid duplicating it.
- `run.completed` and provider error events are persisted. Run-hub `sync`
  state and prompt accepted/rejected acknowledgements are transient.

## Tests to add for a run adapter

In the concrete provider package, pin the behavior the adapter owns:

- exact Default and Plan command/protocol translation;
- model, effort, service-tier, resume, fork, and schedule behavior the
  descriptor claims;
- provider preparation-policy declarations;
- provider-native host/project arguments and environment entries;
- session discovery and `ErrSessionNotFound` mapping;
- text/reasoning deltas, tool start/end correlation, completion with usage, and
  failure parsing;
- malformed/unknown native records and cancellation;
- compile-time `var _ harness.Provider = (*Provider)(nil)` in `factory.go`.

Keep shared workflow tests in their owning packages: project reconciliation,
provisioning order, error text, and best-effort branches belong under
`internal/features/harness/service/execution`; common container command and environment
precedence belong under `internal/features/harness/integration/runtime`; factory projection and
validation belong under `internal/features/harness/service/module`.

Run focused tests first, then from `backend/` run:

```bash
go test ./internal/features/harness/integration/<id> ./internal/features/harness/integration/runtime ./internal/features/harness/service/execution ./internal/features/harness/service/module ./internal/features/harness/tests ./internal/features/run/...
go test -race ./internal/features/harness/integration/<id> ./internal/features/harness/integration/runtime ./internal/features/harness/service/execution ./internal/features/run/...
go test ./...
go vet ./...
```
