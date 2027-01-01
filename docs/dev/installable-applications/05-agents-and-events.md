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

> [!WARNING]
> **Check the provider’s terms before enabling agent turns.** Routing multiple users through one personal subscription can violate those terms, even when each person signs in to Remote separately. [Review provider policies](../agents/cli-api.md#account-sharing-and-provider-terms) and confirm that your plan permits this use.

Use `applications.AgentCatalog` to discover choices and `AgentTurnRequest.AgentSelection` to override the harness, model, reasoning effort and account per turn. Use [AgentStreamer and AgentOverrides](../agents/cli-api.md#stream-replies-and-replace-the-agent-configuration) for live text, custom instructions and app-defined functions. See [CLI access](../agents/cli-api.md) for execution permissions and the HTTP API for Futrx apps.

Project apps can omit `ChatID` to create a private conversation. Pass the returned `turn.ChatID` on subsequent calls. The installation and user own the conversation, and your application displays it. Remote keeps it out of its chat UI, search and chat notifications. An existing Remote chat ID supplies initial settings only. Use `Request.Caller.Email` for the initiating user.

Marketplace Scheduled Tasks delivers its background runs in the project chat where the schedule was created.

```go
data, _ := json.Marshal(map[string]string{"jobId": jobID})
turn, err := a.turns.Start(applications.AgentTurnRequest{
	RequestID:  "summary-" + jobID, // one ID per operation
	OwnerEmail: req.Caller.Email,
	Prompt:     "Summarize the failed checks in this job.",
	Context:    data, // reaches your tools as Request.Agent.Context
})
```

`Start` returns at once. Poll with `Read` and save the result before forgetting its receipt. Keep the receipt if your UI needs to fetch this turn again.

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
