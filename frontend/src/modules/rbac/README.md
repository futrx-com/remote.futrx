# rbac

Permission checks for the signed-in user. Answers "may I do this here?" so screens can hide actions; the server checks every action again.

## State

[`PermissionLookupContext`](state/memory/PermissionLookupContext.ts) supplies the lookup adapter at app startup. Each [`useEffectivePermissions`](hooks/useEffectivePermissions.ts) consumer holds its own effective snapshot and refreshes it periodically, on window focus, or when permissions change.

## Interfaces

Use `useEffectivePermissions(projectId)` for project-scoped UI decisions, or omit the project for platform permissions. Missing results hide unavailable actions. The [permissions module](../permissions/README.md) administers grants and supplies the HTTP adapter.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

Layer rules are in [the frontend README](../../README.md#inside-a-module).
