# Auth

## Owns

Who is signed in, and how they got there.

- **Sessions.** A session is a signed cookie (`remote_session`) carrying the
  email, the session subject, and its lifetime (`SessionDuration`, 30 days),
  signed with `DATA_DIR/session.key`. `CurrentSession` verifies it. The
  transport's `Sessions` reads it off a request for the auth middleware in
  `core/transport/middleware`, which turns it into the caller every other
  feature reads from `core/transport`; `SessionToken` hands the raw cookie to
  the features that read the session themselves, such as preview access.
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
- **Share passes.** Signing and verifying the pass a public preview visitor
  receives once a share link was accepted, with the session key. The cookie
  that carries it and the check that accepts it belong to `previewaccess`;
  share links themselves belong to `projectshare`.
- Sign-ins, sign-outs, claims, and Google configuration changes are audited.

## Temporary passwords for invited accounts

The user service requests a temporary password when an administrator invites
someone by password or resets an invited account. Issuing one revokes earlier
sessions. Google-only accounts keep their usual flow unless an administrator
issues a temporary password for them.

While a change is pending, password and Google sign-in both return a signed
token in the host-only `remote_password_change` cookie. It lasts 15 minutes
and is restricted to `/auth/local/password`. It cannot authorize a session.
Saving a new password invalidates the token and continues to 2FA when enabled.
Resetting the password or removing the account also invalidates the token.
The temporary password itself has no time limit.

## Changing an existing password

**Settings → Security → Password** appears when `GET /api/me/security`
returns `passwordSignIn: true`. Google-only accounts do not see the form.

`POST /api/me/security/password` requires a signed-in session and accepts
`currentPassword`, `newPassword`, and `code`. When two-factor authentication
is enabled, supply an authenticator code or an unused recovery code in
`code`. Otherwise, omit it. The new password must differ from the current
one, contain at least 12 Unicode code points, and fit in 1,024 UTF-8 bytes.
After five failed password or second-factor checks in five minutes for the
same account and client IP, further attempts return HTTP 429 until the
window expires.

After verifying the credentials, `Service.ChangePassword` records a session
cutoff, replaces the stored Argon2id hash, and issues a fresh
`remote_session` cookie so the current browser stays signed in.
`CurrentSession` rejects older cookies on the next authenticated request,
even when single-session mode is off. Existing WebSocket connections stay
open until they disconnect.

The order matters for recovery. If saving the new hash fails after the
cutoff is stored, the old password still works but prior sessions remain
revoked. If issuing the new cookie fails after the hash is saved, sign in
again with the new password.

## Storage

All in `DATA_DIR`, mode 0600, replaced through a temporary file:

| File | Holds |
| --- | --- |
| `oauth.json` | The Google OAuth client |
| `account-credentials.json` | Invited accounts’ Argon2id hashes, credential versions and pending change flags |
| `local-admin.json` | The local administrator's email and password hash |
| `setup-token.json` | The hash, expiry, and use of the first-boot setup token |
| `session.key` | The key that signs sessions, pending logins, enrollment tokens, and share passes |
| `twofactor/<sha256(email)>.json` | One account's TOTP secret, recovery-code hashes, and last used code |
| `sessions/<sha256(email)>.json` | Security preferences, active session, sign-in history, alert, and password-change cutoff (`sessionsValidAfter` in Unix nanoseconds) |

A missing file means the default: no Google sign-in, no local
administrator, no setup token issued, two-factor off, preferences off.

## Routes

Served by the handlers in `transport/`:

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/auth/me` | Sign-in status |
| `POST` | `/auth/local/claim` | Claim the server as the local administrator |
| `POST` | `/auth/local/login` | Password sign-in |
| `POST` | `/auth/local/password/initial` | Replace a temporary password and continue sign-in |
| `POST` | `/auth/local/password/cancel` | Clear the pending change cookie |
| `GET` | `/auth/google/login` | Start Google sign-in |
| `GET` | `/auth/google/callback` | Finish Google sign-in |
| `POST` | `/auth/2fa/verify` | Answer the second-factor challenge |
| `POST` | `/auth/2fa/cancel` | Abandon the second-factor challenge |
| `POST` | `/auth/logout` | Sign out |
| `GET`, `PUT` | `/api/admin/auth/google` | Read or save the Google OAuth client (administrators) |
| `GET` | `/api/me/security` | The caller's Security tab |
| `POST` | `/api/me/security/password` | Change the local password and revoke prior sessions |
| `POST` | `/api/me/security/2fa/enroll` | Start two-factor enrollment |
| `POST` | `/api/me/security/2fa/confirm` | Finish enrollment and receive recovery codes |
| `POST` | `/api/me/security/2fa/disable` | Turn two-factor off |
| `POST` | `/api/me/security/2fa/recovery-codes/regenerate` | Replace the recovery codes |
| `POST` | `/api/me/security/preferences` | Change the security preferences |
| `POST` | `/api/me/security/alerts/ack` | Acknowledge a recovery-code alert |

`GET /auth/verify`, the edge proxy's forward-auth check for preview and
workspace hosts, belongs to `previewaccess`, which checks this feature's
sessions.

## Integrations

`integration/googleoauth` speaks OAuth 2.0 to Google and reads the account
from the userinfo endpoint. It implements the service's `OAuthProvider`.

## Depends on

- `core/audit`: recording sign-ins and configuration changes.
- `core/storage`: replacing files through a temporary copy.
- The wiring passes in the user directory (`UserDirectory`, the user
  service), the Google provider factory, and the session key from storage.

## Known exceptions

- The harness keeps its agent API keys and accounts in
  `internal/stores/fileauth`, separate files that used to share this store.
  They move with the harness feature.
