# Permissions

To decide who may act, identify the **actor**, **action** and **scope**.
For example, someone who can use an app in the research project may have
no access to the finance project. Check permission inside the service that
owns the operation, including calls from background jobs.

Use [`internal/core/access`](../../backend/internal/core/access/) for core
operations. For app-specific actions, see
[application permissions](installable-applications/26-application-permissions.md).
Administrators always pass the policy check.

## Vocabulary

| Term | Meaning |
| --- | --- |
| **Actor** | Who is acting: a human identified by normalized email, or the trusted system. Carried in `context.Context`; a missing actor is never the system. |
| **Resource / scope** | What the action applies to: `platform` or `project:<id>`. Matching is exact, so a platform record never applies to a project, and project A never applies to project B. |
| **Definition** | A registered action with a stable key, scope kinds, baseline and delegation policy. Core definitions come from code. The app catalog can also register declared `app.*` actions. |
| **Role** | A persisted bundle of `(permission, effect)` rules. Independent of `user.User.Role`. |
| **Assignment** | A direct `allow` or `deny` of one permission to one user at one scope. |
| **Binding** | Attaches a role to a user at a scope. Every rule in the role must support that scope kind. |
| **Baseline** | The code-owned rule used when nothing matches (`none`, `admin`, `project-member`, `authenticated`). It preserves access that predates the permission. |

## Data model

```go
// Actor: the principal making the request.   (actor.go)
Actor{Email string, system bool}

// Scope: what the action applies to.         (policy/definition.go)
Scope{Kind ScopeKind, ID string}

// Definition: a registered permission.   (policy/definition.go)
Definition{Key, Description, Scopes []ScopeKind, Baseline, Delegable bool}

// Role: a reusable bundle of rules — a template, not a user record.  (policy/state.go)
Role{ID, Name, Description, Rules []{Permission, Effect}}  // plus bookkeeping fields

// Assignment: one direct allow or deny.   (policy/state.go)
Assignment{UserEmail, Permission, Scope, Effect}           // plus bookkeeping fields

// RoleBinding: attaches a role to a user at a scope.   (policy/state.go)
RoleBinding{UserEmail, RoleID, Scope}                      // plus bookkeeping fields
```

A **Role** is a template; what a user holds comes from their **Bindings** and **Assignments**.

## Layout

```
core/access/policy       vocabulary and persisted records; imports no RBAC package
core/access/evaluator    pure Decide(definition, policy, facts, check); imports only policy
core/access              registry, ports, orchestration, mutations, audit; facade in vocabulary.go;
                         FileStore: permissions.json + audit log, imports only its subpackages and core/storage
core/access/handler      the /api/admin/permissions routes (accounts stay with the harness)
cmd/remote/permissions.go  permission registry, service wiring and project membership adapter
```

`Decide` does no I/O. `core/access` resolves the facts first (actor, administrator,
registered, and project membership when the decision needs it) from the
`IdentityDirectory` and `ProjectMembership` ports, loads the current policy on
every check (no caching), then calls `Decide`.

```mermaid
flowchart LR
    A["Registry + persisted policy + actor facts"] --> B["core/access resolves facts"]
    B --> C["evaluator.Decide (pure)"]
    C --> D["owning service"]
```

## Evaluation order

1. No actor: `ErrActorRequired`. Unregistered permission or unsupported scope:
   an error. Anything that cannot be resolved fails closed.
2. System actor: allow.
3. Administrator: allow.
4. Not a registered user: deny.
5. Any matching **deny** (assignment or bound role rule): deny.
6. Any matching **allow**: allow.
7. The definition's baseline.
8. Default deny.

`Require` returns the stable `ErrDenied` and never says which record decided.
The structured `Decision` is for logs and tests.

## Add a permission

1. Declare it in the owning service's `permissions.go`
   ([example](../../backend/internal/modules/project/service/permissions.go)). Default to
   `BaselineNone`; mark `Delegable` only if a holder may hand it on.
2. Add the group to `permissionDefinitions()` in
   [`cmd/remote/permissions.go`](../../backend/cmd/remote/permissions.go).
3. Enforce it. The service takes the narrow `Authorizer` port and binds the
   permission once in its constructor, after options are applied:

   ```go
   service.requireLifecycle = bind(service.authorizer, PermissionLifecycleManage)
   // ...
   if err := s.requireLifecycle(ctx, id); err != nil { return Meta{}, err }
   ```

   Authorize first, before any lookup. A service built without an authorizer
   must fail closed (the project default admits only the system actor).

Renaming a key needs a stored-record migration first.

## Supplying the actor

- The auth middleware attaches `UserActor(session.Email)` from the session only.
- Trusted internal work calls `ContextWithSystemActor(ctx)`.
- Every caller of `ContextWithSystemActor`, `SystemActor`, and `ContextWithActor`
  is allowlisted in
  [`architecture_test.go`](../../backend/internal/core/access/architecture_test.go);
  adding one puts it in review.

## Testing

