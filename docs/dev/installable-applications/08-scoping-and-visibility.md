# Scoping and visibility

If a teammate cannot see an app that you can see, check the following
in order.

1. Has an administrator added the package to this server’s catalog?
2. Is an installed copy running for this project or across the server?
3. Does the user have access to the project and any required
   [app permissions](26-application-permissions.md)?
4. Does the current screen supply the right slot and context?

The app’s own visibility conditions can further narrow where it appears.

## Installation is the gate

Shipping an application in the catalog puts nothing on anyone's screen. An extension
loads for a user only when:

- the application is installed **globally**, or installed in a **project that user
  belongs to**, **and**
- that instance's status is **`running`**.

The browser never decides this. It asks `GET /api/applications/ui`, which
returns the list it is allowed to load; the catalog endpoint is not enough and
is not used for this purpose.

Because status matters, **Stop** is a real off switch: stopping an app removes
its UI, and starting it brings it back. Uninstalling drops it entirely. In the
browser that performed the action all three take effect without a page reload —
the host re-syncs after every lifecycle action.

Nothing is pushed to the other browsers. A tab that did not perform the action
re-syncs when it is brought back to the foreground, when an Applications
surface loads in it, and on its next page load — so a tab left open elsewhere
can go on drawing an app that has already been uninstalled, until one of those
happens.

## Install scope is render scope

Where an application is installed decides where its contributions may draw:

| Installed | Renders |
|---|---|
| globally | everywhere — every project, and outside them |
| in project P | only while the user is working inside P; nowhere otherwise |
| globally **and** in P | everywhere (the union wins) |

The extension does not choose this and cannot widen it. The backend reports the
scope of each install, the host records it before the entry module runs, and
`ExtensionRegistry` filters every contribution on every render.

## Where a global install lands

Installing at global scope does not always create a global instance. The
application's `globallyInstalledInsideContainers` field decides:

| `globallyInstalledInsideContainers` | A global install creates |
|---|---|
| `true` (default, also when omitted) | one ordinary **project** instance in every project that exists at that moment |
| `false` | one **global** instance in a dedicated `futrx-app-*` container |

With `true`, the global install is a bulk action, not a scope. Remote runs the
normal project install once per project, with the same name, env, port, and
bind address inputs, and what it leaves behind is indistinguishable from
installing the application in each project by hand:

- Each copy is a project instance. It is listed, started, stopped, upgraded,
  and uninstalled from its project, has its own generated secrets, and is
  absent from the global instance list.
- Each copy gets its own host port. A requested `externalPort` is only the
  starting point: the first copy takes it if it is free and the others take
  the next free ports after it.
- It renders by the *in project P* row above, not the *globally* row: there is
  no global instance, so nothing draws outside a project.
- A stopped project container is started, exactly as a project install does.
- A project that already holds the application is skipped, so repeating the
  install after a partial failure retries only the projects where it failed
  or is missing.
- A project created afterwards does not inherit the application. Run the
  global install again to add it there.
- One project failing does not stop the rest. The request then fails with one
  `project <id>: …` line per failed project, and the copies that did install
  stay installed.

The application still needs `global` in its `scopes` for the action to be
offered, but it does not need `project`: the per-project copies are placed
without consulting `scopes`.

With `false`, a global install is the single server-wide instance the rest of
this document calls *installed globally*.

The field only affects installs made from now on. An instance keeps the
placement it was installed with.

## What "in P" means

A project's extension belongs to **the time the user spends in that project**,
not to anything they can merely see from elsewhere. Two conditions must both
hold for a project install to render:

1. **The user is currently working inside a project that installed it.** This
   is the primary gate, and it applies to every surface. Open another project's
   chat, or no chat at all, and the extension is gone completely — including
   from its own project's sidebar row, which stays on screen the whole time.
2. **Where the surface belongs to a project of its own** — a project row, a
   chat header, a composer, that project's Applications page — it is one of
   those projects. This is what keeps an extension off *other* projects' rows while
   its own project is open.

**Surfaces that are explicitly global** — the server-wide Applications settings
page — are never reached by a project install, even while that project is
active.

