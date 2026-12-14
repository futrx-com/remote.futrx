# 26 — Application permissions

> **Status: implemented.** Supported from the next Remote release. Older
> releases reject `permissions` as an unknown field, so do not publish a
> package that uses it until that release is out. Design, decisions and follow-ups:
> [issue #531](https://github.com/futrx-com/remote.futrx/issues/531).

An application can declare its own permissions in `application.json`. Remote
reads them when the application enters the catalog. That happens at boot, and
again when a marketplace package is added, updated or removed. Remote turns
each declaration into an ordinary RBAC definition in the namespace
`app.<application id>.*`. From then on they behave like the code-owned keys in
[Permissions](../permissions.md):
- administrators see them in Settings → Permissions, under "Applications";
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
| `description` | yes | 1–200 characters (surrounding space is trimmed), shown to administrators. Say what the holder can do. |
| `scope` | yes | `project` or `platform`. `project` needs `"project"` in the app's `scopes`; `platform` needs `"global"`. `provider-account` is reserved for Remote. |
| `baseline` | no | `none` (default), `admin`, `authenticated`, or `project-member`. This is the decision when no role or assignment matches. `project-member` requires `scope: "project"`. |

An application may declare at most 16 permissions. Unknown fields are
rejected, so `delegable` is not accepted: every application key is
non-delegable in this version. Loading fails with an error that names the
field, for example `permissions[1].scope`. For a marketplace package that
fails the one package. For a built-in application it stops startup.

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

`use` must have `scope: "project"` and `host-use` must have
`scope: "platform"`. Any other scope for those two names fails validation.

What a caller without the grant sees:

| Surface | Result |
|---|---|
| Web route, launch redirect, WebSocket | `403`. `401` when there is no signed-in user. |
| Backend call | `403` (`401` without a user). |
| UI extension listing | The installation is left out. No error. |
| Agent tools | The installation's tools are not offered. A tool call that is refused is answered as an agent access failure. |

Every refusal is the same answer. A permission that cannot be evaluated (an
unregistered key, an unsupported scope, an unavailable store) is a refusal,
never a grant. A route whose installed application is no longer in the catalog
answers `404` and is never admitted.

Remote writes an audit entry named `application.open` for each web request to
an installation whose application declares the matching reserved action. It
records the actor, the application and instance ids, and the outcome
(`application access denied` on refusal). That is one entry per proxied
request, as for the built-in `workspace.application.open`.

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

On the wire this is `caller.permissions`, a JSON array of bare action names
such as `["share"]`, omitted when empty. `Caller.Can(action)` reports whether
an action is in it. See
[15 — Application backends](15-application-backends.md#caller-permissions).

`Caller.Permissions` lists only this application's granted actions, and only
those whose declared scope matches the installation: project actions for a
project installation, platform actions for a global one. Remote overwrites it
on every request, so an application cannot read another application's keys or
Remote's own keys. Administrators are always granted everything, as elsewhere
in Remote. Agent calls to the backend carry the same list, decided for the user
the agent grant was issued to.

A backend built before the field existed ignores it.

## Lifecycle

| Event | Registry | Stored policy |
|---|---|---|
| Boot | Every valid catalog manifest is read and its definitions are added beside the code-owned ones. | Unchanged |
| Marketplace add | The new application's definitions are added after the catalog reloads. | Unchanged |
| Marketplace update | The application's `app.<id>.*` definitions are replaced as a set. | Unchanged |
| Package removed, or manifest no longer valid | The application's definitions are removed. | Rules that name them stay and become **inert** |

After each marketplace change Remote replaces the whole set of application
definitions with what the catalog now declares. The replacement is atomic.
Other applications' and code-owned definitions are untouched. It is audited as
`application.permissions.replaced`, once for each application whose key set
changed, with the counts added and removed. A failed replacement is logged and
audited as a failure, and does not undo the package change.

### Inert rules

An inert rule names an `app.*` key that is not registered. Nothing grants or
denies through it: checking an unregistered key fails closed. Settings →
Permissions marks it "Application not installed" in the role editor, the role
list and the assignments list, and it can be removed there. It applies again if
the same key comes back. Code-owned keys keep today's strict behaviour, and an
unknown code-owned key still stops startup.

Only administrators can add or change `app.*` rules in a role. A rule already
stored in the role may be carried unchanged through an edit by anyone allowed
to edit it. A new inert rule cannot be added.

Remote stores no second copy of the manifest's permissions: the installed
manifest is the source of truth. Stored packages are read again under the
strict schema after an upgrade, so a stored manifest that happens to carry
`permissions` activates them.

### Who holds an application key

Roles bring keys to members only if a rule says so, and the built-in `member`
role is seeded once, before any application is installed. It never contains
`app.*` rules. A member therefore holds an application key only through its
`baseline`, or through a role, assignment or binding an administrator adds. To
take a baseline grant away from every member, an administrator adds an explicit
deny rule to the `member` role.

## Compatibility

- **Older Remote releases** reject `permissions` as an unknown field. The
  marketplace must not publish a version that uses it until the supporting
  Remote release is available. Manifests have no minimum-Remote-version field.
- **Stored legacy packages** decoded with the legacy schema never gain
  permissions.
- **Applications without `permissions`** behave exactly as before.
- **Built-in applications** (`code-server`, `terminal`, `file-manager`) are
  unchanged. Their `workspace.*` checks still decide access.

## Not yet there

- The signed marketplace index does not carry `permissions`, so there is no
  consent step before a package is downloaded. Administrators see the list
  in the install dialog and on installed rows, after the package is fetched.
- No acknowledgement is asked when an update widens permissions.
- Removing a package does not offer to delete its rules.
- Each check loads policy state again, and a backend call makes one check for
  `use` plus one for each declared action of the installation's scope.
- UI extensions do not receive the granted actions.
