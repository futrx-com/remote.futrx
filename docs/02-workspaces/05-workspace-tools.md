# Workspace tools

Apps give people and agents tools inside the same project. If an agent
collects public prices, you can step into its browser, review the report in
Files, and schedule the next check without transferring files to another
computer.

## Tool map

| What you need | Open | What teammates share |
| --- | --- | --- |
| Visit a website or sign in while the agent waits | [Browser](../03-platform/06-previews-and-browser.md#browser-application-architecture) | The project browser session and its sign-ins |
| Find a report, image or spreadsheet | [File Manager](#file-manager) | The project's folders and saved files |
| Run a command or inspect a process | [Terminal](#terminal) | The same running project container |
| Edit a text file in a browser | Code Server | Changes to the same project files |
| Compare saved revisions | [Git History](#git-history) | The repository and current working files |
| Repeat a task later | [Scheduled Tasks](06-scheduled-tasks.md) | The results in the original chat |

Open a project chat to see available tools. If one is missing, check the
project's **Applications → Available** list and install it. An administrator
can add a missing app under **Settings → Applications → Marketplace**.
Check the app is running and that your account has access. See the [app
directory](https://remote.futrx.com/apps/) for examples.

## Attachments

Select a file, drag it into the composer or paste it. Wait for the upload
to finish before sending your request. The agent receives a path inside
`/workspace/.uploads`. Other people with project access can read that file
even if you delete the chat. The upload uses the resumable tus protocol.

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

### Upload limits and storage

- Default maximum upload size is 10 GiB and can be changed with `UPLOAD_MAX_BYTES`.
- Chunks live under the application data directory, not RAM-backed `/tmp`.
- Final files are mode `0644` and owned by the container-mapped root user.
- `.uploads/.gitignore` ignores every attachment.
- Existing filenames are not overwritten.

## File manager

Open **Files** and search by filename. Open a supported image or video in the viewer, or choose an installed editor for a text file. You can also save a whole folder to your device.

See the [File Manager architecture](https://github.com/futrx-com/remote-applications/blob/main/applications/f/file-manager/docs/architecture.md).

## Terminal

Open **Terminal** from a project chat to work in the same container as your agent. Check the working directory before running a command. Changes affect other project members. Record tools you need after an upgrade in [setup.sh](../04-operations/09-deployment-and-operations.md#restoring-project-tools).

See the [Terminal architecture](https://github.com/futrx-com/remote-applications/blob/main/applications/t/terminal/docs/architecture.md).

## Git history

Choose the repository and inspect changes before switching versions. Switching changes everyone’s working files. Ask teammates to finish edits first. See [Git history and restore](../02-user-guide/08-git-history-and-restore.md).

See the [Git History application](https://github.com/futrx-com/remote-applications/blob/main/applications/g/git-history/README.md).
Its drawer appears in a project chat once the workspace holds a repository,
and is checked again after each agent run through the `chat.run.finished`
extension event and `remote.ui.refreshVisibility()`.

## Scheduled tasks

Use the clock in the original chat to check the next run or pause a task. See the [delivery rules](06-scheduled-tasks.md) and [Scheduled Tasks workspace integration](https://github.com/futrx-com/remote-applications/blob/main/applications/s/scheduled-tasks/docs/architecture.md).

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
- File Manager application: [`applications/f/file-manager/`](https://github.com/futrx-com/remote-applications/tree/main/applications/f/file-manager/)
- Shared chat file retrieval: [`backend/internal/modules/workspacefiles/service/service.go`](../../backend/internal/modules/workspacefiles/service/service.go)
- Terminal application: [`applications/t/terminal/`](https://github.com/futrx-com/remote-applications/tree/main/applications/t/terminal/)
- Extension drawer host: [`frontend/src/modules/chat/ui/extensions/ExtensionDrawer.tsx`](../../frontend/src/modules/chat/ui/extensions/ExtensionDrawer.tsx)
- Git History application: [`applications/g/git-history/`](https://github.com/futrx-com/remote-applications/tree/main/applications/g/git-history/)
- Application web routes: [`backend/internal/modules/applications/transport/web.go`](../../backend/internal/modules/applications/transport/web.go)
- Schedules UI: [`applications/s/scheduled-tasks/ui/`](https://github.com/futrx-com/remote-applications/tree/main/applications/s/scheduled-tasks/ui/)
