# harnesses

The agent harnesses Remote runs (Claude Code, Codex, and others): signing in to each provider, choosing accounts, and loading which models and options each harness supports.

## State

[`useHarnessAuthRegistry`](hooks/useHarnessAuthRegistry.ts) maintains provider snapshots and login action state. The auth provider mounts it and shares its result through the auth context. The shared capability catalog is consumed by the workspace and chat modules.

## Interfaces

The registry exposes managed login and account commands. [`harnessAuthApi.ts`](transport/http/harnessAuthApi.ts) implements server requests. Consumers read the mounted registry through the auth context.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
