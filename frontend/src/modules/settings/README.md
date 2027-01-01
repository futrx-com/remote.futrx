# settings

Per-user settings, such as the appearance theme, shared with the rest of the app through `UserSettingsContext`.

## State

[`UserSettingsProvider`](state/UserSettingsContext.web.tsx) loads the signed-in user’s settings and exposes the current values to descendants. [`appearanceThemeState.ts`](state/appearanceThemeState.web.ts) keeps the browser’s theme choice for initial paint.

`projectChats` in the settings holds the agent, model and options last chosen in each project. `projectChat` is the latest choice in any of them, for projects without their own.

[`textSizeState.web.ts`](state/textSizeState.web.ts) keeps the text size of this device and sets `--text-scale`, which the web build multiplies every font size by ([`postcss.config.cjs`](../../../config/web/postcss.config.cjs)). The mobile app follows the phone’s own text size instead.

## Interfaces

Use [`useUserSettingsContext`](hooks/useUserSettingsContext.web.ts) to read and update preferences. [`settingsApi.ts`](transport/settingsApi.web.ts) implements server reads and writes.

[User documentation](../../../../docs/02-user-guide/05-settings.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
