# Authentication, users, and access

The application separates three concerns:

1. Platform identity: who may open `remote.futrx`.
2. Agent credentials: whether a provider can run, with host-wide onboarding
   for Claude, Codex, Kimi, and Claude Code or Codex with other providers'
   models (such as MiniMax), plus a supported project-local sign-in
   flow for Antigravity.
3. Project membership: which registered users may access a project.

## Application gate

```mermaid
stateDiagram-v2
    [*] --> CheckServerClaim
    CheckServerClaim --> ClaimAdmin: server is unclaimed
    CheckServerClaim --> SignIn: server is claimed
    ClaimAdmin --> CheckLocalAdmin: admin creates email and password
    SignIn --> CheckTwoFactor: valid password or Google credentials
    CheckTwoFactor --> TwoFactorChallenge: account has 2FA enabled
    CheckTwoFactor --> CheckLocalAdmin: account has no 2FA record
    TwoFactorChallenge --> CheckLocalAdmin: correct authenticator code or recovery code
    CheckLocalAdmin --> WaitForAdmin: legacy admin password setup is incomplete
    CheckLocalAdmin --> CheckProvider: local admin is configured
    CheckProvider --> ConnectProvider: no gate-eligible module is ready and caller is admin
    CheckProvider --> WaitForProvider: no gate-eligible module is ready and caller is member
    ConnectProvider --> Workspace: a gate module becomes ready
    WaitForProvider --> Workspace: admin readies a gate module
    CheckProvider --> Workspace: gate already ready
```

The backend middleware applies the same order to `/api/*` and `/ws*`: valid
registered session, completed local-admin setup, then at least one agent module
marked `SatisfiesAccessGate` ready. Managed code/device/API-key modules require an
authenticated binding; no-auth modules are ready immediately; external flows
cannot be gate providers because Remote has no authoritative status signal.
`GET /api/agent-auth`, normalized `/ws/agent-auth/<provider>` streams, and
legacy provider-auth routes are exempt from the final check so onboarding can
finish.

The `CheckTwoFactor`/`TwoFactorChallenge` step only exists for accounts that
have opted into TOTP 2FA (see below); every other account skips straight from
`SignIn` to `CheckLocalAdmin`, unchanged from before 2FA existed.

## Identities and roles

| Identity | Sign-in | Scope |
| --- | --- | --- |
| Local administrator | Email and a password of at least 12 Unicode characters, at most 1024 UTF-8 bytes | Cannot be removed or demoted; manages host-wide setup |
| Invited administrator | Google OAuth, or email and an emailed or shown temporary password | Admin routes and all projects |
| Invited member | Google OAuth, or email and an emailed or shown temporary password | Only projects where their email is a member, plus loose chats |

The secure, HTTP-only `remote_session` cookie carries a signed session token valid for 30 days. Passwords use a salted, one-way hash. Google OAuth is optional: an admin can invite users by password without it.

## First administrator flow

```mermaid
sequenceDiagram
    actor Admin
    participant UI
    participant Auth as Auth service
    participant Store as File auth store
    participant Users as User directory

    Admin->>UI: Submit email and password
    UI->>Auth: POST /auth/local/claim
    Auth->>Store: Confirm server is unclaimed
    Auth->>Store: Save password hash
    Auth->>Users: Add bootstrap admin
    Auth->>Store: Sign session cookie
    Store-->>UI: Authenticated status
```

The first claim is public only while no admin exists. A legacy installation that already has an administrator identity but no password requires authorization by that existing admin.

## Two-factor authentication

From Settings → Security, any account (local admin or invited user) can independently turn on:

| Toggle | Effect | Depends on |
| --- | --- | --- |
| **Two-factor authentication (TOTP)** | Password/Google login returns a pending challenge instead of a session; `POST /auth/2fa/verify` (a 6-digit authenticator code, or an unused recovery code) completes it | Nothing |
| **Single active session** | A new login immediately supersedes the account's previous session | Nothing — works with or without 2FA |
| **Sign-in history** | Every login (bounded, newest-first) is recorded and shown in the Security tab | Nothing — works with or without 2FA |
| **Recovery-code alert** | A login completed with a recovery code (instead of a normal authenticator code) sets an alert shown on `/auth/me` until acknowledged | Two-factor authentication must already be on — recovery codes only exist once 2FA is enrolled |

