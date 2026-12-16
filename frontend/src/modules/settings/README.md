# settings

Per-user settings, such as the appearance theme, shared with the rest of the app through `UserSettingsContext`.

## State

[`UserSettingsProvider`](state/memory/web/UserSettingsContext.web.tsx) loads the signed-in user’s settings and exposes the current values to descendants. [`appearanceThemeState.ts`](state/persistent/web/appearanceThemeState.web.ts) keeps the browser’s theme choice for initial paint.

## Interfaces

Use [`useUserSettingsContext`](hooks/web/useUserSettingsContext.web.ts) to read and update preferences. [`settingsApi.ts`](transport/http/web/settingsApi.web.ts) implements server reads and writes.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
