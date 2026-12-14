# 26 — Application permissions (proposed)

> **Status: proposed.** Remote does not read this field yet. A manifest that
> contains `permissions` fails today's strict manifest decoder. Do not publish
> one until a Remote release ships the loader described in
> [the implementation plan](../../plans/2026-12-14-application-permissions.md).

An application can declare its own permissions in `application.json`. Remote
reads them when the application enters the catalog. That happens at boot, and
again when a marketplace package is added, updated or removed. Remote turns
each declaration into an ordinary RBAC definition in the namespace
`app.<application id>.*`. From then on they behave like the code-owned keys in
[Permissions](../permissions.md):
- administrators see them in Settings → Permissions;
- roles, assignments and bindings can allow or deny them;
- the evaluator decides them.

The application never edits the registry or the policy. It only states what it
needs. Remote owns the keys, the storage and the decisions.

## Manifest shape

```json
{
  "id": "terminal",
  "scopes": ["project", "global"],
  "permissions": [
    {
      "action": "use",
      "description": "Open a terminal in the project container",
      "scope": "project",
      "baseline": "project-member"
    },
    {
      "action": "host-use",
      "description": "Open a terminal on the host",
      "scope": "platform",
      "baseline": "admin"
    }
  ]
}
```

| Field | Required | Rule |
|---|---|---|
| `action` | yes | One key segment: `^[a-z][a-z0-9]*(-[a-z0-9]+)*$`. Unique within the manifest. |
| `description` | yes | 1–200 characters, shown to administrators. Say what the holder can do. |
| `scope` | yes | `project` or `platform`. `project` needs `"project"` in the app's `scopes`; `platform` needs `"global"`. `provider-account` is reserved for Remote. |
| `baseline` | no | `none` (default), `admin`, `authenticated`, or `project-member`. This is the decision when no role or assignment matches. `project-member` requires `scope: "project"`. |

An application may declare at most 16 permissions. `delegable` is not
accepted: every application key is non-delegable in this version.

## Derived registry definition

Remote maps each entry one-to-one. The application never writes the key itself.

| Manifest | RBAC `Definition` |
|---|---|
| `id` + `action` | `Key = "app.<id>.<action>"` (3 segments, ≤ 100 characters) |
| `description` | `Description` |
| `scope` | `Scopes = [project]` or `[platform]` |
| `baseline` | `Baseline` (`none` when omitted) |
| — | `Delegable = false` |

The `id` must also be a valid key segment. Application ids allow a leading
digit, `--` and a trailing hyphen, and key segments do not. An application
whose id cannot form a key may not declare permissions.

The terminal example above registers `app.terminal.use` (project) and
`app.terminal.host-use` (platform).

## Reserved actions that Remote enforces

Two actions have a meaning that Remote enforces for the application:

| Action | Scope | Remote checks it before |
|---|---|---|
| `use` | project | opening the project installation's web route, loading its UI extension, calling its backend, and exposing its agent tools |
| `host-use` | platform | the same, for a global installation |

When an application declares neither, access stays as it is today:
- a project member can use a project installation;
- any signed-in user can use a global installation;
- `backend.access` still applies.

The built-in workspace applications (`code-server`, `terminal`,
`file-manager`) keep their existing `workspace.*` checks. Moving them to
declared keys needs a policy migration and is a separate decision.

## Checking other actions in the backend

Every other action is checked by the application itself. Remote evaluates
every key in the application's own namespace for the signed-in user, at the
installation's scope. It then stamps the granted actions on the caller:

```go
func (a *API) Share(ctx context.Context, req applications.Request) (applications.Response, error) {
	if !req.Caller.Can("share") { // app.<id>.share granted at this installation's scope
		return applications.Response{Status: 403}, nil
	}
	// ...
}
```

`Caller.Permissions` lists only this application's granted actions. Remote
overwrites it on every request, so an application cannot read another
application's keys or Remote's own keys. Administrators are always granted
everything, as elsewhere in Remote.

## Lifecycle

| Event | Registry | Stored policy |
|---|---|---|
| Boot | Every valid catalog manifest is read and its definitions are added beside the code-owned ones. | Unchanged |
| Marketplace add | The new application's definitions are added after the catalog reloads. | Unchanged |
| Marketplace update | The application's `app.<id>.*` definitions are replaced as a set. | Unchanged |
| Package removed, or manifest no longer valid | The application's definitions are removed. | Rules that name them stay and become **inert** |

An inert rule names an `app.*` key that is not registered. Nothing grants it:
checking an unregistered key fails closed. Its settings show "application not
installed", and it applies again if the same key comes back. Code-owned keys
keep today's strict behaviour, and an unknown code-owned key still stops
startup.

A version change is the only time Remote re-reads permissions at runtime.
Remote stores no second copy of the manifest's permissions: the installed
manifest is the source of truth.

## Compatibility

- **Older Remote releases** reject `permissions` as an unknown field. The
  marketplace must not publish a version that uses it until the supporting
  Remote release is available.
- **Stored legacy packages** decoded with the legacy schema never gain
  permissions.
- **Applications without `permissions`** behave exactly as before.