See [`permissions_test.go`](../../backend/internal/modules/project/tests/permissions_test.go)
and [`membership_routes_test.go`](../../backend/internal/modules/project/tests/membership_routes_test.go)
for working examples. Attach an actor with:

```go
ctx := permission.ContextWithActor(context.Background(), permission.UserActor("member@example.com"))
```

- **allow**: inject `allowAllAuthorizer{}` for tests not about authorization.
- **deny**: inject `&recordingAuthorizer{err: permission.ErrDenied}` to verify denial and that no side effect runs.
- **administrator**: pass `permission.ContextWithSystemActor(ctx)` — the system actor is always allowed.
- **system and no actor**: a service without an injected authorizer admits only the system actor; an anonymous context returns `ErrActorRequired`.

Tests not about authorization can inject an allow-all Authorizer and ignore the permission path entirely.

## Delegation

`permissions.assignments.manage` and `permissions.roles.manage` (platform scope,
not delegable) gate policy changes. A non-administrator holding one may only
assign or bind what is `Delegable` **and** held by them at the same scope, and
checks run against the snapshot held under the store lock. Targets must exist
in the user directory. Idempotent mutations write and audit nothing.

## Composition and persistence

`main.go` builds auth, the adapters, then RBAC, then calls `newServices` with
both injected. Auth reads users through a view without removal cleanup (cleanup
needs the project service, which needs authorization, which needs auth);
`newServices` builds the user service that keeps cleanup.

`DATA_DIR/permissions.json` (schema-versioned, atomic writes) holds the policy;
`permission-audit.jsonl` records every mutation before it is published. At
startup an absent file is an empty policy; corruption or an unregistered key
refuses to start. Removing a user deletes their assignments and bindings.

## Architecture rules

[`architecture_test.go`](../../backend/internal/core/access/architecture_test.go)
asserts that policy imports no RBAC parent, the evaluator imports only policy,
core/access, file store included, imports only its subpackages and core/storage, the permission domain does not
import auth, user, project, chat, stores, or transport, enforcing services do
not import concrete auth, transport, or stores, only allowlisted files mint
actors, and nothing creates a permission definition at runtime. The one allowed
exception is `ReplaceApplicationDefinitions` (on `Registry` and `Service`),
named in an allowlist in that test. Only that function may store the overlay.
`ContextWithActor` is also allowlisted for the application agent tools, which
act as the user an agent grant was issued to.

## Application permissions (`app.` overlay)

Installed applications declare permissions in their manifest
([26 — Application permissions](installable-applications/26-application-permissions.md)).
They reach the registry as an overlay beside the code-owned definitions.

- The reserved prefix is `app.`. Code-owned definitions may not use it, and the
  overlay may hold nothing else. Overlay keys are non-delegable, project or
  platform scope only, and may not duplicate a code-owned key.
- The single runtime mutation is `ReplaceApplicationDefinitions`. It swaps the
  whole overlay atomically, validates everything first, and changes nothing on
  error. It takes no actor: it is a composition-time operation, called by
  `main.go` at boot (before the server starts serving) and by the applications
  service after each catalog change. The applications service runs "list
  catalog, map to definitions, replace" under one lock so the older listing
  cannot overwrite a newer one. It records `application.permissions.replaced`.
- Mapping manifest to definition lives in `modules/applications`, because
  `core/access` must not import that feature.

### Inert rules

A stored rule or assignment can name an `app.` key that is no longer
registered, because the application was removed or dropped the permission.

| Case | Behaviour |
|---|---|
| Load | Tolerated for `app.` keys only, and for an `app.` key applied at a scope kind it no longer supports. Any other unknown key or scope still refuses to start. |
| Evaluation | Fails closed. The unregistered key returns `ErrUnknownPermission`, and enforcing code treats any error for an application key as a denial. |
| Editing a role | A stale rule is accepted only when carried unchanged from the stored role. A new one is rejected. |
| Who may add or change `app.` rules | Administrators only. A delegated holder of `permissions.roles.manage` is refused, which keeps application keys non-delegable even in roles without bindings. |
| Removal | Stale assignments and rules stay removable. |
| Return | If the key is registered again, the rule applies again. |
| Settings | Shown as "Application not installed". |

Each backend call evaluates the reserved-action check (`project-use` or
`platform-use`) plus one check per declared action of the installation's
scope, and each evaluation loads the full policy state.
Batching them on one snapshot is a known follow-up.

The member role is seeded once, before the overlay exists, so it never holds
`app.` rules. Members get application keys through the baseline, or through
rules an administrator adds.

## Integrated capabilities and administration

The canonical policy API is `/api/admin/permissions/*`, with lowercase JSON
fields. It includes definitions, roles, assignments, bindings, `accounts`
(manager-only account targets), and `effective` (the current actor's decisions
at platform scope or `?projectId=<id>`). Effective decisions never expose policy
records or another actor's decisions. The frontend uses
`usePermissionAdministration` for policy edits and `useEffectivePermissions`
for action hints; services always enforce authorization again.

