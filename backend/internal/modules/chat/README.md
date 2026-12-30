# Chat

## Private application conversations

`service.OpenAppDatabases` opens `app-chats/conversations.sqlite` for installed
apps and `futrx-app-chats/conversations.sqlite` for Futrx apps. They share the
ordinary schema and offline migration command. Include both directories in
backups. Only the main store feeds Remote chat routes, search, workspace
subscriptions and push. App-owned histories use their respective SDK or
project socket.

## Owns

Chats: their metadata, their conversation history, and searching it.

- **Chats.** A chat has an agent (`provider`), an account, a model, a mode,
  and agent settings, a working directory, and, optionally, a project. The
  service creates, forks, updates, marks read or unread, and deletes chats,
  normalizing the agent settings on every write. Creating or forking a chat
  checks
  `chats.host.create` outside a project and `chats.project.create` in one;
  both are audited (`chat.create`), as is deleting one (`chat.delete`).
- **Who sees which chat.** `AccessService` is the caller's view:
  administrators see every chat, anyone else the chats outside a project and
  those in projects they are a member of. Only members and administrators
  create chats in a project.
- **History.** Events are appended to a chat's active branch. A fork is a
  new branch that shares its parent's events up to the fork point instead of
  copying them, and a rewind starts a new branch at the kept events, so no
  stored event is ever rewritten. A running chat cannot be rewound (409). The service reads events in pages, and
  reads the transcript as whole turns, newest first, bounded by turns and by
  bytes; a field over the inline size is cut to a preview with a content
  reference, which `transcript/content` pages through.
- **The run's state.** For each agent and account the store keeps the
  native session a run can resume, how far into the history that session
  has seen, and native checkpoints, so a run hands off to another agent with
  only the history it has not seen. The run module drives this through the
  service's `ConversationRuntime`.
- **Search.** A chat's transcript is searched by words, ignoring case and
  Latin accents, with the last word a prefix; hits are Markdown-free
  excerpts with UTF-16 highlight offsets. The workspace search matches
  chat titles, projects, paths, skills, and models with facet counts, and
  searches the messages of the visible chats it selects.
- **The chat socket.** It streams a chat's events after `since`, with the
  run's transient messages, and passes the browser's prompts, cancels, and
  answers to the agent's questions to the run module. The author of a
  prompt is always the signed-in caller, never what the browser sends.
- **Without the auth service** every caller of the routes and the socket is
  treated as an administrator, and the socket checks no project membership.

## Storage

- `DATA_DIR/conversations.sqlite` (mode 0600, WAL) holds chats, branches,
  events, each chat's session map, and the record of the JSONL import. The
  schema is version 2 (`PRAGMA user_version`). The store refuses another
  version, a database missing a table, or one without the sender columns,
  and asks for `remote migrate-chats`.
- `DATA_DIR/.conversations.lock` is held, with an exclusive `flock`, by
  whichever process has the database open: the server or the offline
  migration, never both.
- `remote migrate-chats` runs with the server stopped. It upgrades a v1
  database in one transaction after writing a verified backup,
  `conversations.before-v2-<time>-*.sqlite`. On a completed import it
  removes the legacy `events.jsonl` files that still match their import
  receipt, then reclaims the space of the dropped search index through a
  verified compact copy, `conversations.sqlite.reclaiming`, unless the disk
  is too full. It imports the legacy `DATA_DIR/chats/<id>/meta.json` and
  `events.jsonl` files, resuming from per-chat checkpoints and verifying each
  chat against its source, and removes the old `transcript-index.sqlite`.
- `remote storage-status` and `remote storage-schema` report the
  migration's state and the schema version without taking the lock.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET`, `POST` | `/api/chats` | The visible chats; create a chat |
| `GET`, `PATCH`, `DELETE` | `/api/chats/{id}` | One chat |
| `GET` | `/api/chats/{id}/events?limit=&before=` | A page of events |
| `GET` | `/api/chats/{id}/transcript?limit=&before=&bytes=&anchor=&newer=` | A page of turns |
| `GET` | `/api/chats/{id}/transcript/content?id=&after=&bytes=` | A chunk of an oversized field |
| `GET` | `/api/chats/{id}/search?q=&limit=&before=` | The chat's matching messages |
| `POST` | `/api/chats/{id}/rewind` | Drop the events from `beforeT` on |
| `POST` | `/api/chats/{id}/fork` | Copy the chat |
| `POST` | `/api/chats/{id}/read`, `/api/chats/{id}/unread` | Mark it read or unread |
| `GET`, `POST` | `/api/chats/search` | Search the visible chats' messages |
| `POST` | `/api/chats/search-metadata` | Search the visible chats themselves |
| WebSocket | `/ws/chat/{id}?since=` | The chat socket |

Every route answers 401 without a signed-in caller. A chat's routes then
answer 400 for an invalid ID, 404 `chat not found`, and 403 for a project
the caller is not a member of. A refused permission is 403 `permission
denied`, a rewind of a running chat 409, and anything unexpected 500 with
its message.
The socket answers in plain text: 400 `invalid chat id`, 404 `chat not
found`, 401 `authentication required`, and 403 `not a member of this
project`.

## Depends on

- `core/access`: the permission checks; `core/audit`: chat creation and
  deletion; `core/transport`: the signed-in caller and JSON answers;
  `core/storage`: file modes.
- The project service: a project's workspace for new chats and uploads,
  membership, and the projects a search may narrow by.
- The harness (`internal/modules/harness`): agents, their settings, and the
  sessions the policy may fork.
- The run module drives runs through the service's ports; the wiring
  (`cmd/remote`) adapts its hub and service to the
  socket's `LiveRuns`. `cmd/remote/composition.go` builds the service.
  `service.OpenDatabase` opens the database and checks its migration; the
  server and the offline usage rebuild call it. Run, usage, and push still
  read and write chats through the database handle it returns.
- `modernc.org/sqlite`.

## Known exceptions

- `cmd/remote/notifying_repositories.go` connects chat writes to workspace
  updates and push notifications. The project service owns
  [chat cleanup during project deletion](../project/service/chat_deletion.go).
- `storage.WithAvailableDiskSpace` exists so tests can make the space
  reclaim defer for lack of disk space.
