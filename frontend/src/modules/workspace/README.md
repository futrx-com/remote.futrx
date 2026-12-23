# workspace

The workspace shell around chats: the sidebar, command palette, search, navigation between chats and settings, and the live project and chat list from the workspace WebSocket.

## State

[`WorkspaceContext.tsx`](state/WorkspaceContext.web.tsx) composes the live workspace state and commands. [`workspaceStore.ts`](state/workspaceStore.ts) holds project and chat summaries from the [workspace socket](transport/workspaceApi.web.ts). Search surfaces have their own stores, and the URL selects the active chat or settings page.

## Interfaces

Use [`useWorkspaceContext`](hooks/useWorkspaceContext.web.ts) for navigation and workspace commands. [`WorkspaceLayout.tsx`](../../core/layouts/workspace/WorkspaceLayout.web.tsx) renders the sidebar and command palette around the route screens.

[User documentation](../../../../docs/02-user-guide/01-projects.md#use-the-sidebar).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