The registry now also owns project and host-chat creation, project-chat creation
and forks, project controls/secrets, workspace files/Git/browser/Terminal, IDE
access (both in the [workspace access feature](../../backend/internal/modules/workspaceaccess/README.md)),
provider account management and provider account use. The current
Code Server and Terminal application gateway gates launch redirects, direct
requests and WebSocket admission. Preview access to their ports (8842 and 8843),
and browser ports (6080 and 9222), uses the same permissions and cannot use public
preview grants to bypass those checks. Project membership remains required.
The removed core host shell and core scheduler are not restored.

## Provider account grant provisioning and rollback

`agents.account.use` has **no code baseline**. Members receive it from the
built-in `member` role (below); users with another platform role, and every
user once that rule is removed, need explicit assignments or role bindings for
exact `provider-account` scopes such as `claude:work`, `codex:team`,
`withclaude-minimax:team`, `kimi:default`, or `antigravity:default`. Administrators retain
recovery access. Every registered
provider follows the same account policy, independently of its harness.
Claude, Codex, and the `withclaude-*` and `withcodex-*` harnesses support
saved accounts; Kimi and Antigravity use
their default login. `default` means the provider's existing login when no
saved default exists; Antigravity's default is the Google login made in Remote's harness settings.
When a saved active account exists, an empty account selection resolves to that
account's ID and requires its grant; granting `default` does not grant every
account. A denied explicit account never falls back to another login. Denies
continue to outrank member grants under the canonical evaluator's existing
administrator recovery rule. The administration form lists available account
scopes and accepts validated scope identifiers.

Account checks apply to chat selection, prompt admission, each run/retry, and
credential acquisition or provider launch. The `withclaude-*` and
`withcodex-*` harnesses resolve and authorize the active saved account under
the credential lock before releasing its key.
Raw login status requires account-management permission; normalized HTTP and
WebSocket snapshots and quota responses expose only authorized accounts.

### Built-in member role

Startup seeds a `member` role once per installation, like the `admin` role. It
allows every permission whose baseline admits members plus `agents.account.use`.
It is never bound: the evaluator applies it to every registered non-admin who
holds no other platform-scope role, at whatever scope a check names. Project
allows still require project membership, and provider-account allows cover every
account, including ones connected later. It is evaluated after the user's own
assignments and bindings and before the code baseline, so:

- a user's own allow or deny overrides it (per-user exceptions);
- setting a rule to Deny removes that permission from all members;
- removing a rule (Inherit) falls back to the code baseline;
- deleting the role is permanent and returns members to the baselines alone.

Binding the member role is rejected. Choosing "member" in Settings → Users
unbinds the user's custom platform roles. To restrict account access, set
`agents.account.use` to Deny on the member role and grant accounts per user.
Inventory scheduled-task owners who hold custom platform roles: they need
explicit account grants. Current Scheduled Tasks
remain an application: the platform revalidates its captured owner and membership
at execution, and prompt/credential admission checks that owner's account grant.
Audit entries correlate application instance/request, run, project and account.

An older binary does not recognize these permission keys or the
`provider-account` scope and can refuse to load the persisted policy. Before a
rollback, back up the policy and its mandatory mutation audit, then remove newer
assignments/bindings and affected role rules using a binary that understands
them. Confirm that every remaining key and scope exists in the target binary.
Do not hand-edit a live policy or weaken validation to force an old binary to
start. Restoring an older policy snapshot also discards subsequent revocations;
reconcile those revocations before restoration. Application-declared `app.*`
keys carry the same hazard; see Compatibility in
[chapter 26](installable-applications/26-application-permissions.md).

## Audit contracts

The operational trail is separate from `permission-audit.jsonl`. Operational
recording is best effort: storage failure is logged and does not reject an
otherwise valid business operation. Permission mutations retain the foundation's
required audit-before-publication contract: failure rejects the policy mutation.
Operational audit filtering and export support actor, action, target, time and
project. Instrumentation records identifiers and outcomes rather than prompt
content or credential bytes; agent/account errors use fixed audit messages.

Application permissions add `application.backend.denied` (any refused backend or
agent-tool call, by permission or `backend.access`, including a request with no
actor, recorded with an empty actor; allowed calls are not audited; target is
the application, with the project id on the entry for project installations) and
record `application.open` against the project, or against the application for a
global installation. Evaluation failures of `app.` keys are logged, not
audited. See
[chapter 26](installable-applications/26-application-permissions.md).

## Known limitations

- Existing WebSockets are not terminated when a grant is revoked. New requests
  and subsequent handshakes re-evaluate current policy. An active editor or shell
  session can continue until its connection ends.
- Upload capability and membership are checked at admission. Existing tus upload
  IDs retain the upstream in-flight upload behavior; chunk requests are not
  retroactively revoked.
- Handler-level administrator gates still apply ahead of some service checks.
- Project existence is not validated when assigning at `project:<id>`.
- Permission hints in the frontend refresh on focus, mutations and a 30-second
  interval. They are not an enforcement boundary.
