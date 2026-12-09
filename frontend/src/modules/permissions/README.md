# permissions

The admin screens for access control: roles, direct permission grants, and role bindings.

## State

[`permissionAdministration.ts`](state/memory/permissionAdministration.ts) creates the administration store and coordinates refreshes of definitions, roles, direct assignments, and bindings. The server persists changes.

## Interfaces

[`usePermissionAdministration`](hooks/usePermissionAdministration.ts) exposes administrative commands and the loaded collections. The [HTTP contract](transport/http/permissions.contract.md) describes the requests. Other screens use the [RBAC module](../rbac/README.md) to read effective access.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

Layer rules are in [the frontend README](../../README.md#inside-a-module).
