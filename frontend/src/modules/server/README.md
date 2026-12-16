# server

The Remote server itself: version and host information, self-updates, and reloading the page when a new frontend build is deployed.

## State

[`useSelfUpdate`](hooks/web/useSelfUpdate.web.ts) owns update status and is shared through the workspace provider. [`frontendBuildStore.ts`](state/memory/web/frontendBuildStore.web.ts) tracks the build stamp, and a [storage adapter](state/persistent/web/frontendBuildReloadStorage.web.ts) records reload attempts.

## Interfaces

Use [`useSelfUpdateContext`](hooks/web/useSelfUpdateContext.web.ts) for update controls or [`useServerInfo`](hooks/web/useServerInfo.web.ts) for host and version information. App starts [`useFrontendBuildSync`](hooks/web/useFrontendBuildSync.web.ts) to pick up a deployed frontend.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