Enrollment issues a TOTP secret (shown as a QR code and as text for manual entry), confirms one code from the user's authenticator app, and returns ten one-time recovery codes shown exactly once. Because that is the only time they are shown, the panel offers them as a downloadable PDF or `.txt` file (built in the browser from the codes already on screen — they are never re-fetched, and no download endpoint exists). Confirming enrollment, or turning on single active session, re-issues the browser's *current* session as tracked in the same response, so the tab that just made the change is never immediately treated as "the other device."

An account that leaves all four toggles off — the default for every account, including ones that predate this feature — sees byte-for-byte the same login flow, session cookie, and `/auth/me` response as before any of this existed.

## Change a password

In Settings → Security, accounts with a password see a Password card. Enter the
current password, a different new password, and its confirmation. If 2FA is on,
also enter an authenticator code or an unused recovery code; a recovery code is
consumed. Google-only accounts do not see this card.

`POST /api/me/security/password` verifies the current password and required
second factor before revoking sessions and atomically replacing the password
hash. The new password must have at least 12 Unicode characters and fit within
1024 UTF-8 bytes, with no composition rules. Other sessions issued before the
persisted `sessionsValidAfter` cut-off stop working on their next authenticated
request; the changing browser receives a fresh session and stays signed in.
The server compares issue times in nanoseconds. Cookies from older versions
expire on the first password change. Existing WebSocket connections remain
open until disconnected. New connections must pass the session check.

Incorrect password or 2FA proof returns 403 without clearing the current browser
session. Five failed proofs per client IP/account in five minutes block further
attempts with 429. A failed credential save after revocation leaves the old
password valid and reports that other sessions were signed out. If only session
renewal fails after the save, the message says to sign in with the new password.

**Rollback note:** older binaries ignore `sessionsValidAfter`. Rolling back can
make previously revoked cookies valid again until their original expiry. No
credential-format migration is needed; `local-admin.json` keeps its shape.

## Invited user flow

```mermaid
flowchart LR
    OAuth["Admin saves Google client ID and secret"] --> Invite["Admin registers user email and role"]
    Invite --> Login["User chooses Google sign-in"]
    Login --> Callback["Google callback returns verified identity"]
    Callback --> Registered{"Email is registered?"}
    Registered -->|"No"| Deny["Deny access"]
    Registered -->|"Yes"| Session["Issue platform session"]
    Session --> Projects["Show permitted projects and chats"]
```

## Invite by password

Instead of Google, an admin can invite a user by password. In Settings → Users, choose the sign-in method (Password is the default when Google is not configured; Google is offered only when it is) and the role. Remote generates a temporary password of 20 characters from a 31-symbol set without look-alikes (`XXXXX-XXXXX-XXXXX-XXXXX`, about 99 bits). Only its argon2id hash is stored, in `DATA_DIR/account-credentials.json` (0600, absent until the first password invite) with a `mustChangePassword` flag and a `version` counter.

`POST /api/admin/users` takes `{email, role, method?, sendEmail?}`; a missing `method` means `google`, as before. When SMTP is configured and "Email the credentials" is ticked (the default), the credentials are mailed synchronously, with a 20-second limit. The response reports `delivery` as `sent`, `failed` (with a fixed, safe `deliveryError`), `not_configured` or `not_requested`, and carries the temporary password with `Cache-Control: no-store` in every state. The account exists in every state. If it cannot be created completely, the user is removed again and the request fails.

The card shown after the invite offers Copy and Download PDF while it is open; Done discards the password from the browser. The PDF button is disabled for an address with non-ASCII characters, because the PDF writer refuses text it cannot reproduce faithfully; Copy still works. After the card is closed, **Reset temporary password** on the user row issues a new one and invalidates the old one. Reset is refused for your own account and for the local administrator. A Google-only user can also be given a password by reset.

```mermaid
flowchart LR
    Login["Password or Google sign-in with a temporary password"] --> Pending["passwordChangeRequired + remote_password_change cookie"]
    Pending --> Change["POST /auth/local/password/initial: new password"]
    Change --> TwoFactor{"2FA enabled?"}
    TwoFactor -->|"No"| Session["Issue platform session"]
    TwoFactor -->|"Yes"| Challenge["2FA challenge, then session"]
```

