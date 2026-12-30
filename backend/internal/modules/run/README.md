# Run

## Owns

Running an agent turn, from the prompt to the stored and streamed events.
Its frontend pair is the chat view in `frontend/src/modules/chat`; the
end-to-end flow is in the
[runtime and event parsing guide](../../../../docs/dev/agents/README.md#how-a-turn-runs).

- The `Service`: admits one run per chat and runs it in the background.
  `Start` refuses a run while the maintenance window is held
  (`ErrMaintenance`), when the caller's provider account is not allowed,
  while another run is active on the chat (`ErrPromptAlreadyRunning`), and in
  a project held by a setup repair (`ErrSetupRepairRunning`). It builds the
  provider request (project rules, skills, application tools, the Browser
  viewer), emits the user message once, relays the agent's events, and
  retries once more for each missing native session or native overflow it
  can recover from. `CancelPrompt` only requests cancellation; the chat stays
  running until the provider exits. `RespondInteraction` hands the browser's
  answers to the active run, up to the queue's capacity.
- The `Hub`: each chat's live run and subscribers. Every event is written
  before it is broadcast. While a run is active, assistant text and
  reasoning chunks share one write per `StreamBatchInterval` (at most
  `StreamBatchSize`); the first chunk is written at once and a batch is
  written all or nothing. A failed write stops the run and nothing further is
  written until the next run. A subscriber gets a replay, a `sync` event with
  the running state and any handoff in progress, then live events, and is
  dropped when it falls `SubscriptionLiveBuffer` events behind.
- `Compaction` and `Handoff`: native handoffs when a chat changes agent or
  account. The giver's native context is read and delivered unchanged when
  it fits. Only a measured overflow, or the receiver's own rejection before
  it starts work, compacts: the giver compacts once, the receiver may
  compact a staged copy itself, and otherwise the newest whole tool groups,
  then an excerpt of the newest message, are kept, with tool output replaced
  by a placeholder. A handoff that keeps nothing stops with
  `ErrNoHistoryFits`. The supported cases are listed in
  [Handoff scenarios](../harness/service/compaction/README.md).
- Run tracking: with a conversation runtime (the SQLite chat store), each
  attempt records how its history was delivered, whether the provider
  accepted the input, and how it ended, so only an accepted, completed run
  makes a native session resumable. An imported session runs only on the
  account that owns it, proven by the import or by the audit log.
- Accounting: one usage entry per completed run (and per native compaction
  that performed inference), and every plan window a provider reports, even
  from a cancelled run.
- The private notification trailer: text between `NotificationSummaryOpen`
  and `NotificationSummaryClose` never reaches the chat; it becomes the
  completion's notification summary, at most `MaxNotificationSummaryBytes`.
- The `Repairer`: every `SetupRepairInterval` it repairs, one project at a
  time, a project whose setup failed, in a visible "Automatic setup repair"
  chat run as the newest member who prompted in the project. The run holds
  the project exclusively, is bounded by `SetupRepairTimeout`, and passes
  only when the project service verifies the setup again. A failed or
  interrupted repair is not retried automatically, and nothing starts while
  the maintenance window is held.

## Storage

Each channel has an independent chat repository, hub and native session
runtime. They share project admission so setup repair remains exclusive.
Only the regular Remote repository publishes chat updates or triggers push.
Events and native sessions are stored by the chat store
the wiring passes in. Run state, subscribers, project admissions, and
pending answers are kept in memory and end with the process.

## Routes

`transport.Sockets` serves Futrx apps through `GET /api/cli/catalog`,
`POST /api/cli/complete`, `POST /api/cli/tool-result` and `GET /api/cli/chats/{id}`
only on the project workspace Unix socket. The listener supplies the project
ID. `service.Completions` requires one registered member and checks chat scope
before passing a request to `Service.Start`. These turns do not receive
application tool credentials, and only those protected secrets that terminals
and services may use. Optional streaming sends assistant text and
app-defined function calls. A replacement configuration uses a fresh CLI
session with visible history and no built-in tools. See the [CLI guide](../../../../docs/dev/agents/cli-api.md)
for examples and the trust boundary.

The chat WebSocket, `/ws/chat/{id}`, is still served by
`internal/modules/chat/transport/socket.go`: it needs the legacy chat, project,
and audit services, which a module's `transport/` may not import. It reaches
the module through the `Hub` and the `Service`.

## Integrations

None of its own. Each harness CLI in `internal/modules/harness/integration` that takes
part in native handoffs implements the harness module's
`harnesscompaction.Integration`, built from `NativeSession`, `NativeLimit`, and
`LimitDiagnostic`. `Compaction` reads it through `harnesscompaction.ConfigFor`.

## Depends on

- The chat, project, and audit services, the harness module's `service/`
  and its `service/compaction` contract, and the usage module's `service/`,
  through the interfaces `service.go`, `compaction.go`, and `repairer.go`
  declare.
- `core/access`: the actor an account check is made for.
- The wiring (`cmd/remote/composition.go`) builds the `Hub` over the
  notifying chat repository, `Compaction` with the model windows from the
  capability service, the `Service` with the self-update module's
  maintenance window (`Blocked`) as its `StartGate`, the platform rules, and the host's home folder,
  and the `Repairer` with the same gate. `cmd/remote/main.go` starts the
  repairer.

## Tests

`tests/` covers the module through its exported API with in-memory stores
and a scripted conversation runtime. The end-to-end handoff scenarios run on
the real SQLite runtime and the real harness descriptors, which `tests/` may
not import, so they live with the store in
`internal/stores/sqlitechat/run_*_test.go`.

`cmd/remote/run_test.go` checks the workspace listener with real Unix
connections, fake CLIs and the normal chat and run services.
