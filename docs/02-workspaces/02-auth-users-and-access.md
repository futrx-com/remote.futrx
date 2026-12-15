# Authentication, users, and access

Giving a colleague access to Remote involves three decisions. For a weekly
report, for example, they need to sign in, open the research project, and use
an agent account to run a check.

| What they need | What to check |
| --- | --- |
| Sign in to Remote | An administrator registers the email they use with Google. The original administrator uses a local password. |
| Work on the same files | Add them to the project under **Sharing**. Members normally have access to chats, files, apps, browser sessions and project secrets. |
| Run a particular agent | Check the connected accounts under **Settings → Harnesses** and the permission to use that account. |

If someone only needs to see a dashboard, give them an [expiring preview link](../03-platform/06-previews-and-browser.md#public-share-links).
Check what the dashboard exposes first. Anyone with the link can use the
service on that port while the link is valid.

**Choose trusted users.** Registered users can see loose chats. A loose
chat runs on the host, outside the project container. For client work, start
a separate project and keep its files, chats and credentials there.

For a new server, follow the [installation guide](../01-overview/02-quick-start.md).
For existing installations, use the flow below to locate a sign-in problem.

## Application gate

```mermaid
stateDiagram-v2
    [*] --> CheckServerClaim
    CheckServerClaim --> ClaimAdmin: valid setup link on a new server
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

If sign-in succeeds but the workspace stays closed, check whether the
administrator has finished setup and connected Claude Code, Codex or Kimi.
An Antigravity login or a key for another model provider
does not complete initial setup.

Remote applies the same checks to API requests and WebSockets. The agent
sign-in routes remain available to finish onboarding. A module can open the
workspace only if it declares `SatisfiesAccessGate` and its status can be
checked. A module that needs no authentication is ready immediately. An
external sign-in flow cannot establish this status.

## Identities and roles

| Identity | Sign-in | Scope |
| --- | --- | --- |
| Local administrator | Email and a password of at least 12 Unicode characters, at most 1024 UTF-8 bytes | Cannot be removed or demoted; manages host-wide setup |
| Invited administrator | Google OAuth | Admin routes and all projects |
| Invited member | Google OAuth | Only projects where their email is a member, plus loose chats |

Sessions are signed in the `remote_session` secure, HTTP-only cookie and last 30 days. Passwords use a salted, one-way hash. Google OAuth is optional until the admin wants to invite users.

## First administrator flow

Open the one-time setup link printed in the server log. Treat it as a
credential. It expires after 30 minutes by default (`SETUP_TOKEN_TTL`).
If it expires before setup is complete, run `sudo remote setup-token` on
the server and open the new link. Create a local administrator password
and keep it in a password manager.

```mermaid
sequenceDiagram
    actor Admin
    participant UI
    participant Auth as Auth service
    participant Store as File auth store
    participant Users as User directory

    Admin->>UI: Submit setup token, email and password
    UI->>Auth: POST /auth/local/claim
    Auth->>Store: Validate setup token and unclaimed state
    Auth->>Store: Save password hash
    Auth->>Users: Add bootstrap admin
    Auth->>Store: Sign session cookie
    Store-->>UI: Authenticated status
```

The public homepage alone cannot authorize an administrator claim. Older
installations that already have an administrator but no local password
require authorization from the existing administrator.

## Two-factor authentication

From Settings → Security, any account (local admin or invited user) can independently turn on:

| Toggle | Effect | Depends on |
| --- | --- | --- |
| **Two-factor authentication (TOTP)** | Password/Google login returns a pending challenge instead of a session; `POST /auth/2fa/verify` (a 6-digit authenticator code, or an unused recovery code) completes it | Nothing |
| **Single active session** | A new login immediately supersedes the account's previous session | Nothing — works with or without 2FA |
| **Sign-in history** | Every login (bounded, newest-first) is recorded and shown in the Security tab | Nothing — works with or without 2FA |
| **Recovery-code alert** | A login completed with a recovery code (instead of a normal authenticator code) sets an alert shown on `/auth/me` until acknowledged | Two-factor authentication must already be on — recovery codes only exist once 2FA is enrolled |

To enable two-factor authentication, scan the QR code or enter the key
in your authenticator. Confirm one code. Store the ten recovery codes
somewhere private before leaving the screen. Remote shows them once. The
browser can save them as a PDF or text file.

All four options start off. Turning on single active session means a sign-in
on your phone can sign your laptop out. Enabling this setting or confirming
two-factor enrollment refreshes the current session so that you can keep
working in the same tab.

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
    Login --> Callback["Google callback returns email"]
    Callback --> Registered{"Email is registered?"}
    Registered -->|"No"| Deny["Deny access"]
    Registered -->|"Yes"| Session["Issue platform session"]
    Session --> Projects["Show permitted projects and chats"]
```

Before inviting someone, confirm the following.

- Google sign-in must be configured before users can be added.
- Only admins can add users, remove users, or change roles.
- The last administrator cannot be removed or demoted.
- The local administrator cannot be removed or demoted.

## Agent-provider authentication

The frontend obtains ordered auth policy and normalized status from
`GET /api/agent-auth`. Onboarding renders only gate-eligible module cards;
**Settings → Harnesses** renders every compiled-in module, with paired
providers on a separate **Model providers** tab beside **Built-in**. Managed bindings receive
live normalized status through `/ws/agent-auth/<provider>`, so the UI chooses
authorization-code, device-code, external-instructions, or no-auth rendering
from the descriptor rather than provider-specific components. No-auth modules
arrive as already authenticated and expose no login mutation.

An administrator connects Claude Code, Codex, Kimi or Antigravity for the
server. A saved login is supplied to eligible chat runs. Opening a new
Terminal does not automatically sign you into the same account. Two chats
using the same saved subscription may take turns so that the login can
refresh safely. Different accounts can run in parallel.

```mermaid
flowchart TD
    Start["Admin opens Agent settings"] --> Provider{"Provider"}
    Provider -->|"Claude or Antigravity"| ClaudeStart["Start CLI authorization-code flow"]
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

Claude and Antigravity use an interactive authorization URL plus a pasted code. Codex and Kimi use device-code flows. When a chat uses a saved account, Remote prepares that login in a private directory for the account, project and chat. Project processes with sufficient access can read these files.

[Claude Code or Codex with other providers' models](../02-user-guide/10-global-settings-users-providers.md#use-an-api-key-with-claude-code-or-codex),
such as MiniMax (Claude) and MiniMax (Codex), is project-only but uses a
host-managed API-key binding for named keys. On the **Model providers** tab of
**Settings → Harnesses**, an administrator picks Claude Code or
Codex, then a provider, and enters a write-only label and key; the form links
to the provider's key page. MiniMax takes a pay-as-you-go or a Token Plan
(`sk-cp-…`) key. The backend rejects an empty key or one with spaces or
control characters, then asks the provider whether it takes the key, with a request that generates
nothing, before storing it; rejected keys remain unconfigured. The status
stream publishes account metadata but never the stored keys. Until a provider
has a saved key, the project picker does not list it. These harnesses do not
satisfy the initial provider gate.

For Antigravity, select **Google account** in **Settings → Harnesses**, open the Google link and paste the returned code in Remote. This connects the agent for host and project chats. It is separate from using Google to sign in to Remote. Each saved account runs with its own `HOME` and shares settings, plugins, rules and skills. Antigravity does not complete first-time onboarding.

## Project access rules

The table shows normal access before custom rules. A project can have
different rules for lifecycle actions, member management, secrets and tools.
Saved agent accounts have their own permissions. For a registered
non-administrator, an explicit denial takes priority over an allowance at
the same scope. The [permission reference](../dev/permissions.md) explains
how to inspect roles and assignments.

**Permissions on controls do not make a shared environment private.**
Someone who can run code in a project may still read its files and
environment. Put work that requires different levels of trust in separate
projects.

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

Project access also governs chat connections, uploads, workspace snapshots, project skills and private preview requests. Installed apps can declare additional permissions.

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
- Harness module contract and runtime: [`backend/internal/modules/harness/service/module/`](../../backend/internal/modules/harness/service/module/)
- Harness authentication bindings and lifecycle: [`backend/internal/modules/harness/service/auth/`](../../backend/internal/modules/harness/service/auth/)
- Harness registration: [`backend/internal/modules/harness/integration/builtin/builtin.go`](../../backend/internal/modules/harness/integration/builtin/builtin.go)
- Agent-auth routes: [`backend/internal/modules/harness/transport/sign_in.go`](../../backend/internal/modules/harness/transport/sign_in.go)
- Auth middleware: [`backend/internal/core/transport/middleware/auth.go`](../../backend/internal/core/transport/middleware/auth.go)
- Auth service: [`backend/internal/modules/auth/service/service.go`](../../backend/internal/modules/auth/service/service.go)
- TOTP/recovery-code sub-component: [`backend/internal/modules/auth/service/twofactor.go`](../../backend/internal/modules/auth/service/twofactor.go)
- Session registry (single-session, history, alert): [`backend/internal/modules/auth/service/session_registry.go`](../../backend/internal/modules/auth/service/session_registry.go)
- 2FA challenge and Security-tab handlers: [`backend/internal/modules/auth/transport/twofactor.go`](../../backend/internal/modules/auth/transport/twofactor.go), [`backend/internal/modules/auth/transport/security.go`](../../backend/internal/modules/auth/transport/security.go)
- User directory: [`backend/internal/modules/user/`](../../backend/internal/modules/user/)
- Access adapter: [`backend/cmd/remote/http.go`](../../backend/cmd/remote/http.go)
- Permissions (registry, evaluator, roles, delegation; see the [developer guide](../dev/permissions.md)): [`backend/internal/core/access/`](../../backend/internal/core/access/)