### The active project

The "currently working in" signal is computed in one place,
`WorkspaceContainer.tsx`:

```
the project whose settings are open
  ↓ otherwise
the project owning the open chat
  ↓ otherwise
none
```

and pushed to the registry with `setActiveProject`. With no project active, no
project-installed extension renders anywhere.

## The rule, exactly

From `extensionContributionState.ts:isInScope`:

```
if (install.global)             → visible
if (context.scope === "global") → hidden
if (activeProjectId is null or not in install.projectIds) → hidden
if (context.projectId is set and not in install.projectIds) → hidden
→ visible
```

Then, and only then, the contribution's own `when` predicate runs. `when` is
the extension's choice; scope is not.

## Worked example

`ui-playground` installed globally, `ui-sandbox` installed in project *alpha*:

| Where the user is | Playground (global) | Sandbox (alpha only) |
|---|---|---|
| No chat open | sidebar header, search, both project rows | **nothing** |
| A chat in **alpha** | all five chrome slots | all five chrome slots |
| A chat in **beta** | all five chrome slots | **nothing** |
| Server-wide Applications page | its panel | nothing |
| Alpha's Applications page | its panel | its panel |

The sandbox is not merely absent from beta's chat header — it is absent from
alpha's own sidebar row too, for as long as the user is reading beta. Leaving a
project puts its extensions away entirely.

## Multiple installs of one application

The same application can be installed globally and in several projects at once. The
backend unions them into one entry:

```json
{ "application": { "id": "my-extension", … }, "global": true, "projectIds": ["p1", "p2"] }
```

The extension is loaded **once** and its contributions are scoped to that
union. `remote.install` reports the same record, so an extension can describe
its own reach:

```js
function describeInstall(remote) {
  const { global, projectIds } = remote.install;
  if (global) return "globally — visible everywhere";
  if (!projectIds.length) return "nowhere";
  return `in ${projectIds.length} project(s) — visible only there`;
}
```

## Membership

`GET /api/applications/ui` resolves the caller's visible projects with the
project service's own `ListVisible(email, isAdmin)`, so extension visibility
inherits project membership exactly. A project you are not a member of never
enters the list, so its extensions can never reach you — the frontend filter
never even sees them.

## Agent access

Agent capabilities use server-side installation and owner checks independently
of whether an extension is currently rendered. They require explicit backend
opt-ins and a running installation:

| Capability | Scope |
|---|---|
| `agentTurns` start/read | A project installation can target only its own project's chats; a global installation can target chats the captured owner currently has access to |
| `agentTools` in interactive turns | Eligible global installations and installations in the chat's project; a project copy wins over a global copy of the same app |
| `agentTools` in application-started turns | Only the installation that started the turn, with its accepted request ID and context |
| `background` recovery | Only installations already marked running; stopped copies remain stopped |

Current registration and project authority are rechecked on starts, reads, and
tool calls. `access: "admin"` also restricts agent tool calls to current
administrators. Remote stamps the caller and agent context; the application
still controls permissions for its own actions. See
[25 — Application agent runtime](25-application-agent-runtime.md).

## Changing scope mid-session

If an application goes from global to project-only (or the reverse) while the user is
signed in, the next sync re-records its visibility and **re-stamps
contributions already registered**. The extension is not reloaded; its existing
buttons simply narrow or widen. This is covered by
`extensionStore.test.ts:"re-recording visibility re-scopes contributions
already registered"`.

## Testing the rule

The behaviour is pinned by:

- `extensionStore.test.ts` — nine tests covering global, project, other
  project, no project, a project extension disappearing entirely while the user
  works elsewhere, the explicitly-global surface, the union case, re-scoping,
  and two extensions ordering in one slot.
- `internal/modules/applications/tests/ui_extensions_test.go` — the backend's aggregation:
  install scope reporting, the union of several installs, the membership
  boundary, and skipping stopped or UI-less applications.

To check it by hand, install the two fixtures at different scopes — see
[10 — Fixtures](10-fixtures.md).
