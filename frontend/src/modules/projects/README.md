# projects

Projects and their containers: creating projects, container controls and resource limits, secrets, sharing, preview URLs, and project settings.

## State

[`ProjectSettingsRoute`](state/ProjectSettingsRoute.web.tsx) provides the selected project to settings tabs. [`useProjectSettingsState`](hooks/useProjectSettingsState.web.ts) loads settings and coordinates navigation. Workspace owns the live project list, while the backend owns containers, secrets, and sharing data.

## Interfaces

Use [`useProjectSettings`](hooks/useProjectSettings.web.ts) to read the route context. Dedicated hooks control containers, secrets, and shares via project HTTP clients under [`transport/http/`](transport/).

[User documentation](../../../../docs/02-user-guide/01-projects.md#open-project-settings).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
