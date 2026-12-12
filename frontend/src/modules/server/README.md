# server

The Remote server itself: version and host information, self-updates, and reloading the page when a new frontend build is deployed.

## State

[`useSelfUpdate`](hooks/useSelfUpdate.ts) owns update status and is shared through the workspace provider. [`frontendBuildStore.ts`](state/memory/frontendBuildStore.ts) tracks the build stamp, and a [storage adapter](state/persistent/frontendBuildReloadStorage.ts) records reload attempts.

## Interfaces

Use [`useSelfUpdateContext`](hooks/useSelfUpdateContext.ts) for update controls or [`useServerInfo`](hooks/useServerInfo.ts) for host and version information. App starts [`useFrontendBuildSync`](hooks/useFrontendBuildSync.ts) to pick up a deployed frontend.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
