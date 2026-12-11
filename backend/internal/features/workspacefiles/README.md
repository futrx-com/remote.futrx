# Workspace files

## Owns

Reading files from a chat's workspace, and uploading files into it.

- **Opening a file.** A chat's workspace root is the nearest folder named
  `workspace` above the chat's working directory (or the directory itself).
  Downloads take a path relative to that root; `..` is collapsed, so it
  cannot climb above the root. Media-open takes the path the chat printed: a
  container path under `/workspace`, which maps onto the root, or an absolute
  host path inside it, optionally ending in `:line`, `:line:column`, or
  `#Lline`. Only images, video, audio, and PDF open inline, judged by
  extension.
- **Staying inside the workspace.** The store resolves symlinks and refuses a
  path that leaves the workspace, then opens through an `os.Root`, so a
  symlink swapped in after the check cannot redirect the open. It opens only
  regular files, nonblocking, and checks the opened descriptor again, so a
  named pipe or device can never block or leak a read.
- **The files gate.** Every chat file route first asks whether the actor may
  use the workspace files tool (`workspaceaccess.Files`) in the chat's project,
  or in chats outside a project, before the caller is read or the disk is
  touched. Then the caller must be able to see the chat: administrators see
  every chat, anyone else the chats outside a project and those in projects
  they are a member of.
- **Uploads.** Uploads use the tus resumable protocol. Creating an upload
  (POST) must name the chat in `Upload-Metadata` and pass the upload gate: a
  signed-in caller who can see the chat's project and may use the files tool
  there. That moment is audited (`workspace.file.upload`, target the chat,
  `bytes` the declared `Upload-Length`), because a finished upload has no
  request to attribute it to. Chunk and status requests are not gated again;
  they need the random upload ID only the creator was given. When an upload
  finishes, the service moves it into the chat's uploads folder (the chat
  service's `UploadTarget`: `<project workspace>/.uploads`, or `.uploads` in
  the chat's working directory outside a project). It never overwrites a file,
  and an upload that cannot be moved is discarded, since a finished upload
  cannot be resumed.
- **Without the auth service** every caller of the chat routes is treated as
  an administrator, and uploads skip the upload gate but still need a chat ID
  and are still audited. The files gate always applies.

## Storage

- Unfinished uploads live in `DATA_DIR/uploads/tmp` (mode 0700): tus writes
  each upload's chunks as its ID with an `ID.info` sidecar. Not `/tmp`, which
  is tmpfs on the host.
- A chat's uploads folder is created on demand (mode 0755) with a
  self-ignoring `.gitignore` (`*`), so uploads never show up in the workspace
  repository. Finished uploads are renamed in, or copied when the upload
  folder is on another filesystem, made 0644, and the folder, `.gitignore`,
  and file are given to uid and gid 1000000, root inside the container. A
  failed ownership change is only logged.
- The largest upload is `UPLOAD_MAX_BYTES` bytes, 10 GiB when it is unset or
  does not start with a positive integer. It is read as `fmt.Sscan` reads an
  integer, so `10GB` means 10 bytes.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/chats/{id}/media-open?path=...` | The image, video, audio, or PDF file inline |
| `GET` | `/api/chats/{id}/files/download?path=...` | The file as an attachment |
| any | `/api/chats/{id}/files`, `/api/chats/{id}/files/...` | Gated, then `404 {"error":"not found"}` |
| `OPTIONS`, `POST` | `/api/uploads` | tus discovery; create an upload |
| `HEAD`, `PATCH`, `GET`, `DELETE` | `/api/uploads/{uploadId}` | tus status, chunk, read, terminate |

The chat routes are registered as Go `ServeMux` patterns more specific than
the chat router's `/api/chats/`, so they win over it. Each answers in this
order:

1. The files gate, in plain text: 404 `404 page not found` for a chat that
   cannot be looked up, 403 `workspace access denied` for a refused check,
   and 503 `workspace unavailable` without the chat service.
2. 401 `authentication required` without a signed-in caller.
3. The chat lookup, as the chat API answers it: 403 `permission denied`,
   400 for an invalid chat ID, 404 `chat not found`, 403 with the message for
   a project the caller is not a member of, 500 otherwise.
4. 405 `method not allowed` for anything but `GET`.
5. The file: 400 for a bad path (`invalid path`, `path is required`, `path
   must be absolute`, `path is outside this chat workspace`, ...), 415 `file
   type cannot be opened in browser`, 404 `file not found`.

Media-open sets `Content-Type` from the extension, `Content-Disposition:
inline`, `X-Content-Type-Options: nosniff`, and a `Content-Security-Policy`
that lets the file load nothing but itself. Downloads set
`Content-Disposition: attachment` and `nosniff`. Both honour range requests.

Uploads: 412 without `Tus-Resumable` (except `GET` and `HEAD`); a POST
without a chat ID is 400 `upload missing chatId in Upload-Metadata`, a
refused gate is 403 `not a member of this chat's project`, and a failed chat
or membership lookup is 500 with its message. tus answers the rest, including
413 for an upload over the limit.

## Depends on

- `core/access` and `core/transport`: the signed-in caller and the actor
  permission checks are made for; JSON errors.
- `core/audit`: recording uploads.
- The chat service (`Chats`: `Get` and `UploadTarget`; `ChatAccess`: the
  caller's view of a chat), the project service (`Projects`: membership), and
  the workspace access feature (`WorkspaceAccess`: the files tool). The wiring
  (`internal/transport/transport.go`) builds the feature from the services and
  reads `UPLOAD_MAX_BYTES`.
- `github.com/tus/tusd/v2`: the tus protocol and its chunk file store.

## Known exceptions

- `internal/integration/hostfs/workspace_instructions.go` keeps its own copy
  of the secure open (`secureWorkspace`, `openRegular`) that `storage.Workspace`
  implements. `hostfs.ReadWorkspaceInstructions`, which reads a project's
  `AGENTS.md` for the run feature, has not migrated yet, and legacy code may
  not import a feature's `storage/`. Remove the copy when the instructions
  reader moves into a feature.
- The audit entry for an upload is written before tus validates the upload,
  so an upload tus then refuses, such as one over the size limit, is still
  recorded as a success.
