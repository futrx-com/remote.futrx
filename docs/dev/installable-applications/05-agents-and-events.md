# Agents, events and permissions

This page shows how your app starts agent turns, gives agents tools and skills, exchanges events with other apps, and checks its own permissions.

Each feature is opt-in:

| Feature | Opt in with | You get |
| --- | --- | --- |
| Agent turns | `"backend": { "agentTurns": true }` | `Runtime.AgentTurns` |
| Tools for agents | `"backend": { "agentTools": true }` | Agents call your backend routes |
| Stay running | `"backend": { "background": true }` | Restarted at boot and after a crash |
| Skills | `skills/<name>/SKILL.md` | The skill in each project install |
| Events | `publishers`, `subscriptions` | `Runtime.Events` and `OnEvent` |
| Permissions | `permissions` | `Request.Caller.Can(action)` |

To start turns or publish events, serve with `rpc.ServeWithRuntime`. With `rpc.Serve`, such a backend fails to start.

```go
func main() {
	rpc.ServeWithRuntime(func(rt applications.Runtime) applications.Backend {
		return jobs.NewAPI(jobs.NewEvents(rt.Events), rt.AgentTurns)
	})
}
```

## Agent turns

`Start` sends a prompt to an existing chat on behalf of a user. Take the user from `Request.Caller.Email` when they ask for the work:

```go
data, _ := json.Marshal(map[string]string{"jobId": jobID})
turn, err := a.turns.Start(applications.AgentTurnRequest{
	RequestID:  "summary-" + jobID, // one ID per operation
	ChatID:     chatID,
	OwnerEmail: req.Caller.Email,
	Prompt:     "Summarize the failed checks in this job.",
	Context:    data, // reaches your tools as Request.Agent.Context
})
```

`Start` returns at once. Poll with `Read`, save the result, then `Forget` the receipt:

```go
turn, err := a.turns.Read(applications.AgentTurnQuery{RequestID: id})
if err == nil && turn.Status != "running" {
	// Save turn.Output under DataDir first.
	err = a.turns.Forget(id)
}
```

- Repeating `Start` with the same ID and input returns the same turn. Different input returns `ErrAgentRequestChanged`.
- Remote checks the owner's access on every call. A project install can only use chats in its project.
- A chat runs one turn at a time, and a server runs at most two app turns. On `ErrAgentBusy`, retry later with the same ID.
- `Status` is `running`, `succeeded`, `failed` or `interrupted`. A Remote restart interrupts unfinished turns; start them again with the same input.
- Limits: IDs 256 bytes, prompt 32 KiB, context 64 KiB of JSON.

## Inspect a turn

A host backend can poll its own receipt without transferring the output and transcript.

```go
turn, err := a.turns.Read(applications.AgentTurnQuery{RequestID: id, ProfileOnly: true})
if err == nil && turn.Profile != nil {
    // Use turn.Profile.StartedAt, FirstTextAt, FinishedAt and Usage.
}
```

The same installation, chat and owner checks apply as for a transcript read.
The receipt can exist before the first event or after a rewind. In that case
there is no profile. Older hosts ignore the option and return a regular page.
Keep using the receipt status to track the application operation.

A browser extension can inspect a chat the signed-in user can already open,
including a chat started outside the app. Make same-origin requests in your
feature's `api.js`. Restrict project views to the active project.

| GET route | Result |
| --- | --- |
| `/api/chats` | Accessible chats with project, configured model, harness and running state |
| `/api/chats/{id}/profile` | Latest retained turn, or 404 before the first event |
| `/api/chats/{id}/profile?turnId=...` | One exact turn on the active branch, or 404 if unavailable |
| `/api/chats/{id}/events?before=...&limit=100` | Chronological events. Start before the profile's `endSeq + 1`, follow `nextBefore` down to `startSeq` and filter by `turnId`. |
| `/api/usage/records?projectId=...&chatId=...&runId=...&from=...&to=...` | Usage entries including partial attempts and related work. Use the turn ID for `runId` and a millisecond window covering the task. |
| `/api/agent-quota` | Current plan windows for accounts the caller can see. Match both `provider` and `accountId`. |

