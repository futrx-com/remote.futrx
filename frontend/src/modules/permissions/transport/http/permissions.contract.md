# Permissions API

The permissions screen uses these endpoints to list permissions and manage
roles and assignments. Elsewhere in the app, the browser asks for the signed-in
user's effective permissions so it knows which controls to show. The server
checks permissions on every request. See the [Go handler](../../../../../backend/internal/transport/http/handlers/permissions_handler.go)
for the request and response types.

## Types (field names from `backend/internal/core/access/policy`)

All records carry json tags in Go (`policy/state.go`, `policy/definition.go`), so the
casing below is the wire casing: lowerCamelCase of the Go field names
(`ID` -> `id`, `UserEmail` -> `userEmail`, `RoleID` -> `roleId`).

| Type        | Fields                                                                                                                          |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------- |
| Scope       | `kind` ("platform" \| "project" \| "provider-account"), `id?` (platform takes no id; project id `^[a-z0-9][a-z0-9_-]{0,63}$`)   |
| Definition  | `key`, `description`, `scopes: ScopeKind[]`, `baseline` ("none" \| "admin" \| "project-member" \| "authenticated"), `delegable` |
| RoleRule    | `permission`, `effect` ("allow" \| "deny")                                                                                      |
| Role        | `id`, `name`, `description`, `rules: RoleRule[]`, `createdBy`, `createdAt`, `updatedAt`                                         |
| Assignment  | `id`, `userEmail`, `permission`, `effect`, `scope`, `createdBy`, `createdAt`                                                    |
| RoleBinding | `id`, `roleId`, `userEmail`, `scope`, `createdBy`, `createdAt`                                                                  |

The server assigns IDs and returns timestamps in Unix milliseconds.

## Reads

```
GET /api/admin/permissions/definitions  -> 200 { definitions: Definition[] }, 403 denied
GET /api/admin/permissions/roles        -> 200 { roles: Role[] }
GET /api/admin/permissions/assignments  -> 200 { assignments: Assignment[] }
GET /api/admin/permissions/bindings     -> 200 { bindings: RoleBinding[] }
```

Permission denials return 403. The browser handles them through the same
error path as other failed requests. Permission definitions come from the
server registry and are read-only.

## Writes

Create and duplicate both return **200**: the service does not report whether a
record already existed.

```
POST /api/admin/permissions/assignments
  body { userEmail, permission, scope: { kind, id }, effect }
  Upsert: same effect is a no-op, different effect updates. Returns the assignment. 200.

DELETE /api/admin/permissions/assignments
  ?userEmail=<email>&permission=<key>&scopeKind=<kind>&scopeId=<id>
  204, idempotent. scopeId is omitted for platform scope. There is no delete-by-id.

POST /api/admin/permissions/bindings
  body { userEmail, roleId, scope: { kind, id } }
  Idempotent. Returns the binding. 200.

DELETE /api/admin/permissions/bindings
  ?userEmail=<email>&roleId=<id>&scopeKind=<kind>&scopeId=<id>
  204, idempotent. scopeId is omitted for platform scope. There is no delete-by-id.

POST /api/admin/permissions/roles
  body { name, description, rules: [{ permission, effect }] }
  Server-assigned id. Returns the role. 200.

PUT /api/admin/permissions/roles/{id}
  body { name, description, rules }. Returns the role.

DELETE /api/admin/permissions/roles/{id}?unbind=true
  204 / 409 if bound and unbind not set. Deleting a missing role is 204.
```

## Error mapping (new routes only)

| Service error                                                                                 | Status |
| --------------------------------------------------------------------------------------------- | ------ |
| ErrActorRequired                                                                              | 401    |
| ErrDenied                                                                                     | 403    |
| ErrRoleNotFound                                                                               | 404    |
| ErrRoleInUse                                                                                  | 409    |
| ErrInvalidRole, ErrInvalidScope, ErrInvalidEffect, ErrUnknownPermission, ErrUserNotRegistered | 400    |
| malformed body or query                                                                       | 400    |
| anything else                                                                                 | 500    |

Gating happens inside `rbac.Service`: reads use `requireRead` (either
management permission), assignment and binding writes require
`permissions.assignments.manage`, role writes require `permissions.roles.manage`.
`GET /definitions` is gated by `Service.Definitions` with the same `requireRead`.

## Role validation

A role name must be 1–80 characters and unique regardless of case. A
description can be up to 500 characters. A role needs at least one rule, and
each rule needs a known permission and a valid effect. Each permission may
appear once per role. A role can be bound to a scope only if all its rules
support that scope.

## Actor decisions and provider-account targets

`GET /api/admin/permissions/effective[?projectId=<id>]` returns a JSON object
mapping registered permission keys to booleans for exactly that scope and the
current authenticated actor. It never returns management policy. Missing actors
receive 401, invalid project scope IDs receive 400. UI hints fail closed on
request errors and discard responses from earlier scopes.

`GET /api/admin/permissions/accounts` returns manager-only target records with
`provider`, `accountId`, `label`, and `scope: {kind: "provider-account", id}`.
Scope IDs have the form `provider:account`; both components match
`^[a-z0-9][a-z0-9_-]{0,63}$`. Empty account selection resolves the active saved
account, or the literal `default` when no saved default exists. Assignments and
role bindings use the same existing POST and DELETE contracts for this scope.
