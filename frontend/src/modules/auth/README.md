# auth

Owns the Remote session, first-run setup, sign-in, two-factor challenges, recovery codes, and Google sign-in settings.

## State

[`AuthProvider`](state/memory/AuthProvider.tsx) combines the server session from [`useAuth`](hooks/useAuth.ts) with the harness registry and publishes the gate state through [`AuthContext`](state/memory/AuthContext.ts). [`AuthGate`](ui/AuthGate.tsx) renders setup, sign-in, or waiting screens and loads the workspace once the gate opens.

## Interfaces

Read the session and gate through [`useAuthContext`](hooks/useAuthContext.ts), which exposes the implementation in [auth state](state/memory/useAuthContext.ts). Session and account security requests go through [`authApi.ts`](transport/http/authApi.ts) and [`securityApi.ts`](transport/http/securityApi.ts).

[User documentation](../../../../docs/02-user-guide/01-first-run-and-sign-in.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