The [profile fields](../../../backend/pkg/applications/profile.go) use Unix milliseconds.
For latency to first assistant text subtract `startedAt` from `firstTextAt`.
For wall time subtract it from `finishedAt` or the current time while running.
A missing timestamp means the event was unavailable. The configured model and
settings come from the prompt event. `reportedModel` is the session or usage
model, which can repeat the requested model. Older chats can lack settings.
A profile describes the recorded execution. The app decides how to evaluate
the result against its task.

Usage is the latest observation and may be partial, including on failure.
Do not add snapshots. Total tokens count uncached input, output, cache reads
and cache writes once. Reasoning tokens are a separate detail. Provider USD
cost and credits used are optional. Missing values are unknown. Quota readings
describe the whole account, can reflect other sessions, and may give a status
without a percentage. `measuredAt` uses milliseconds and `resetsAt` uses seconds.

### Compare task totals

Keep the turn IDs for each attempt at a task, including follow-up prompts.
For example, if one attempt used two turns, query both in a single request.

```http
GET /api/usage/summary?projectId=example&runId=first&runId=second&groupBy=kind
```

The same `runId` filter works on `/api/usage/records`. The default range is
the last 30 days. Specify `from` and `to` for older tasks. The caller must
have access to the records. The query includes each selected row once,
including rows with a matching `parentRunId`. Each separately metered retry,
compaction or subagent counts as a run. Use `groupBy=turn` to roll them up,
or group by `account`, `effort`, `tier` or `status` to compare like settings.

Check `tokensReported` and `partial` on the records. Summary totals include
known spend from failed and interrupted attempts. Compare `missingTokenRuns`,
`missingCreditRuns`, `partialRuns` and `unpricedRuns` alongside them.
`creditsUsed` only sums provider-reported credits. When all selected records
belong to one credit plan, passing `subscriptionUsd=20&includedCredits=100`
adds `estimatedSubscriptionUsd` at $0.20 per reported credit. The separate
`costUsd` uses provider pricing or the model table, flagged by `estimated`.

### Interpret timing and inference data

The profile's `performance` object gives elapsed milliseconds and output
tokens per second over that wall time, including waits. `firstDeltaAt` is
the first recorded reasoning or text event. Only `usage.timeToFirstTokenMs`
represents a provider measurement. `reasoningStreamMs` and `outputStreamMs`
measure time between adjacent deltas of the same kind. A single buffered
message contributes no observable streaming interval. Providers can also
report `apiDurationMs`. Parallel tool intervals count once. Waiting for
interaction takes precedence over tool time. `approvalMs` is part of
`interactionMs`. `retryWaitMs` measures from a retry notice to renewed activity.

`inferences` lists positive changes between observed counters with optional
model price estimates. A provider can batch calls or return only a final
total. Do not sum these observations on top of the ledger. Codex reports
thread updates, Claude can supply message observations, and Pi and DeepSeek
report message or step totals. Kimi forwards available usage. OpenCode can
report final usage. Antigravity's session counters cannot safely be assigned
to one prompt. Older chats can lack these observations.

### Measure subscription use

Set `MeasureQuota: true` on `applications.AgentTurnRequest` to request readings
of the selected subscription before and after the provider runs. This can
add latency outside the measured prompt interval. A busy login, cancellation
or unsupported provider can prevent a fresh reading. The default uses
last-seen readings without an extra probe. After the receipt finishes, query
`GET /api/agent-quota?runId=...` with its turn ID. For recent intervals
without run IDs, request `?history=true`. These views respect current account
permissions and keep up to 256 intervals per account.

Each interval includes available before and after readings for the session
and week. Estimated changes require fresh observations, a stable reset time
and no overlapping runs detected on that account. The `unavailable` reason
explains missing percentages. External activity and rounded percentages
can still affect estimates. A credit balance can be repeated on both windows.
Use it once. With a caller-supplied `weeklyBudgetUsd` and a `runId`, the
weekly percentage-point change allocates a corresponding share of that
budget as `estimatedSubscriptionUsd`. Choose one method for valuing a plan
to avoid counting the same consumption twice.

## Tools for agents

With `agentTools`, agent runs in a project get `REMOTE_APPLICATION_API` and `REMOTE_APPLICATION_GRANT`. A command the agent runs uses them to call your backend:

