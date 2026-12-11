# Auth

## Owns

Who is signed in, and how they got there.

- **Sessions.** A session is a signed cookie (`remote_session`) carrying the
  email, the session subject, and its lifetime (`SessionDuration`, 30 days),
  signed with `DATA_DIR/session.key`. `CurrentSession` verifies it; the auth
  middleware turns it into the caller every other feature reads from
  `core/transport`.
- **The local administrator.** One password account, claimed on first boot
  with the setup token the server prints to its terminal (`remote
  setup-token` reissues it). Once an administrator exists, a claim must be
  authorized by one. The local administrator signs in only with the
  password, never with Google. Passwords are hashed with Argon2id.
- **Google sign-in.** Administrators save the OAuth client; invited users
  (those in the user directory) sign in with Google. Anyone else is refused
  as not invited.
- **Two-factor authentication.** TOTP enrollment (RFC 6238, with replay
  protection), the second-factor challenge after a password or Google
  sign-in, and single-use recovery codes.
- **The Security tab.** Per-account preferences: a single active session,
  sign-in history, and an alert when a recovery code is used.
- **Share passes.** The signed cookie (`remote_share`) a public preview
  visitor receives once a share link was accepted. Share links themselves
  belong to `projectshare`.
- **Project access at the edge.** `AccessVerifier` decides whether a session
  may reach a project's preview or workspace host.
- Sign-ins, sign-outs, claims, and Google configuration changes are audited.

## Storage

All in `DATA_DIR`, mode 0600, replaced through a temporary file:

| File | Holds |
| --- | --- |
| `oauth.json` | The Google OAuth client |
| `local-admin.json` | The local administrator's email and password hash |
| `setup-token.json` | The hash, expiry, and use of the first-boot setup token |
| `session.key` | The key that signs sessions, pending logins, enrollment tokens, and share passes |
| `twofactor/<sha256(email)>.json` | One account's TOTP secret, recovery-code hashes, and last used code |
| `sessions/<sha256(email)>.json` | One account's security preferences, active session, sign-in history, and alert |

A missing file means the default: no Google sign-in, no local
administrator, no setup token issued, two-factor off, preferences off.

## Routes

Served by the handlers in `transport/`:

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/auth/me` | Sign-in status |
| `POST` | `/auth/local/claim` | Claim the server as the local administrator |
| `POST` | `/auth/local/login` | Password sign-in |
| `GET` | `/auth/google/login` | Start Google sign-in |
| `GET` | `/auth/google/callback` | Finish Google sign-in |
| `POST` | `/auth/2fa/verify` | Answer the second-factor challenge |
| `POST` | `/auth/2fa/cancel` | Abandon the second-factor challenge |
| `POST` | `/auth/logout` | Sign out |
| `GET`, `PUT` | `/api/admin/auth/google` | Read or save the Google OAuth client (administrators) |
| `GET` | `/api/me/security` | The caller's Security tab |
| `POST` | `/api/me/security/2fa/enroll` | Start two-factor enrollment |
| `POST` | `/api/me/security/2fa/confirm` | Finish enrollment and receive recovery codes |
| `POST` | `/api/me/security/2fa/disable` | Turn two-factor off |
| `POST` | `/api/me/security/2fa/recovery-codes/regenerate` | Replace the recovery codes |
| `POST` | `/api/me/security/preferences` | Change the security preferences |
| `POST` | `/api/me/security/alerts/ack` | Acknowledge a recovery-code alert |

`GET /auth/verify`, the edge proxy's forward-auth check for preview and
workspace hosts, stays in `internal/transport/http/handlers` for now: it
combines this feature's sessions and `AccessVerifier` with `projectshare`'s
share links, and a feature's handler may not call another feature.

## Integrations

`integration/googleoauth` speaks OAuth 2.0 to Google and reads the account
from the userinfo endpoint. It implements the service's `OAuthProvider`.

## Depends on

- `core/audit`: recording sign-ins and configuration changes.
- `core/access`: the actor a project check is made for.
- `core/storage`: replacing files through a temporary copy.
- `project` and `workspaceaccess`: `AccessVerifier` looks projects up by slug
  and checks membership and workspace permissions.
- The wiring passes in the user directory (`UserDirectory`, the user
  service), the Google provider factory, and the session key from storage.

## Known exceptions

- The harness keeps its agent API keys and accounts in
  `internal/stores/fileauth`, separate files that used to share this store.
  They move with the harness feature.
