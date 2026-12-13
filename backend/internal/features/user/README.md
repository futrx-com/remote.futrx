# User

## Owns

The directory of registered users: who may sign in, and each user's base
role.

- A user is an email, a base role, when they were added, and which
  administrator added them. The base role is `admin` or empty; a user with the
  empty role gets their access from custom permission roles. The legacy
  `member` value is read and accepted as the empty role.
- Emails are compared case-insensitively and stored lower-cased and trimmed.
- The first administrator is the one added earliest; of administrators added
  at the same moment, the first by email.
- The directory never loses its last administrator: the last admin can be
  neither demoted nor removed.
- The local administrator (the password account claimed at setup) can be
  neither demoted nor removed. The sign-in service answers who that is.
- Google invitations require Google sign-in. Password invitations work without
  Google or SMTP. The administrator receives the temporary password once
  and can request email delivery. Failed delivery leaves the account usable.
- Administrators can reset another invited account, including a Google-only
  account. They cannot reset themselves or the local administrator.
- Who may change it: only administrators may list, invite, change roles, or
  remove. The service makes that decision; the handler reads who is calling
  from the auth middleware's record, asks the service before it reads the
  request, and maps errors to status codes.
- Removing a user first revokes the resources keyed by their identity
  through the `RemovalCleanup` the wiring passes in, and keeps the user when
  that fails, so a removal can be retried.
- Invitations, role changes, and removals that reach the directory are
  audited, whether or not they succeed. Refusals of the caller, of an
  Google invitation without Google sign-in, and of the local administrator are not.

Other features read the directory through the service: auth asks whether an
address is registered or an administrator, who the first administrator is,
and adds the bootstrap administrator, email resolves user keys to addresses, and push lists who
receives chat alerts.

## Storage

One JSON file, `DATA_DIR/users.json` (mode 0600), replaced through a
temporary file and sorted by email. A missing or empty file is an empty
directory. A file that cannot be parsed is reported, never overwritten.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/admin/users` | Every user, sorted by email |
| `POST` | `/api/admin/users` | Invite `{email, role, method?, sendEmail?}` (defaults to Google) |
| `POST` | `/api/admin/users/{email}/temporary-password` | Reset an invited account and revoke previous sessions |
| `PUT` | `/api/admin/users/{email}/role` | Change the user's role to `{role}` |
| `DELETE` | `/api/admin/users/{email}` | Remove the user; anything after the email is ignored |

Status codes: 401 without a session, 403 "admin only" for non-administrators
(checked before anything else), 400 for invalid JSON, an invalid role or
email, or a missing or badly escaped email in the path, 404 for an unknown
user, and 409 for an existing user, the last administrator, the local
administrator, or a Google invitation without Google sign-in (checked before the
body is read).

## Depends on

- `core/access` and `core/transport`: the signed-in caller, JSON decoding,
  and responses.
- `core/audit`: recording directory changes.
- `core/storage`: replacing `users.json` through a temporary file.
- The wiring passes in the sign-in service (`SignIn`, the auth service) and
  the removal cleanup (`internal/service/user_removal_cleanup.go`), which
  revokes project access, permission roles, push devices, two-factor
  enrollment, and the session registry entry.
