# projects

Projects and their containers: creating projects, container controls and resource limits, variables, secrets, sharing, preview URLs, and project settings.

## State

[`ProjectSettingsRoute`](state/ProjectSettingsRoute.web.tsx) provides the selected project to settings tabs. [`useProjectSettingsState`](hooks/useProjectSettingsState.web.ts) loads settings and coordinates navigation. Workspace owns the live project list, while the backend owns containers, secrets, and sharing data.

## Interfaces

Use [`useProjectSettings`](hooks/useProjectSettings.web.ts) to read the route context. Dedicated hooks control containers, secrets, and shares via project HTTP clients under [`transport/http/`](transport/).

The Secrets page has two parts, both behind the `projects.secrets.manage` permission. In the code, "secrets" are the variables and "protected secrets" are the secrets.

- **Variables**, which agents can read: [`useProjectSecrets`](hooks/useProjectSecrets.ts). The unsaved draft lives in the route context, so it survives tab switches.
- **Secrets**, which agents can only use: [`useProtectedSecrets`](hooks/useProtectedSecrets.ts) lists, saves and deletes them, and the server never returns a value. [`useProtectedSecretForm`](hooks/useProtectedSecretForm.ts) holds the typed value only while the form is open; do not lift or persist that draft. [`useVariableReview`](hooks/useVariableReview.ts) gives the sidebar one dismissible notice with links to projects that have older variables. [`variableReviewStore`](state/variableReviewStore.ts) shares the notice between sidebar views. [`protectedSecretForm`](services/protectedSecretForm.ts) has the form's rules, and the server checks them again.

[User documentation](../../../../docs/02-user-guide/01-projects.md#open-project-settings).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
