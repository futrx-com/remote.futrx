# Workspace access

## Owns

Whether the signed-in user may use a workspace tool or open the IDE, and the
permissions that decide it:

- The workspace tools: `terminal`, `files`, `git`, and `browser`. Each has a
  project permission, `workspace.<tool>.use`, checked at the project's scope
  (project members hold it by baseline), and a host permission,
  `workspace.host<tool>.use`, for chats outside any project, checked at
  platform scope (every registered user holds it by baseline, because those
  chats always offered the tools). `RequireTool` picks the project key when it
  is given a project and the host key otherwise. A name that is not one of
  these tools is refused with `rbac.ErrUnknownPermission`.
- The IDE: `workspace.ide.open` in a project and `workspace.hostide.open`
  from a chat outside any project, with the same scopes and baselines.
  `RequireIDE` checks them.
- The ten permission definitions, which the composition root registers
  through `PermissionDefinitions`. Every one is delegable. Stored policy names
  these keys, and a stored key that is not registered stops the server from
  starting, so the keys never change. That is also why the `git` keys stay
  registered: they guard nothing since Git History became an application whose
  backend answers project members.

The service stores no policy and mints no actors. It reads the actor from the
context and asks the `Authorizer` it was built with, the permission service
in production. Without one it fails closed, in two different ways that
predate this feature: the tools are denied to everyone with `rbac.ErrDenied`,
while the IDE falls back to `rbac.SystemOnlyAuthorizer`, which admits only
trusted system work. A nil `*Service` behaves the same way, so a consumer that
was never given one denies too.

## Storage

None. Policy lives with the permission service (`internal/core/access`).

## Routes

None of its own. Other parts of the server call the service before they act:

| Caller | Check |
| --- | --- |
| Workspace middleware (`/api/chats/{id}/files…`, `/api/chats/{id}/media-open`) | Files, in the chat's project or on the host; 403 "workspace access denied" |
| Chat uploads (`accessGate.CanUploadToChat`) | Files, in the chat's project or on the host |
| Preview forward-auth (`/auth/verify` for ports 8842, 8843, 8844, and 9222) | The IDE, terminal, files, or browser in the preview's project |
| Applications web access (Code Server, Terminal, File Manager) | The IDE, terminal, or files in the instance's project; the file manager falls back to host files outside a project |
| Project container apps (`ListContainerApps`) | Browser in the project |

## Depends on

- `internal/core/access`: the check, scope, and definition vocabulary, the
  `SystemOnlyAuthorizer` fallback, and, through the wiring, the permission
  service that decides.
- The wiring (`internal/service/services.go`) builds one `Service` over the
  permission service and hands it to the access verifier, the applications
  service, and transport (`Services.WorkspaceAccess`). The project service
  builds its own from the authorizer it was given, so its browser check
  always uses the same policy as its other checks. `cmd/remote/main.go`
  registers `PermissionDefinitions` with the rest of the permission catalog.
