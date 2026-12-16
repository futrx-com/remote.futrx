# Workspace tools

The chat header opens Browser and installed application actions and drawers,
including File Manager, Terminal, Git History, and Scheduled Tasks. Most are views over the same project workspace; Schedules is a
host-control-plane view whose runs return to the same chat.

## Tool map

```mermaid
flowchart TD
    Chat["Project chat"] --> Terminal["Terminal application drawer"]
    Chat --> Files["File manager"]
    Chat --> History["Git History application drawer"]
    Chat --> Browser["Browser application drawer"]
    Chat --> Apps["Installed application actions"]
    Chat --> Schedules["Scheduled tasks drawer"]
    Chat --> Upload["Attachments"]

    Terminal --> Workspace["/workspace"]
    Files --> Workspace
    History --> Repos["Git repositories under workspace"]
    Apps --> Workspace
    Upload --> UploadDir["/workspace/.uploads"]
    Schedules --> ScheduleStore["Host scheduled-task store"]
```

## Attachments

Files can be selected, dragged, or pasted into the composer. Uploads use the resumable tus protocol.

```mermaid
sequenceDiagram
    actor User
    participant UI as Composer
    participant Tus as Upload API
    participant Temp as Disk-backed chunk store
    participant Chat as Chat service
    participant WS as Project workspace

    User->>UI: Add one or more files
    UI->>Tus: POST metadata with chat ID and filename
    Tus->>Tus: Check session and project access
    Tus-->>UI: Random upload URL
    loop 5 MiB chunks
        UI->>Tus: PATCH chunk and offset
        Tus->>Temp: Append chunk
    end
    Tus->>Chat: Resolve stable project upload directory
    Tus->>WS: Move file to .uploads without overwrite
    UI->>UI: Add saved paths to prompt text
    UI->>WS: Send prompt referencing paths
```

Important behavior:

- Default maximum upload size is 10 GiB and can be changed with `UPLOAD_MAX_BYTES`.
- Chunks live under the application data directory, not RAM-backed `/tmp`.
- Final files are mode `0644` and owned by the container-mapped root user.
- `.uploads/.gitignore` ignores every attachment.
- Existing filenames are not overwritten.

## File manager

See the [File Manager architecture](https://github.com/futrx-com/remote-applications/blob/main/applications/f/file-manager/docs/architecture.md).

## Terminal

See the [Terminal architecture](https://github.com/futrx-com/remote-applications/blob/main/applications/t/terminal/docs/architecture.md).

## Git history

See the [Git History application](https://github.com/futrx-com/remote-applications/blob/main/applications/g/git-history/README.md).
Its drawer appears in a project chat once the workspace holds a repository,
and is checked again after each agent run through the `chat.run.finished`
extension event and `remote.ui.refreshVisibility()`.

## Scheduled tasks

See the [Scheduled Tasks workspace integration](https://github.com/futrx-com/remote-applications/blob/main/applications/s/scheduled-tasks/docs/architecture.md).

## Application web routes and workspace links

Project applications can declare a web port in their manifest. Remote exposes a
running installation at `<label>--<project>.<host>` after checking
project access. It selects the upstream port from the validated application
manifest, removes platform cookies before forwarding, and stops routing when
the application stops or is uninstalled. The `/apps/<project-slug>/<application-id>/` launch URL redirects to that origin. The application owns its browser UI,
file URL format, and any chat actions it contributes.

Workspace links in chat are inspected by the frontend. Supported media uses
the authenticated `media-open` route and opens in the in-app viewer. For other
files, an installed application's file opener can supply a URL with optional
line and column. Without one, the file downloads.

## Code map

- Upload handler: [`backend/internal/modules/workspacefiles/transport/uploads.go`](../../backend/internal/modules/workspacefiles/transport/uploads.go)
- File Manager application: [`applications/file-manager/`](https://github.com/futrx-com/remote-applications/tree/main/applications/f/file-manager/)
- Shared chat file retrieval: [`backend/internal/modules/workspacefiles/service/service.go`](../../backend/internal/modules/workspacefiles/service/service.go)
- Terminal application: [`applications/terminal/`](https://github.com/futrx-com/remote-applications/tree/main/applications/t/terminal/)
- Extension drawer host: [`frontend/src/modules/chat/ui/web/extensions/ExtensionDrawer.web.tsx`](../../frontend/src/modules/chat/ui/web/extensions/ExtensionDrawer.web.tsx)
- Git History application: [`applications/git-history/`](https://github.com/futrx-com/remote-applications/tree/main/applications/g/git-history/)
- Application web routes: [`backend/internal/modules/applications/transport/web.go`](../../backend/internal/modules/applications/transport/web.go)
- Schedules UI: [`applications/scheduled-tasks/ui/`](https://github.com/futrx-com/remote-applications/tree/main/applications/s/scheduled-tasks/ui/)