```sh
curl -fsS -X POST -H "Authorization: Bearer $REMOTE_APPLICATION_GRANT" \
  "$REMOTE_APPLICATION_API/my-app/jobs/123/retry"
```

Remote forwards the method, path, query and body (up to 64 KiB) to `Handle`. `Request.Caller` is the user the agent works for. `Request.Agent` holds the `ChatID` and, for turns your app started, your `RequestID` and `Context`. Calls from your app's UI have no `Request.Agent`:

```go
if req.Agent == nil {
	return applications.Errorf(http.StatusForbidden, "agents only")
}
```

Grants end with the run, or after four hours. Turns your app started reach only your own install. Never log the grant.

## Skills

Ship `skills/<name>/SKILL.md`. In each project install, Remote publishes it to `/workspace/.agents/skills/<name>/SKILL.md` for the project's agents. Only `SKILL.md` is copied. Upgrades replace it and uninstall removes it.

A good pair is a [container command](04-backends.md#container-programs) plus a skill that tells agents when to run it.

## Events

Declare what you publish and what you receive:

```json
"publishers": [
  { "name": "jobs", "events": [{ "name": "completed", "version": 1, "description": "A job finished." }] }
],
"subscriptions": [
  { "publisher": "applications.importer.imports", "events": ["completed"] }
]
```

Other apps subscribe to your publisher as `applications.<your-app-id>.jobs`. Emit from the package that owns the work, such as `backend/internal/jobs/`:

```go
payload, _ := json.Marshal(map[string]string{"jobId": jobID})
return e.emit.Emit(applications.Publication{
	Publisher: "jobs", Event: "completed", Version: 1, Payload: payload,
})
```

To receive events, implement `OnEvent` on the backend you serve:

```go
func (a *API) OnEvent(event applications.Event) error {
	if event.Source.Publisher != "applications.importer.imports" || event.Version != 1 {
		return nil // ignore what you don't understand
	}
	var p struct{ ImportID string `json:"importId"` }
	return json.Unmarshal(event.Payload, &p)
}
```

- Publisher, event and version must match the manifest. Payloads are JSON objects up to 64 KiB.
- Remote fills in `Event.Source` (app, instance, scope, project). Trust it, but validate the payload. Never put secrets in a payload.
- Delivery is best effort: no retries, no replay after a restart, and drops under load.
- Only running copies receive events. `OnEvent` can run alongside `Handle`.
- A handler gets `timeoutMs`, at most 30 seconds. On timeout Remote stops the process.

An event about a project install reaches only subscribers in that project. Events about global installs and the catalog reach all subscribers.

Remote's own publisher, `remote.applications`, sends `added`, `updated` and `deleted` for the catalog, and `installed`, `uninstalled`, `started` and `stopped` for installed copies. The payload holds `applicationId` and, for copies, `instanceId`, `scope` and `projectId`.

## Permissions

```json
"permissions": [
  { "action": "project-use", "description": "Use My App in a project", "scope": "project", "baseline": "project-member" },
  { "action": "share", "description": "Share reports outside the project", "scope": "project" }
]
```

Remote registers each one as `app.<id>.<action>`. Administrators grant them in **Settings → Permissions**.

**Remote enforces** two reserved actions: `project-use` (scope `project`) and `platform-use` (scope `platform`, for global installs). Without the grant, the web route and backend answer 403, the UI doesn't load and agents get no tools. Remote also enforces `"backend": { "access": "admin" }`. Without reserved actions, any project member can use a project install and any signed-in user a global one.

**Your backend checks** every other action:

```go
if !req.Caller.Can("share") {
	return applications.Errorf(http.StatusForbidden, "you may not share reports")
}
```

`Caller.Permissions` lists only your app's actions that the user holds at this install's scope. Administrators hold all of them. Your UI can't see grants, so always check in the backend.

`baseline` is what users get without a rule: `none` (default), `admin`, `authenticated` or `project-member`. An app that declares permissions needs an ID that starts with a letter and has no `--` or trailing hyphen. See the [manifest reference](02-application-json.md) for all rules.

Never rename an action: rules that name a removed action stop working. Add the new action and remove the old one in a later release.