The account cannot get a session until its owner sets a new password, whether it signs in with the password or with Google. The new password must contain at least 12 Unicode code points, fit in 1,024 UTF-8 bytes, and differ from the temporary one. Saving it revokes the account's earlier sessions, the same way as a password change. The step has no skip, and "Back to sign-in" abandons it.

`remote_password_change` is a signed token bound to the credential's `version` and a fingerprint of its stored hash, so it works once: any change, reset, or removal and re-invite of the account invalidates it. It is host-only (no `Domain`), `Path=/auth/local/password`, `HttpOnly; Secure; SameSite=Strict`, and valid for 15 minutes. The browser therefore never sends it to project or application hosts or to other endpoints. With only this cookie, the API, WebSockets and forward-auth reject the request. An expired or superseded token returns 400, not 401, so the SPA shows the message instead of treating it as signed out.

Password login resolves the credential (local admin, else an invited account's credential if the email is still registered, else a dummy hash) and then performs exactly one password verification, so timing does not reveal which emails exist. A credential left behind for an unregistered email is ignored. Removing a user deletes the credential, and removal, invite and reset of one email share a lock. A Google invite deletes any leftover credential. Invited password accounts get Settings → Security → Password like the local administrator.

Temporary passwords do not expire. They end only when the owner changes the password or an admin resets it; the users list shows a "Password change pending" badge so stale invites are visible.

**Rollback note:** an older binary ignores `account-credentials.json`, so invited password users cannot sign in until the server is upgraded again. Google users and the local administrator are unaffected.

User guardrails:

- Google sign-in must be configured before users can be added with Google. Password invites do not need it.
- Only admins can add users, remove users, or change roles.
- The last administrator cannot be removed or demoted.
- The local administrator cannot be removed or demoted, and its password cannot be reset by anyone else.

## Agent-provider authentication

The frontend obtains ordered auth policy and normalized status from
`GET /api/agent-auth`. Onboarding renders only gate-eligible module cards;
**Settings → Harnesses** renders every compiled-in module. Managed bindings receive
live normalized status through `/ws/agent-auth/<provider>`, so the UI chooses
authorization-code, device-code, external-instructions, or no-auth rendering
from the descriptor rather than provider-specific components. No-auth modules
arrive as already authenticated and expose no login mutation.

Claude, Codex, and Kimi credentials are host-wide and admin-managed.

```mermaid
flowchart TD
    Start["Admin opens Agent settings"] --> Provider{"Provider"}
    Provider -->|"Claude"| ClaudeStart["Start CLI authorization-code flow"]
    ClaudeStart --> ClaudeURL["Open authorization URL"]
    ClaudeURL --> ClaudeCode["Paste returned code"]
    ClaudeCode --> Saved["Credentials detected on host"]

    Provider -->|"Codex"| CodexDevice["Start device-code login"]
    Provider -->|"Kimi"| KimiDevice["Start device-code login"]
    CodexDevice --> Verify["Open verification URL and enter code"]
    KimiDevice --> Verify
    Verify --> Saved
    Saved --> Broadcast["Normalized status WebSocket updates onboarding and Settings"]
```

Claude uses an interactive authorization URL plus a pasted code. Codex and Kimi use device-code flows. Credential files are later synchronized into project containers before agent execution.

[Claude Code or Codex with other providers' models](../02-user-guide/10-global-settings-users-providers.md#use-other-models-with-claude-code-or-codex),
such as MiniMax (Claude) and MiniMax (Codex), is project-only but uses a
host-managed API-key binding for named keys. In **Settings → Harnesses →
Other models with your API key**, an administrator picks Claude Code or
Codex, then a provider, and enters a write-only label and key; the form links
to the provider's key page. MiniMax takes a pay-as-you-go or a Token Plan
(`sk-cp-…`) key. The backend rejects an empty key or one with spaces or
control characters, then asks the provider whether it takes the key, with a request that generates
nothing, before storing it; rejected keys remain unconfigured. The status
stream publishes account metadata but never the stored keys. Until a provider
has a saved key, the project picker does not list it. These harnesses do not
satisfy the initial provider gate.

Antigravity is deliberately outside this host-wide flow. Its global card shows
the module's provider-managed instructions but has no managed login action or
status stream. A user runs `agy` once in a project Terminal and completes
the URL-and-code flow there, exits the CLI, and chooses **Refresh models** in
the chat picker. That project-local state does not satisfy the application's
initial provider gate and is not synchronized by the host credential service.

Loose-chat Antigravity execution can technically read `agy` state already
configured on the host, but Remote exposes no host Antigravity login surface
and its chat Terminal requires a project. The supported interactive workflow is
therefore project-local.

## Project access rules

```mermaid
flowchart TD
    Request["Authenticated request for a project resource"] --> Admin{"Caller is admin?"}
    Admin -->|"Yes"| Allow["Allow"]
    Admin -->|"No"| Member{"Email is in project access list?"}
    Member -->|"Yes"| Allow
    Member -->|"No"| Deny["403 Forbidden"]
```

| Operation | Admin | Project member |
| --- | ---: | ---: |
| See project and its chats | Yes | Yes |
| Create chat in project | Yes | Yes |
| Start, stop, restart, inspect, repair | Yes | Yes |
| Read or change secrets | Yes | Yes |
| Edit project membership | Yes | Yes, but cannot remove the final member |
| Set resource limits | Yes | No |
| Delete project | Yes | No |
| Manage global users or Google OAuth | Yes | No |
| Connect agent providers | Yes | No |

Project access is enforced independently on project/chat HTTP resources, chat sockets, terminal sockets, uploads, workspace snapshots, project skills, and preview requests.

## Preview and application web authentication

Caddy calls `/auth/verify` before forwarding preview traffic. For a preview host, the backend extracts the project slug and checks membership; failing that, it accepts a valid [public share link](../03-platform/06-previews-and-browser.md#public-share-links) for that exact slug and port, which is the one path that authorizes a caller with no platform account. Application launch links under `/apps/<slug>/<app-id>/` redirect to `<label>--<project>.<host>`. The gateway checks project membership and a running installation on every app-host request and never accepts share links. The backend strips platform cookies before forwarding to the application; Caddy strips platform session and share cookies from preview traffic.

```mermaid
sequenceDiagram
    actor User
    participant Caddy
    participant Auth as /auth/verify
    participant Project as Project preview app

    User->>Caddy: Request project subdomain
    Caddy->>Auth: Forward-auth with session and original host
    Auth->>Auth: Validate session, and preview project membership
    Auth-->>Caddy: 200, redirect, or deny
    Caddy->>Project: Proxy without platform auth cookies
    Project-->>User: App response
```

## Code map

- Frontend gate: [`frontend/src/modules/auth/ui/AuthGate.tsx`](../../frontend/src/modules/auth/ui/AuthGate.tsx)
- Frontend harness-auth registry: [`frontend/src/modules/harnesses/hooks/useHarnessAuthRegistry.ts`](../../frontend/src/modules/harnesses/hooks/useHarnessAuthRegistry.ts)
- Harness module contract and runtime: [`backend/internal/features/harness/service/module/`](../../backend/internal/features/harness/service/module/)
- Harness authentication bindings and lifecycle: [`backend/internal/features/harness/service/auth/`](../../backend/internal/features/harness/service/auth/)
- Harness registration: [`backend/internal/features/harness/integration/builtin/builtin.go`](../../backend/internal/features/harness/integration/builtin/builtin.go)
- Agent-auth handler: [`backend/internal/transport/http/handlers/agent_auth_handler.go`](../../backend/internal/transport/http/handlers/agent_auth_handler.go)
- Auth middleware: [`backend/internal/core/transport/middleware/auth.go`](../../backend/internal/core/transport/middleware/auth.go)
- Auth service: [`backend/internal/features/auth/service/service.go`](../../backend/internal/features/auth/service/service.go)
- TOTP/recovery-code sub-component: [`backend/internal/features/auth/service/twofactor.go`](../../backend/internal/features/auth/service/twofactor.go)
- Session registry (single-session, history, alert): [`backend/internal/features/auth/service/session_registry.go`](../../backend/internal/features/auth/service/session_registry.go)
- 2FA challenge and Security-tab handlers: [`backend/internal/features/auth/transport/twofactor.go`](../../backend/internal/features/auth/transport/twofactor.go), [`backend/internal/features/auth/transport/security.go`](../../backend/internal/features/auth/transport/security.go)
- User directory: [`backend/internal/features/user/`](../../backend/internal/features/user/)
- Access adapter: [`backend/internal/app/app.go`](../../backend/internal/app/app.go)
- Permissions (registry, evaluator, roles, delegation; see the [developer guide](../dev/permissions.md)): [`backend/internal/core/access/`](../../backend/internal/core/access/)
