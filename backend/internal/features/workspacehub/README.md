# Workspace hub

## Owns

The live list of chats and projects in the sidebar. Its frontend pair is
`frontend/src/modules/workspace`, whose workspace store applies the snapshot
and events; the end-to-end flow is in
[API and realtime](../../../../docs/03-platform/08-api-and-realtime.md).

- The `Hub`: an in-process fan-out of workspace events (`chat.upsert`,
  `chat.delete`, `project.upsert`, `project.delete`). Writers publish to it as
  soon as a change is stored. Each subscriber gets a buffer of
  `SubscriptionBuffer` events; publishing never waits, and a subscriber that
  falls that far behind is dropped and its channel closed, so its socket ends
  and the browser reconnects to a fresh snapshot.
- Each caller's `Feed`: `Open` subscribes first and then reads every chat and
  project, so no change stored in between is missed. Administrators see
  everything. Anyone else sees the projects they are a member of, the chats in
  those projects, and chats outside any project; a project whose membership
  check fails is left out. Live events are filtered the same way:
  `project.upsert` is checked on its own `AccessCheckTimeout` context and
  passes for members, and is rewritten as `project.delete` for a project the
  caller could reach before but no longer can. `chat.upsert` passes for loose
  chats and chats in a project the caller can reach. `project.delete`,
  `chat.delete` (which carries no project), and unknown types always pass.
- Who may see what: the service takes the caller and decides; the handler
  only reads who is calling from the auth middleware's record.

Nothing is persisted. Events live only in subscriber buffers, and a
reconnecting browser starts again from a snapshot.

## Routes

| Path | Purpose |
| --- | --- |
| `/ws/workspace` | WebSocket: one `workspace.snapshot` message, then live events |

The snapshot is `{"type":"workspace.snapshot","chats":[...],"projects":[...]}`.
Upserts carry the chat or project under `chat` or `project`; deletes carry its
`id`. If the snapshot cannot be read, the socket sends
`{"message":"...","type":"error"}` and closes.

The handshake answers 401 without a session and 403 for a browser origin
other than the server's own (gorilla's same-origin check, through the
server's shared upgrader). The server pings every `PingInterval`, gives each
write `WriteTimeout`, and closes the socket on a browser message larger than
`MaxMessageBytes`; it ignores everything else the browser sends.

## Depends on

- `core/access` and `core/transport`: the signed-in caller.
- The chat and project services, through the `ChatLister` and
  `ProjectReader` the service declares: the snapshot lists, and project
  membership. The wiring (`internal/service/services.go`) passes in the
  services themselves, so the snapshot marks running chats as the chat API
  does.
- The publishers: `internal/service/notifying_repositories.go` wraps the chat
  and project repositories and publishes to the `Hub` after each stored
  change, and the run hub republishes a chat when it starts or stops running.
  `services.go` builds the `Hub` before those repositories, and the `Service`
  once the chat and project services exist.
- `internal/transport/transport.go` mounts the handler, and the server passes
  it the shared WebSocket upgrader.
