# users

User management: listing users, inviting them, and assigning roles.

## State

[`useUserDirectory`](hooks/web/useUserDirectory.web.ts) owns the loaded user list, pending requests, and errors for its mounted view. The server persists user records. Roles and bindings are managed through the permissions module.

## Interfaces

Use `useUserDirectory` for listing and mutating users. [`userApi.ts`](transport/http/web/userApi.web.ts) implements server requests for the directory.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
