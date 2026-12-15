# Workspace file openers

Register a file opener to send a project file to an editor from the
workspace. Your callback receives the path and any requested line or
column. Return a URL when your editor can handle that file. Return
`null` to let another app try.

For an editor served from the project, pair the opener with a
[project web route](19-project-application-web-routes.md).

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

- [applications/f/file-manager/](https://github.com/futrx-com/remote-applications/tree/main/applications/f/file-manager/)
- [frontend/src/core/state/memory/openWorkspaceFile.ts](../../../frontend/src/core/state/memory/openWorkspaceFile.ts)
- [frontend/src/modules/chat/ui/ChatContainer.tsx](../../../frontend/src/modules/chat/ui/ChatContainer.tsx)
- [frontend/src/modules/applications/state/memory/extensionApi.ts](../../../frontend/src/modules/applications/state/memory/extensionApi.ts)
- [frontend/src/modules/applications/state/memory/extensionHost.ts](../../../frontend/src/modules/applications/state/memory/extensionHost.ts)
- [frontend/src/modules/workspace/constants/workspace.ts](../../../frontend/src/modules/workspace/constants/workspace.ts)
- [frontend/src/modules/applications/models/extension.ts](../../../frontend/src/modules/applications/models/extension.ts)
- [frontend/src/core/models/workspaceFiles.ts](../../../frontend/src/core/models/workspaceFiles.ts)
- [frontend/src/core/services/tests/fileService.test.ts](../../../frontend/src/core/services/tests/fileService.test.ts)
- [frontend/src/core/services/fileService.ts](../../../frontend/src/core/services/fileService.ts)
- [frontend/src/modules/chat/tests/services/workspaceLinkService.test.ts](../../../frontend/src/modules/chat/tests/services/workspaceLinkService.test.ts)
- [frontend/src/modules/chat/services/workspaceLinkService.ts](../../../frontend/src/modules/chat/services/workspaceLinkService.ts)
- [frontend/src/modules/applications/hooks/useWorkspaceFileUrl.ts](../../../frontend/src/modules/applications/hooks/useWorkspaceFileUrl.ts)
- [frontend/src/modules/chat/ui/header/WorkspaceActions.tsx](../../../frontend/src/modules/chat/ui/header/WorkspaceActions.tsx)
- [frontend/src/modules/chat/ui/markdown/Markdown.tsx](../../../frontend/src/modules/chat/ui/markdown/Markdown.tsx)
- [frontend/src/modules/chat/ui/markdown/inlineParser.tsx](../../../frontend/src/modules/chat/ui/markdown/inlineParser.tsx)
- [frontend/src/modules/chat/ui/messages/AttachmentPreviews.tsx](../../../frontend/src/modules/chat/ui/messages/AttachmentPreviews.tsx)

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

- [fileOpenerStore.ts](../../../frontend/src/core/state/memory/fileOpenerStore.ts) — Owns registration, project visibility, subscription notifications, and disposal.
- [resolveFileOpener.ts](../../../frontend/src/core/services/resolveFileOpener.ts) — Tries visible openers in registration order and logs callback errors before trying the next opener.
