# users

Administrators can invite users, choose roles and assign saved harness accounts.

## State

[`useUserDirectory`](hooks/useUserDirectory.ts) owns the loaded user list, pending requests, and errors for its mounted view. The server persists user records. Roles and bindings are managed through the permissions module.

[`useHarnessAssignments`](hooks/useHarnessAssignments.ts) loads saved account labels for the directory. One editor at a time submits the selected account IDs and list revision. The server checks ownership on save and again at run time.

## Interfaces

Use `useUserDirectory` for listing and mutating users. [`userApi.ts`](transport/http/userApi.ts) implements server requests for the directory.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
