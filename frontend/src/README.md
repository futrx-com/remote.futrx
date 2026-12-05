# Frontend source layout

```
src/
  main.tsx, index.css
  app/             composition: App.tsx, router.tsx (every route), AuthGate.tsx
    providers/     app-wide providers (AppProviders, ConfirmProvider)
    layouts/       route layouts: workspace shell, global settings, project settings
  pages/           route-level views, referenced from app/router.tsx
    chat.tsx
    settings/      one file per global settings tab
    projects/settings/   one file per project settings tab
  modules/<name>/  domain slices: api, components, hooks, services, models,
                   stores, context, ports, config, tests (only what it needs)
  core/            app-wide infrastructure, no domain knowledge
    api/           HTTP client, errors, WebSocket/tus/service-worker transport
    config/        routes, runtime, storage keys, timing and other constants
    errors/        error helpers
    hooks/         generic hooks (shortcuts, dismissal, relative time, viewport)
    rbac/          permission types and app-wide permission checks
                   (useEffectivePermissions, PermissionLookupContext)
    models/        universal types (shortcut chords, text-match spans)
    utils/         formatting, math, text matching, browser storage, diffing
  ui/              presentational primitives (Modal, Field, icons, AppShell, …)
  test-utils/      the test import alias loader and repository-wide checks
```

Dependencies point downward: `app` → `pages` → `modules` → `core`/`ui`.
`core/` and `ui/` never import from `modules/`, `pages/` or `app/`.

| Module | Owns |
| --- | --- |
| `chat` | the chat thread, composer, messages, tool calls, browser and history drawers, file opening |
| `workspace` | sidebar, search, command palette, URL navigation |
| `projects` | projects and their containers |
| `settings` | user preferences |
| `auth` | sign-in, two-factor and session security |
| `agents` | harness sign-in and the agent capability catalog |
| `applications` | installable applications, global and per project |
| `extensions` | application-provided UI contributions and their slots |
| `permissions` | role, assignment and binding administration |
| `audit` | the audit log |
| `usage` | token usage and plan quotas |
| `email` | SMTP settings |
| `notifications` | web push |
| `server` | server info, self-update and frontend build sync |
| `users` | the user directory |

Imports use the `@/` alias from `src/`, for example
`@/modules/chat/hooks/useChat.ts` or `@/core/api/apiRequest.ts`. Tests sit in
a `tests/` folder beside the code they cover.
