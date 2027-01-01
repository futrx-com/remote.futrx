# users

Administrators can invite users, choose roles and assign saved harness accounts.

## State

[`useUserDirectory`](hooks/useUserDirectory.web.ts) owns the loaded user list, pending requests, and errors for its mounted view. The server persists user records. Roles and bindings are managed through the permissions module.

[`useHarnessAssignments`](hooks/useHarnessAssignments.ts) loads saved account labels for the directory. One editor at a time submits the selected account IDs and list revision. The server checks ownership on save and again at run time.

[`displayNameStore`](state/displayNameStore.ts) keeps the names people chose, by email, for as long as the app is open. Addresses wanted in the same render share one request.

## Interfaces

Use `useDisplayName` to show a person by name wherever only their email is known; it returns nothing for someone without one. `saveOwnDisplayName` changes the signed-in user's.

Use `useUserDirectory` for listing and mutating users. [`userApi.ts`](transport/userApi.web.ts) implements server requests for the directory.

[User documentation](../../../../docs/02-user-guide/05-settings.md#users).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
