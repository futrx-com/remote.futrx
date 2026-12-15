# 26 — Application permissions

> **Status: implemented.** Available from the next Remote release. Older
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
      "action": "project-use",
      "description": "Open a terminal in the project container",
      "scope": "project",
      "baseline": "project-member"
    },
    {
      "action": "platform-use",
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

`platform` is shown as "Server-wide" in the UI and applies to global
installations.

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

The terminal example above registers `app.terminal.project-use` (project) and
`app.terminal.platform-use` (platform).

## Reserved actions that Remote enforces

Two actions have a meaning that Remote enforces for the application:

| Action | Scope | Remote checks it before |
|---|---|---|
| `project-use` | project | opening the project installation's web route, loading its UI extension, calling its backend, and exposing its agent tools |
| `platform-use` | platform | the same, for a global installation |

`project-use` must have `scope: "project"` and `platform-use` must have
`scope: "platform"`. Any other scope for those two names fails validation.
Every other action name, including a bare `use`, is an ordinary action: it is
valid at either scope, and Remote does not check it before opening the
application. The application checks it itself (see
[Checking other actions in the backend](#checking-other-actions-in-the-backend)).

What a caller without the grant sees:

| Surface | Result |
|---|---|
| Web route, launch redirect, WebSocket | `403`. `401` when there is no signed-in user. |
| Backend call | `403` (`401` without a user). |
| UI extension listing | The installation is left out. No error. |
| Agent tools | The installation's tools are not offered. A tool call that is refused is answered as an agent access failure. |

Refusals and failures:
- Every refusal is the same answer.
- A permission that cannot be evaluated (an unregistered key, an unsupported
  scope, an unavailable store) is a refusal, never a grant.
- A route whose installed application is no longer in the catalog answers
  `404` and is never admitted.

Audit:
- Remote writes `application.open` for each web request to an installation
  whose application declares the matching reserved action.
- The entry records the actor, the application and instance ids, the scope, and
  the outcome (`application access denied` on refusal). Its target is the
  project for a project installation and the application (`application`, id =
  application id) for a global one, which has no project. Built-in workspace
  entries (`workspace.application.open`) use the same rule.
- That is one entry per proxied request, as for the built-in
  `workspace.application.open`.
- A backend describe or call, or an agent-tool call, that is refused writes
  `application.backend.denied` (a failure entry). It records the actor,
  application id, instance id, scope, `operation` (`describe` or `call`),
  `surface` (`backend` or `agent-tool`) and `reason` (`permission` for the
  reserved-action gate, `backend-access` for a `backend.access` refusal). A
  request with no actor (401) is audited with an empty actor.
- Targets: `application.open` targets the project for a project installation
  and the application for a global one. `application.backend.denied` always
  targets the application; a project installation also sets the entry's
  project id and `projectId` in Meta. Allowed calls are not audited,
  and neither is omitting an installation from the UI listing or from the
  agent tools offered to a turn.

Logging:
- A check that fails for a reason other than a plain denial (an unregistered
  key, an unsupported scope, an unavailable store) is still answered like a
  denial, and is also logged, for operators:
  `applications: permission evaluation failed: permission=app.<id>.<action> scope=<project|platform> project=<id> error=<error>`.
  Plain denials are not logged. An identical failure is logged once a minute,
  so a failing store does not flood the journal.
- At startup Remote logs
  `applications: registered <n> permission keys from <m> applications declaring permissions`.

When an application declares neither, access stays as it is today:
- a project member can use a project installation;
- any signed-in user can use a global installation;
- `backend.access` still applies.

The built-in workspace applications (`code-server`, `terminal`,
`file-manager`) keep their existing `workspace.*` checks. Moving them to
declared keys needs a policy migration and is a separate decision.

## Checking other actions in the backend

Every other action is checked by the application itself. Remote evaluates
the application's own keys for the signed-in user at the installation's scope,
and stamps the granted actions on `Request.Caller` (`Permissions`, `Can`).
Only this application's actions are listed, and administrators hold all of
them. Browser and agent calls get the same list. The code sample and wire
format are in
[15 — Application backends](15-application-backends.md#caller-permissions).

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

Editing rules:
- Only administrators can add or change `app.*` rules in a role.
- A rule already stored in the role may be carried unchanged through an edit
  by anyone allowed to edit it.
- A new inert rule cannot be added.

Source of truth:
- Remote stores no second copy of the manifest's permissions. The installed
  manifest is the source of truth.
- Stored packages are read again under the strict schema after an upgrade, so
  a stored manifest that happens to carry `permissions` activates them.

### Who holds an application key

Roles bring keys to members only if a rule says so, and the built-in `member`
role is seeded once, before any application is installed. It never contains
`app.*` rules. A member therefore holds an application key only through its
`baseline`, or through a role, assignment or binding an administrator adds. To
take a baseline grant away from every member, an administrator adds an explicit
deny rule to the `member` role.

## Administering an application

For administrators. Everything is in Settings → Permissions. Application keys
are listed under "Applications".

| Task | Steps |
|---|---|
| Deny an application to all members | Roles → edit the `member` role → under Applications set `app.<id>.<action>` to **Deny** → save. This covers every non-administrator who has no other platform role. A user with another platform role skips the `member` role, so add a **Deny** assignment for that user. |
| Let only some users in | Leave the key at its baseline `none` (or set the `member` role to **Deny**). Create a role with the key set to **Allow**, then bind it to each user at the installation's scope (Role bindings → Bind role). Or add an **Allow** assignment per user and scope (Assignments). A user's own **Allow** overrides a **Deny** on the `member` role. |
| Reinstall or update an application | Rules are kept while it is gone and show "Application not installed". They apply again when the same key is registered again. An update that drops an action does the same for that action. |
| Remove a stale rule | Roles → edit the role → "Application not installed" → Remove. For an assignment: Assignments → Remove. |

Notes:
- Only administrators can add or change `app.*` rules in roles.
- Among a user's own assignments and bound roles, a deny beats an allow. A user's own allow still overrides a deny on the `member` role.
- Administrators are never denied.

## For application authors: changing actions

- Never rename an action. A rename orphans every rule administrators wrote.
- Add the new action and keep the old one for at least one release.
- Describe the effect on existing rules in the upgrade notes.
- Remove the old action in a later release. Its rules become inert.

## Compatibility

- **Older Remote releases** reject `permissions` as an unknown field. The
  marketplace must not publish a version that uses it until the supporting
  Remote release is available. Manifests have no minimum-Remote-version field.
- **Stored legacy packages** decoded with the legacy schema never gain
  permissions.
- **Applications without `permissions`** behave exactly as before, with one
  exception: a non-built-in installation whose application is no longer in the
  catalog now answers 404 instead of being admitted.
- **Rollback.** An older Remote rejects unknown `app.` keys when it loads the
  persisted policy, so once an administrator has stored any `app.*` assignment,
  role rule, or binding, downgrading makes Remote fail to start ("init
  permissions"). Before a rollback, back up `permissions.json` and the
  permission audit log. With the new binary, remove every `app.*` assignment,
  role rule, and binding, and confirm that no `app.` key remains. Only then
  downgrade. Do not hand-edit a live policy to force an old binary to start.
- **Built-in applications** (`code-server`, `terminal`, `file-manager`) are
  unchanged. Their `workspace.*` checks still decide access.

## Not yet there

- The signed marketplace index does not carry `permissions`, so there is no
  consent step before a package is downloaded. Administrators see the list
  in the install dialog and on installed rows, after the package is fetched.
- No acknowledgement is asked when an update widens permissions.
- Removing a package does not offer to delete its rules.
- UI extensions do not receive the granted actions.
