# Codex App Server architecture

Remote integrates Codex through the official
[`codex app-server` JSON-RPC interface](https://developers.openai.com/codex/app-server/).
Codex owns the agent harness, native thread and turn state, tool execution, and
subagent orchestration. Remote is the UI client: it starts the process,
transports protocol messages, retains native identity and payloads, projects
known activity into chat concepts, and sends explicit user decisions back to
the original server request.

This chapter describes the production path. Codex is an adapter on the
harness adapter contract
([`service/adapter`](../../../backend/internal/features/harness/service/adapter/README.md)),
run through the `runner` bridge: the bridge owns processes, logins, saved
accounts, and containers, and the adapter only describes Codex and translates
its protocol. The `withcodex-*` adapters, one per vendor such as
`withcodex-minimax` ("MiniMax (Codex)"), run the same protocol with the
vendor's Responses endpoint and keys.

## Components and ownership

```mermaid
flowchart LR
    Browser["Chat composer and transcript"]
    Socket["ChatSocket<br/>WebSocket boundary"]
    Prompt["runservice.Service<br/>run and interaction routing"]
    Hub["runservice.Hub<br/>persist, sequence, broadcast"]
    Provider["runner bridge + codex.Adapter<br/>login, preparation, Session"]
    Harness["codex.NewProtocol<br/>JSON-RPC state machine, no I/O"]
    AppServer["codex app-server<br/>authoritative agent harness"]
    Store["Chat repository<br/>event log"]

    Browser -->|prompt, cancel| Socket
    Socket --> Prompt
    Prompt --> Provider
    Provider --> Harness
    Harness <-->|JSON-RPC over stdin/stdout| AppServer

    Harness -->|harness.Event| Prompt
    Prompt -->|ChatEvent| Hub
    Hub --> Store
    Hub -->|sequenced live event| Socket
    Socket --> Browser

    Browser -.->|interaction_response| Socket
    Socket -.-> Prompt
    Prompt -.->|run-scoped response channel| Harness
```

| Component | Owns | Must not own |
| --- | --- | --- |
| Codex App Server | Native threads, turns, tools, approvals, questions, subagents, and terminal status | Remote chat persistence or UI rendering |
| [`codex.Adapter`](../../../backend/internal/features/harness/integration/codex/adapter.go) | Codex's manifest (identity, device-code sign-in, saved accounts, home, skills, features), launch arguments, login check that refuses API keys, capabilities, plan limits, account descriptions, and handoff exports | Processes, files outside a `Machine`, or frontend state |
| [`runner` bridge](../../../backend/internal/features/harness/integration/runner) | The login a turn runs on, host or project preparation, the process and its `Session`, the `Lifecycle`, interaction answers, interrupting a stopped turn, and credential copy-back | Codex's JSON-RPC rules |
| [`codex` app-server protocol](../../../backend/internal/features/harness/integration/codex/protocol.go) | JSON-RPC framing, run state, pending requests, native interruption, event parsing (`NewProtocol`), the app server's queries (`Exchange`), and handoff exports (`Export`) | User policy decisions, processes, or chat storage |
| [`runservice.Service`](../../../backend/internal/features/run/service/service.go) | One active run per chat, `RunRequest` construction, run-scoped interaction routing, and agent-to-chat projection | Provider-native JSON-RPC rules |
| [`runservice.Hub`](../../../backend/internal/features/run/service/hub.go) | Append-before-broadcast ordering, event sequence numbers, subscriptions, and cancellation handle | Provider protocol state |
| Browser chat state | Rendering known parts, generic fallbacks, and collecting explicit user decisions | Inventing provider responses or native IDs |

The app-server protocol in the `codex` package is shared by Codex and the
`withcodex-*` harnesses because they all speak the Codex App Server protocol. Each provider still owns its provider ID, label,
credentials, endpoint configuration, model catalog, and `CODEX_HOME`. Shared
harness code must therefore emit `RunRequest.Provider`, not a hard-coded Codex
identity.

## Starting a turn

```mermaid
sequenceDiagram
    actor User
    participant Browser
    participant Socket as ChatSocket
    participant Prompt as runservice.Service
    participant Hub as runservice.Hub
    participant Provider as runner bridge
    participant Harness as codex protocol
    participant Server as codex app-server

    User->>Browser: Send prompt
    Browser->>Socket: prompt
    Socket->>Prompt: Start(chat, actor, prompt)
    Prompt->>Hub: StartRun(chat, cancel)
    Hub-->>Prompt: run ID and exclusive run lock
    Prompt->>Prompt: create and register response channel
    Prompt->>Provider: Run(ctx, RunRequest, emit)
    Provider->>Provider: grant a login, prepare host/project, refuse an API-key login
    Provider->>Server: spawn codex app-server (runner.Session)
    Provider->>Harness: NewProtocol(run)
    Harness->>Server: initialize
    Server-->>Harness: initialize result
    Harness->>Server: initialized
    Harness->>Server: thread/start, thread/resume, or thread/fork
    Server-->>Harness: native thread ID and resolved model
    opt Fork at a retained checkpoint
        Harness->>Server: thread/turns/list for the fork's latest turn
        Server-->>Harness: Requested turn ID with completed status
        Note over Harness,Server: Reject a mismatched boundary before turn/start
    end
    Harness-->>Prompt: session.updated when the thread changed
    Harness->>Server: turn/start
    Server-->>Harness: native turn ID
    loop Until authoritative terminal notification
        Server-->>Harness: notification or server request
        Harness-->>Prompt: harness.Event
        Prompt->>Hub: project and persist ChatEvent
        Hub-->>Socket: sequenced ChatEvent
        Socket-->>Browser: sequenced ChatEvent
    end
```

The prompt service builds a provider-neutral
[`harness.RunRequest`](../../../backend/internal/features/harness/service/provider.go). In addition to
the prompt, model, mode, session, project, and feature flags, it carries the
selected reasoning effort, service tier, approval policy, sandbox policy, and
a receive-only channel for interaction responses.

The bridge builds the process command with `context.WithoutCancel`. This is
deliberate: a user cancellation must reach the App Server as
`turn/interrupt`; cancelling the Remote request context must not kill the
process before that exchange can complete. The `Session` kills the process
group as cleanup when the protocol cannot interrupt, or when the turn does not
end within ten seconds.

The harness creates a fresh App Server process for each Remote run. Native
continuity survives because the returned Codex thread ID is stored in chat
metadata and supplied as `ResumeID` on a later run. A missing resumed thread is
mapped to `harness.ErrSessionNotFound`, after which the prompt service clears the
stale session and retries with retained portable conversation history. This
history is supplied as context, without Remote truncation, and remains subject
to native input limits; see the
[conversation storage guide](../conversation-storage.md#existing-native-sessions).

For rewind and fork, preparation can select a retained successful native turn
checkpoint. The shared Codex/`withcodex-*` harness passes it as `lastTurnId` to
`thread/fork`, requires a new thread ID, then calls `thread/turns/list` to verify
that the fork ends at that completed turn. Verification precedes `turn/start`,
so a CLI that ignores the requested cutoff cannot receive the new prompt with
discarded history. An unavailable or unsupported boundary returns
`harness.ErrNativeCheckpointUnavailable` for one fresh-session retry. Remote
transfers only retained history after a usable checkpoint; the source thread
and workspace files remain unchanged.

## Identity domains

Several IDs coexist and are intentionally not interchangeable:

| ID | Meaning | Storage |
| --- | --- | --- |
| Remote chat ID | Identifies the chat, run lock, subscription room, and interaction route | Chat metadata and routes |
| Remote `ChatEvent.TurnID` | Groups persisted events produced by one Remote prompt execution | Every projected event for that run |
| Native thread ID | Codex conversation identity used by start, resume, and fork | Provider session metadata and `NativeEnvelope.ThreadID` |
| Native turn ID | Codex turn identity required for interruption, correlation, and exact native forks | Harness run state, `NativeEnvelope.TurnID`, and saved successful checkpoint events |
| Native item ID | Correlates messages, tools, and collaboration updates | Typed event ID and `NativeEnvelope.ItemID` |
| JSON-RPC request ID | Correlates one server request with exactly one client response | Pending-request map and `InteractionID` |

[`harness.NativeEnvelope`](../../../backend/internal/features/harness/service/provider.go) is the
lossless correlation record. It carries a schema version, method, native IDs,
and the original notification params. The request ID is stored as compact JSON
so numeric `7` and string `"7"` remain different keys.

## App Server output to persisted chat

The run loop selects concurrently over App Server stdout, browser interaction
responses, Remote cancellation, and the interrupt timeout. Each decoded
envelope follows one of three paths:

1. A response without `method` advances a Remote-issued request such as
   `initialize`, thread creation, `turn/start`, or `turn/interrupt`.
2. A `method` plus `id` is a server-to-client request. It remains pending until
   Remote sends a response with that exact ID or the server resolves it.
3. A `method` without `id` is a notification. Known shapes produce typed
   events; unknown valid shapes produce `provider.native` instead of being
   discarded.

```mermaid
flowchart TD
    Envelope["App Server envelope"] --> Classify{"Envelope kind"}
    Classify -->|response| State["Advance initialize/thread/turn/interrupt state"]
    Classify -->|server request| Pending["Store pending request and emit interaction.request"]
    Classify -->|notification| Parser["appServerEventParser"]
    Parser -->|known| Typed["Typed harness.Event"]
    Parser -->|unknown or additive| Native["provider.native + NativeEnvelope"]
    Pending --> Projection["chatEventFromAgentEvent"]
    Typed --> Projection
    Native --> Projection
    Projection --> Hub["Hub.Emit"]
    Hub --> Append["Append and assign Seq"]
    Append --> Broadcast["Broadcast same stored event"]
    Broadcast --> Projector["Frontend event projector"]
    Projector --> Cards["Message, tool, interaction, collaboration, status, or fallback part"]
```

The main projections are:

| Harness event | Persisted chat event | Frontend representation |
| --- | --- | --- |
| `assistant.delta`, `reasoning.delta` | `assistant_text`, `thinking` | Text or thinking part |
| `tool.started`, `tool.completed` | `tool_use_start`, `tool_use_end` | Tool part correlated by item ID |
| `interaction.request`, `interaction.resolved` | `interaction_request`, `interaction_resolved` | Interactive decision card |
| `collaboration` | `collaboration` | Subagent orchestration card |
| `turn.status`, `run.interrupted` | `turn_status` | Live/terminal turn status |
| `usage.updated`, `run.completed` | `usage_update`, `complete` | Running and final usage |
| `provider.native` | `provider_event` | Expandable generic provider card |
| `session.updated` | `session` | Provider session metadata update |

[`chatEventFromAgentEvent`](../../../backend/internal/features/run/service/agent_event.go)
copies native, interaction, and status fields into the chat event.
[`sqlitechat.appendEventTx`](../../../backend/internal/stores/sqlitechat/events.go)
persists the event payload. `Hub.Emit` appends before broadcasting, so replay
and live clients receive the same sequenced representation.

The frontend folds replayed and live events through the same
[`chatEventStateProjector`](../../../frontend/src/modules/chat/services/chatEventStateProjector.ts)
and
[`chatMessageBlockBuilder`](../../../frontend/src/modules/chat/services/chatMessageBlockBuilder.ts).
This is why an interaction, unknown provider event, or final subagent report
survives reconnection instead of existing only as transient UI state.

## Server-initiated interactions

Questions, approvals, permission requests, MCP elicitation, and unknown future
request methods all use one correlated round trip.

```mermaid
sequenceDiagram
    participant Server as Codex App Server
    participant Handler as appServerRequestHandler
    participant Prompt as runservice.Service
    participant Hub as runservice.Hub
    participant Socket as ChatSocket
    actor Browser

    Server->>Handler: request(method, id, params)
    Handler->>Handler: pending[compact JSON id] = request
    Handler->>Prompt: interaction.request + native IDs
    Prompt->>Hub: persist and broadcast
    Hub-->>Socket: interaction_request
    Socket-->>Browser: interaction_request
    Browser->>Browser: render dedicated or generic form
    Browser->>Socket: interaction_response(id, result or error)
    Socket->>Prompt: RespondInteraction(chat, response)
    Prompt->>Handler: run-scoped response channel
    Handler->>Server: response(same original id)
    Handler->>Prompt: interaction.resolved
    Prompt->>Hub: persist resolution status
```

The browser response is not a new prompt and does not start another turn.
[`ChatSocket`](../../../backend/internal/features/chat/transport/socket.go) accepts an
`interaction_response` message and passes it to
[`runservice.Service.RespondInteraction`](../../../backend/internal/features/run/service/service.go).
The service routes it to the active run through a bounded channel. The harness
validates the JSON result/error and writes a response using the original raw
JSON-RPC ID.

The handler never chooses approval or elicitation policy on the user's behalf.
Dedicated UI supports user input, approvals, permissions, and elicitation;
unknown methods have a generic JSON response form. String and numeric request
IDs cannot collide, duplicate IDs fail the run, and a response for an unknown
ID is rejected.

Secret answers travel only in the browser response and the App Server wire
message. The resolved chat event records status, not the response value. The
question request itself remains replayable so the UI can honor fields such as
`isSecret`, `isBlocking`, and `autoResolutionMs` without persisting the answer.
Server-side resolution removes the pending request; any request still pending
when the turn ends is resolved locally with `turn_ended` status.

### Interaction route lifetime

The prompt service maintains one response route per active chat run:

- `Hub.StartRun` first enforces one active run per chat;
- `runservice.Service.Start` creates a buffered response channel and associates it
  with the returned run ID;
- WebSocket responses are accepted only while that route exists;
- cleanup removes the route only when its run ID still matches, preventing an
  older run from deleting a newer route; and
- the route is process memory, so a backend restart cannot reattach to an
  already-running interaction.

## Cancellation and terminal state

```mermaid
sequenceDiagram
    actor User
    participant Socket as ChatSocket
    participant Hub as runservice.Hub
    participant Prompt as runservice.Service
    participant Harness as runner.Session + protocol
    participant Server as Codex App Server

    User->>Socket: cancel
    Socket->>Prompt: CancelPrompt(chat ID)
    Prompt->>Hub: CancelRun(chat ID)
    Hub->>Harness: cancel run context
    Note over Harness: process remains alive
    Harness->>Harness: wait until thread ID and turn ID are known
    Harness->>Server: turn/interrupt(threadId, turnId)
    Server-->>Harness: interrupt acknowledgement
    Note over Harness: acknowledgement is not terminal
    Server-->>Harness: turn/completed(status=interrupted)
    Harness-->>Prompt: run.interrupted
    Prompt->>Hub: persist turn_status(interrupted)
    Hub-->>Socket: sequenced turn_status(interrupted)
    Harness->>Harness: close stdin and wait for process
```

The `Session` hands the protocol an interrupt when the run's context ends.
The protocol sends `turn/interrupt` once the turn is known, and the process
has ten seconds to end the turn and exit before its group is killed. A run
stopped before its turn was asked for has nothing to end cleanly: the
protocol refuses the interrupt and the process is stopped at once. Reading
continues because only `turn/completed` is authoritative. `completed`,
`failed`, and `interrupted` map to distinct events; an unknown terminal status
is treated as failure, not success.

Error notifications decode the nested App Server error and retain whether the
server will retry. Retryable errors produce `status=retrying`; non-retryable
errors produce `status=terminal`. A terminal turn also resolves every pending
interaction so replay cannot leave a decision card permanently pending.

## Subagent orchestration and reporting

Codex, not Remote, spawns subagents and transports their results back to the
parent agent. Remote observes this through `collabAgentToolCall` items. It must
not create its own child lifecycle or synthesize a second report channel.

```mermaid
flowchart LR
    Parent["Codex parent thread"] -->|spawn/send/wait| Server["Codex App Server"]
    Server --> Child["Codex child thread(s)"]
    Child -->|native result| Server
    Server -->|updates parent turn| Parent
    Server -->|collabAgentToolCall notification| Parser["Remote event parser"]
    Parser --> Persist["collaboration event + native payload"]
    Persist --> Card["CollaborationCard"]
```

The collaboration projection retains the native item ID, operation name,
status, sender thread, receiver threads, prompt/model metadata, and
`agentsStates`. Completed child messages remain inside the native item payload
and are rendered by
[`CollaborationCard`](../../../frontend/src/modules/chat/ui/messages/CollaborationCard.tsx).
The frontend upserts collaboration parts by item ID, so a later completed
snapshot replaces the earlier in-progress snapshot without losing the final
report. Transcript replay uses the same projection.

When diagnosing “the subagent never reported back,” separate two paths:

1. **Codex orchestration:** whether the App Server delivered the child result
   to the parent thread. This remains provider-owned.
2. **Remote observability:** whether the `collabAgentToolCall` notification was
   parsed, persisted, replayed, and rendered. Inspect the native envelope and
   collaboration event at each Remote boundary.

The generic provider-event fallback ensures a new collaboration method or an
additive payload is still visible even before Remote gains a dedicated typed
projection.

## Capability discovery is a separate App Server session

Capability discovery does not reuse a chat turn or its harness state. The
adapter runs a separate App Server conversation through the bridge's
`Machine` with a `codex.Exchange`
([`app_server_queries.go`](../../../backend/internal/features/harness/integration/codex/app_server_queries.go)):

1. send `initialize` and wait for success;
2. send `initialized`;
3. page through `model/list`;
4. request `collaborationMode/list`; and
5. normalize the result into `harness.Capabilities` for the shared cache and
   composer.

Remote retains each model's reasoning efforts, service tiers, defaults, input
modalities, multi-agent and personality metadata, upgrade metadata, and raw
record. Collaboration modes retain their provider-selected model and reasoning
preset. Selecting a mode can therefore apply the server's preset rather than
recreating Plan policy locally. Discovery failure falls back to `codex debug
models`, then to an Auto-only catalog, with warning/source state preserved.

See [Capabilities, cache, and refresh](03-capabilities-cache-and-refresh.md)
for cache keys, timeouts, fallback TTLs, and UI refresh behavior.

## Invariants for future changes

- Keep provider-owned JSON and lifecycle semantics inside the `codex`
  app-server protocol or the concrete provider adapter; do not teach generic services Codex methods.
- Never answer a server request without an explicit browser response or an
  authoritative server resolution.
- Preserve the original JSON-RPC ID and native thread, turn, and item IDs.
- Give every valid notification either a typed projection or a persisted
  `provider.native` fallback.
- Persist before broadcasting so reconnect and replay produce the same UI.
- Treat `turn/completed` as the terminal authority; an interrupt response is
  only an acknowledgement.
- Keep process cancellation distinct from native turn interruption.
- Keep the `codex` app-server protocol provider-neutral because the
  `withcodex-*` harnesses also use it.
- Never persist secret interaction response values.
- Add production App Server tests when changing JSON-RPC framing or lifecycle:
  the adapter tests run the protocol through the bridge against a scripted app
  server (`codex_adapter_test.go`, `codex_export_test.go`).

The compatibility audit and remaining structured-output work are tracked in
[Codex App Server compatibility gaps](issues/codex-app-server-compatibility.md).
