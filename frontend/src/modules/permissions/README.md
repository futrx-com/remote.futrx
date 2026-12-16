# permissions

Owns access control in the frontend. The administration screens manage roles, direct permission grants, and role bindings. Other screens read the signed-in user’s effective permissions. The server enforces access when an action is requested.

## State

[`permissionAdministration.ts`](state/memory/web/permissionAdministration.web.ts) creates the administration store and coordinates refreshes of definitions, roles, direct assignments, and bindings. The server persists changes.

[`PermissionLookupContext`](state/memory/web/PermissionLookupContext.web.ts) supplies the lookup adapter at app startup. Each [`useEffectivePermissions`](hooks/web/useEffectivePermissions.web.ts) consumer holds its own effective snapshot and refreshes it periodically, on window focus, or when permissions change.

## Interfaces

[`usePermissionAdministration`](hooks/web/usePermissionAdministration.web.ts) exposes administrative commands and the loaded collections. The [HTTP contract](transport/http/permissions.contract.md) describes the requests. Use [`useEffectivePermissions(projectId)`](hooks/web/useEffectivePermissions.web.ts) to decide which actions to show for a project, or omit the project for platform permissions. Missing results hide unavailable actions.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
