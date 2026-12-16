# Workspace file openers

## Opening a workspace file through an extension

[`remote.files.registerOpener`](06-extension-api.md)
registers a synchronous `(request) => string | null` callback. The request has
`cwd`, `path`, and optional positive `line` and `column` numbers. The application
builds its URL and handles editor-specific file-position syntax.

The extension host keeps the opener's allowed project IDs in sync with running
installs and removes it on unload. A global install alone does not supply a
project ID, so it does not create a global file opener. One callback is kept per
application. Registering another replaces it. Across eligible applications,
the first nonempty returned URL wins in registry iteration order; there is no
priority field or user-facing editor selection. Returning `null` or throwing
allows the next opener to be tried; exceptions are logged.

The optional [File Manager application](https://github.com/futrx-com/remote-applications/blob/main/applications/f/file-manager/README.md)
uses `remote.files.open` with the drawer's project and chat context. Supported
media opens in the shared viewer, text/code files use a matching opener, and
other files download. Registering only an opener is sufficient; no header
button is required.

Markdown and attachments use the same opener registry independently of File
Manager. The workspace-link parser carries `:line[:column]`, translates eligible
host paths into `/workspace/...`, and rejects paths outside the workspace.
The destination HTTP route enforces filesystem containment and membership.

## Source and verification

- [applications/file-manager/](https://github.com/futrx-com/remote-applications/tree/main/applications/f/file-manager/)
- [frontend/src/core/state/memory/openWorkspaceFile.ts](../../../frontend/src/core/state/memory/web/openWorkspaceFile.web.ts)
- [frontend/src/modules/chat/ui/web/ChatContainer.tsx](../../../frontend/src/modules/chat/ui/web/ChatContainer.web.tsx)
- [frontend/src/modules/applications/state/memory/extensionApi.ts](../../../frontend/src/modules/applications/state/memory/web/extensionApi.web.ts)
- [frontend/src/modules/applications/state/memory/extensionHost.ts](../../../frontend/src/modules/applications/state/memory/web/extensionHost.web.ts)
- [frontend/src/modules/workspace/constants/workspace.ts](../../../frontend/src/modules/workspace/constants/workspace.web.ts)
- [frontend/src/modules/applications/models/extension.ts](../../../frontend/src/modules/applications/models/extension.ts)
- [frontend/src/core/models/workspaceFiles.ts](../../../frontend/src/core/models/workspaceFiles.ts)
- [frontend/src/core/services/tests/fileService.test.ts](../../../frontend/src/core/services/tests/web/fileService.web.test.ts)
- [frontend/src/core/services/fileService.ts](../../../frontend/src/core/services/web/fileService.web.ts)
- [frontend/src/modules/chat/tests/services/workspaceLinkService.test.ts](../../../frontend/src/modules/chat/tests/services/web/workspaceLinkService.web.test.ts)
- [frontend/src/modules/chat/services/workspaceLinkService.ts](../../../frontend/src/modules/chat/services/web/workspaceLinkService.web.ts)
- [frontend/src/modules/applications/hooks/useWorkspaceFileUrl.ts](../../../frontend/src/modules/applications/hooks/web/useWorkspaceFileUrl.web.ts)
- [frontend/src/modules/chat/ui/web/header/WorkspaceActions.tsx](../../../frontend/src/modules/chat/ui/web/header/WorkspaceActions.web.tsx)
- [frontend/src/modules/chat/ui/web/markdown/Markdown.tsx](../../../frontend/src/modules/chat/ui/web/markdown/Markdown.web.tsx)
- [frontend/src/modules/chat/ui/web/markdown/inlineParser.tsx](../../../frontend/src/modules/chat/ui/web/markdown/inlineParser.web.tsx)
- [frontend/src/modules/chat/ui/web/messages/AttachmentPreviews.tsx](../../../frontend/src/modules/chat/ui/web/messages/AttachmentPreviews.web.tsx)

The included unit tests verify decisions and generated requests/commands.
No live container installation, authenticated browser flow, or QA deployment
was performed for this split.

## What to verify

Tests check media/application/download classification, registered file-link
resolution and download fallback. Multiple opener
ordering/replacement is documented from implementation review rather than
exhaustively tested. Verify Markdown, attachments and Files while switching
projects; test an opener-only extension in the Files drawer separately.

### Responsibility boundaries

- [fileOpenerStore.ts](../../../frontend/src/core/state/memory/web/fileOpenerStore.web.ts) — Owns registration, project visibility, subscription notifications, and disposal.
- [resolveFileOpener.ts](../../../frontend/src/core/services/web/resolveFileOpener.web.ts) — Tries visible openers in registration order and logs callback errors before trying the next opener.
