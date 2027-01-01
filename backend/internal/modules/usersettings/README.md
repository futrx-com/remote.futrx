# User settings

## Owns

Each user's personal preferences: the appearance theme and the default chat
settings (provider, account, model, mode, reasoning effort, service tier,
approval and sandbox policy) for host chats and for project chats.

`projectChats` holds the last choice the user made in each project, by project
ID. Changing one also sets `projectChat`, which a project without its own
choice starts with. Choices of deleted projects are dropped the next time one
is changed.

A user's settings are keyed by their session subject (`sub:<sub>`), or by
their lower-cased email when there is no subject (`email:<email>`).

## Storage

One JSON file per user at `DATA_DIR/user-settings/sha256-<hash of key>.json`,
replaced atomically through a temporary file. A missing file means defaults.
Values that are no longer valid, such as a removed provider, fall back to the
defaults when read.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/me/settings` | Read the caller's settings, with defaults filled in |
| `PATCH` | `/api/me/settings` | Change only the fields present in the body |

Every signed-in user reads and changes only their own settings.

## Depends on

- `internal/modules/harness/service` and `harness/service/module`: provider IDs, execution
  scopes, preference validation, and the default approval and sandbox policies.
- `internal/modules/project` and its service, passed with `WithProjects`: project
  IDs, and which projects still exist.
- The harness provider catalog, passed to `New`: which providers are installed,
  where they can run, and each scope's default provider.
- `core/transport`: the signed-in caller the auth middleware attached, whose
  session subject and email make the settings key.
- `core/storage`: replacing a settings file through a temporary copy.
