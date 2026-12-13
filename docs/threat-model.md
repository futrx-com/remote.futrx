# Threat model

This document analyzes the security posture of remote.futrx: the trust boundaries it defends, the threats against each, what the code already does about them, and the residual gaps. It is written for operators deciding how to deploy the platform and for contributors changing security-relevant code.

## Scope and method

The findings below come from a code review of the backend, frontend, and infra as of this writing. The ten highest-impact claims were **independently re-verified against the source** by reading the actual code paths; those are marked **✓ code-verified**. Others are cited to specific files but not separately re-verified.

Severity reflects impact **and** precondition. Note the platform's baseline trust assumptions, because they shape every rating:

- remote.futrx is **single-tenant-administrator by design**: one local admin, plus users the admin explicitly invites via Google. There is no self-signup, so "any registered user" means "any account the admin invited."
- Agents run **as root inside their container with safety rails off** (`--dangerously-skip-permissions` / `--dangerously-bypass-approvals-and-sandbox`). Running untrusted-influenced code is the product's *function*, so "code executes in a container" is the normal case, not an exotic precondition.
- The backend runs **as root on the host**.

These are deliberate design decisions, not bugs. The threats below are about what follows from them.

### Scheduled execution scope

Installing and running Scheduled Tasks authorizes project reminders to run after
the browser closes. Tasks created from an explicit request are active immediately.
Per-turn management grants remain fenced to owner/chat/project; scheduled turns
receive only claim-bound completion access. Core rechecks registration, project
membership and chat identity at dispatch and retains the normal chat run lock.
The app persists claims before publication and retries lost events. A host crash
may retry an interrupted run, so side-effecting prompts should check their target
state. See [Scheduled tasks](02-workspaces/06-scheduled-tasks.md).

## Summary of findings

| # | Threat | Boundary | STRIDE | Severity | Verified |
| --- | --- | --- | --- | --- | --- |
| 1 | Loose (project-less) chat → root code execution on the host, reachable by any invited user | Agent / Web | Elevation of privilege | **Critical** | ✓ |
| 2 | Host tmux routes → host shell as root, no admin gate | Web | Elevation of privilege | **Resolved — routes removed** | ✓ (direct) |
| 3 | Operator-selected update ref executes as root without commit/tag signature verification | Supply chain | Elevation of privilege | **High** | cited |
| 4 | Any invited user reaches another project's application web service | Web | Elevation of privilege | **Resolved at edge** | ✓ |
| 5 | Cross-container lateral movement over the shared LXD bridge | Container | Elevation of privilege | **Resolved — port isolation** | ✓ |
| 6 | Prompt-injected agent exfiltrates secrets over unrestricted egress | Agent | Information disclosure | **High** | cited |
| 7 | Provider OAuth tokens copied into every container, readable/exfiltrable by an injected agent | Secrets | Information disclosure | **High** | cited |
| 8 | Untrusted container poisons host-canonical provider tokens via post-run sync-back | Secrets | Tampering | **High** | ✓ |
| 9 | Browser application skill drives the user's live authenticated web sessions | Agent | Elevation of privilege | **High** | cited |
| 10 | Project members read plaintext secrets and can re-share the project | Secrets | Information disclosure | **High** | ✓ |
| 11 | Google OAuth authorizes on an unverified email claim | Web | Spoofing | **High**¹ | ✓ |
| 12 | Unpinned/unverified upstream fetches baked into host and every container as root | Supply chain | Tampering | **High** | cited |
| 13 | A single workspace can exhaust host disk (no disk quota) | Container | Denial of service | **High** | ✓ |
| 14 | Login rate limiter bypassed via `X-Forwarded-For` spoofing | Web | Spoofing | **Medium** | ✓ |
| 15 | `/ws/workspace` leaks other users' project/chat metadata | Web | Information disclosure | **Medium** | ✓ |
| 16 | Stateless 30-day sessions with no revocation | Web | Spoofing | **Medium** | ✓ |
| 17 | Cross-origin browser requests / WebSocket handshakes | Web | Tampering | Mitigated (previously **Medium**) | tests |
| 18 | Secrets/OAuth key plaintext at rest; leaked `session.key` forges admin sessions forever | Secrets | Elevation of privilege | **Medium** | cited |
| 19 | `return_to` open redirect into untrusted preview/IDE subdomains | Web | Spoofing | **Low** | cited |
| 20 | Project application content shares the platform browser origin | Web | Elevation of privilege | Mitigated (previously **High**) | Go + Chromium tests |

¹ Conditional — see finding 11 for the precondition.

---

## Boundary 1 — Internet → Caddy → backend

External users reach only Caddy, which terminates TLS and forwards to the loopback backend. The backend trusts Caddy's `X-Forwarded-*` headers because nothing else can reach it. What's well-defended here: TLS is automatic; `/internal/*` is blocked externally; the session cookie is `HttpOnly; Secure; SameSite=Lax`; the SPA has a deliberately narrow XSS surface (vnode-only markdown, href allowlist, no `innerHTML`); on-demand TLS is gated so random subdomains cannot burn ACME quota. The gaps:

### 2. Host tmux routes granted a root host shell to any invited user — resolved, routes removed

`/ws?session=<name>` attached an interactive PTY to a host tmux session, and
`/api/sessions` + `/api/sessions/{name}/send` created sessions and injected
keystrokes. Both ran on the **host** as the backend's service user (root) and
were gated only by sign-in, so any invited member had a root host shell. No
client used either route, so both were removed rather than gated. The rest of
the tmux code, which resolved a chat's working directory from a stored
`tmuxSession`, has since been removed as well: the backend no longer runs tmux.

### 4. Any invited user reaches another project's application web service — resolved at edge

Project web applications are routed through the authenticated
`<web.subdomain>--<project-slug>.<public-host>` gateway; `/apps/<project-slug>/<application-id>/`
is only its launch redirect. The gateway verifies project membership and a
running installation, then selects the upstream port from the validated
application manifest. Stopping or uninstalling an app disables its route.
Other project containers cannot take the direct LXD bridge path either; see
finding 5.

### 20. Project application content shares the platform browser origin — mitigated

The original `/apps/<project-slug>/<application-id>/` proxy would have served
project-controlled scripts on the main Remote origin. Cookie stripping could
not stop those scripts from making authenticated platform API calls.

The route only redirects to an isolated app origin: `<web.subdomain>--<project-slug>.<public-host>`.
Named origins persist across reinstall, including browser storage and service workers. Host dispatch
runs before the platform router, so app hosts cannot serve platform APIs or
login pages. Every app request validates the session, project visibility and
running installation, then strips cookies and Authorization before forwarding.
Cross-origin browser API requests, forms and WebSockets are rejected, including
same-site sibling origins; the main UI also rejects cross-origin framing and
separates opener windows. Go and Chromium fixture tests cover these boundaries.
See [application web security](dev/installable-applications/13-security-model.md#project-application-web-content).

The platform session remains domain-scoped at the trusted gateway. This is
browser isolation, not a sandbox for trusted UI extensions, host backends or
project processes, and it does not fix the other host/network findings below.

### 11. Google OAuth authorizes on an unverified email — **High** (conditional) ✓ code-verified

**Spoofing.** The Google userinfo response is decoded as `{id, email, name, picture}` — `verified_email` is never read ([`googleoauth/client.go`](../backend/internal/features/auth/integration/googleoauth/client.go)) — and authorization is a bare normalized-email match against the invited-users list, never bound to the immutable Google `sub` or a hosted-domain (`hd`) ([`google_authenticator.go`](../backend/internal/features/auth/service/google_authenticator.go)). An attacker who can get Google to emit an invited user's email while unverified logs in as that user, inheriting their memberships (and admin role, if that invited user is a role-admin).

- **Precondition:** Google OAuth must be admin-enabled (it is off until configured), and the target email must be on a domain where an attacker can create an account with that address unverified — realistic for custom/corporate domains, **not** for `@gmail.com` (Google won't present a gmail address unverified). The local bootstrap admin is immune (blocked from the Google path).
- **Residual gap:** reject `verified_email == false`, bind to `sub` on first login, and/or enforce an `hd` allowlist. None of these exist.

### 14. Login rate limiter bypassed via `X-Forwarded-For` — **Medium** ✓ code-verified

**Spoofing.** The 5-failures-per-5-minutes limiter on `/auth/local/login` and `/auth/local/claim` keys on the **leftmost** `X-Forwarded-For` value ([`login_limiter.go`](../backend/internal/features/auth/transport/login_limiter.go) `localClientIP`), and Caddy is not configured with `trusted_proxies`, so it appends the real client IP rather than replacing the header. Rotating the spoofed value per request defeats the lockout entirely.

- **Existing mitigations:** argon2id (m=19 MiB) makes each guess CPU-costly; uniform error responses resist enumeration; the admin password minimum is 12 chars.
- **Residual gap:** key the limiter on the trusted rightmost hop / `RemoteAddr`, or configure `trusted_proxies`. There is no account-wide throttle to fall back on.

### 15. `/ws/workspace` leaks non-member project/chat metadata — **Medium** ✓ code-verified

**Information disclosure.** [`workspacehub`](../backend/internal/features/workspacehub/README.md) filters the initial snapshot by membership for non-admins, but the live relay loop forwards **every** `project.upsert/delete` and `chat.upsert/delete` hub event to every subscriber with no per-event check. A non-admin passively harvests slugs, names, and lifecycle changes of projects they cannot access — and those slugs are exactly what finding 4 needs to target a victim.

- **Residual gap:** apply the membership predicate per event, not only to the snapshot.

### 16. Session token lifetime and revocation — **Medium**

**Spoofing.** Remote issues a [session token](../backend/internal/features/auth/service/session_codec.go) signed with [HMAC-SHA256](../backend/internal/features/auth/service/signed_payload.go) that expires after 30 days. The browser sends this token in the [`remote_session` cookie](../backend/internal/features/auth/transport/cookie.go). Anyone who obtains a copy can replay it until it expires or the server revokes it.

- **Password changes.** Changing the local administrator password records a per-account cutoff (`sessionsValidAfter`, in Unix nanoseconds) in the [session registry](../backend/internal/features/auth/service/session_registry.go). On the next authenticated request, the server rejects tokens issued before that cutoff, even when single-session mode is off. The current browser receives a fresh token in the same cookie. Existing WebSocket connections remain open. Rolling back to a version that ignores the cutoff can make revoked tokens valid again until their original expiry.
- **Single active session.** When enabled in Settings → Security, a new login supersedes the previous session and logout revokes the active session. Two-factor authentication protects sign-in independently and does not change token revocation.
- **Residual risk.** With single-session mode off (the default), logout clears the browser cookie but leaves copied tokens usable. There is no idle timeout or way to revoke an individual token. A token leak raises the severity to High.

### 16a. Invited password accounts and temporary passwords — **code-verified**

**Spoofing / information disclosure.** An admin can invite a user by password ([user service](../backend/internal/features/user/service/service.go)). The generated temporary password (about 99 bits) is stored only as an argon2id hash in `account-credentials.json` (0600); its plaintext exists in the generator's return value, the invitation email when sent, and one `no-store` HTTP response to the admin.

- **Temporary password in email:** when SMTP is configured the password travels by email, so anyone who can read that mailbox or the mail in transit can sign in until the owner changes it. A password is weaker than a one-time link, but the feature requires it. Mitigations: the account cannot get a session until a new password is set (password and Google sign-in alike), the admin can untick "email" and pass the credentials on another way, and Reset invalidates the old password. Delivery errors are reduced to three fixed messages; the raw SMTP error is never returned.
- **No expiry:** temporary passwords do not expire; they end only on change, reset or removal. An unused invitation stays usable indefinitely. The users list shows "Password change pending" so an admin can find and reset or remove stale invites.
- **Forced change cookie:** `remote_password_change` is host-only, `Path=/auth/local/password`, `HttpOnly; Secure; SameSite=Strict`, 15 minutes. It never reaches project or application hosts, so the Caddy cookie strip list is unchanged, and the API, WebSockets and forward-auth reject a request that carries only it. The signed token is bound to the credential's `version` and a hash fingerprint, so a change, reset, or removal and re-invite makes it unusable. The change endpoint is rate-limited per client IP.
- **Orphan credentials:** invite, reset and removal of one email share a lock, and removal deletes the credential. If one is nevertheless left behind, password login ignores it unless the email is registered, and a Google invite deletes it. Login performs one password verification on every path, so timing does not reveal whether an email has a credential.
- **Session revocation.** Issuing or replacing a temporary password advances the same nanosecond session cutoff described in finding 16. Removing a user deletes the session registry record. Re-inviting that address through Google can therefore restore access with an unexpired session token from before removal.
- **Rollback:** an older binary ignores `account-credentials.json`, so invited password users cannot sign in until it is upgraded again. Google users and the local administrator are unaffected.

### 16b. Second-factor token and code handling — **code-verified**

**Elevation of privilege.** The signed-payload envelope backing sessions, pending 2FA logins, and pending enrollments is one primitive keyed by the same `session.key` ([`signed_payload.go`](../backend/internal/features/auth/service/signed_payload.go)), and the three payload shapes overlap on `email`/`exp`. Each codec therefore binds a distinct domain string into the HMAC, so a token minted for one purpose cannot verify as another.

- **Why it matters:** without domain separation the half-authenticated pending-login token decodes as a fully valid `Session`. A caller who knows only the first factor could present it as `remote_session` and skip the second factor entirely. The session codec deliberately keeps the empty domain so cookies issued before this existed still verify.
- **Replay.** A TOTP code is accepted for exactly one sign-in: `TwoFactorRecord.LastUsedTOTPCounter` records the matched time step and anything at or below it is refused (RFC 6238 §5.2). An observed code is otherwise usable for the rest of its ~90s window.
- **Single use.** Recovery codes are consumed under a per-account lock ([`keyed_mutex.go`](../backend/internal/features/auth/service/keyed_mutex.go)), so two concurrent challenges cannot redeem the same code.
- **Account binding.** Enrollment confirmation checks the token's account against the caller's session *before* persisting, so another account's enrollment token cannot install a secret.
- **Rate limiting.** `/auth/2fa/verify` shares the per-IP limiter used by password login (5 failures / 5 minutes), bounding brute force against the 6-digit space.
- **Residual gap:** the rate limiter is per-process and per-IP, so it neither survives a restart nor constrains a distributed attacker.

### 17. Cross-origin requests and WebSockets — mitigated

Browser middleware now validates Origin against the destination scheme/host
and rejects cross-origin Fetch Metadata for API reads, writes, forms and
WebSocket handshakes. This includes sibling subdomains, which `SameSite=Lax`
alone does not isolate. The WebSocket upgrader also uses Gorilla's default
same-host Origin check instead of an unconditional allow.

Safe login/launch navigation remains allowed; OAuth still verifies its state
cookie. Non-browser clients may omit Origin/Fetch Metadata but still require
normal authentication and endpoint authorization. Browsers without Fetch
Metadata do not get the full navigation/subresource protection. These checks
do not protect against scripts already executing on the platform's own origin.

### 19. `return_to` open redirect into preview subdomains — **Low**

**Spoofing.** `IsSafeReturnTo` ([`redirect.go`](../backend/internal/core/transport/redirect.go)) accepts any HTTPS URL on the base host **or any subdomain** — including `*.dev.<host>`, which serves untrusted container content. A crafted `?return_to=` can bounce a freshly authenticated user onto attacker-influenced content on a trusted-looking origin (e.g. a fake password prompt).

- **Existing mitigations:** external domains are rejected (https + base-or-subdomain only, ≤2048 chars); the target subdomain is itself `forward_auth`-gated.
- **Residual gap:** restrict post-login redirects to the main app origin.

---

## Boundary 2 — Registered user → the AI agent (confused deputy)

The agent runs as root with approvals disabled and ingests untrusted content — web pages via the Browser application, project files, chat attachments, tool output. Any of these can carry injected instructions. This is the highest-leverage boundary because the agent is powerful by design.

### 1. Loose chat → root code execution on the host — **Critical** ✓ code-verified

**Elevation of privilege.** A chat with an empty `ProjectID` runs the agent CLI **directly on the host**, not in a container ([`features/harness/integration/runner/provider.go`](../backend/internal/features/harness/integration/runner/provider.go), which runs Claude, and [`features/harness/integration/codex/command.go`](../backend/internal/features/harness/integration/codex/command.go): a request without a project execs `claude`/`codex` on the host). The backend is root, and the CLI carries `--dangerously-skip-permissions` + `IS_SANDBOX=1` (which explicitly permits uid 0). Any invited user can create a loose chat — the chat WebSocket only checks membership when `ProjectID != ""` ([`chat_socket.go`](../backend/internal/features/chat/transport/socket.go), [`chat/service/access.go`](../backend/internal/features/chat/service/access.go)) — and either drive it directly or feed it injected content. Either way the result is arbitrary root code execution on the host, exposing `session.key`, `oauth.json`, the admin hash, every project's secrets, and all provider tokens.

- **Existing mitigations:** the global middleware requires a registered session; Codex strips `OPENAI_API_KEY` and pins `CODEX_HOME`.
- **Residual gap:** there is no container boundary on loose chats, no tool allowlist, and no membership gate on creating/running them. Consider running loose chats in a throwaway container, or restricting them to admins.

### 6. Injected agent exfiltrates secrets over unrestricted egress — **High**

**Information disclosure.** Project secrets are injected into the agent's environment (`lxc exec --env KEY=VALUE`) and mirrored to `/workspace/.env` ([`secret_store.go`](../backend/internal/features/project/storage/secret_store.go)), and the bundled `AGENTS.md` tells the agent the network is fully open and even how to enumerate tokens. There is no egress filtering ([`resources/manager.go`](../backend/internal/integration/containers/resources/manager.go) adds none) and no data-loss guardrail. Injected content (web page, project file, attachment) can steer the agent to read `GITHUB_SSH_KEY`, cloud tokens, etc. and POST them to an attacker endpoint.

- **Existing mitigations:** secret files are 0600 on the host; Codex drops `OPENAI_API_KEY` from container env; multiline values are kept out of persistent LXD env.
- **Residual gap:** no outbound allowlist, no exfiltration guardrail. The only "policy" is prose in the `browser` skill, and it covers browser writes only.

### 9. The Browser application drives the user's authenticated web sessions — **High**

**Elevation of privilege.** When the Browser application is installed and the `browser` skill is selected, the agent drives the **same** Chromium the user logs into by hand, through the `browser` command over CDP on `127.0.0.1:9222` ([`applications/browser`](https://github.com/futrx-com/remote-applications/tree/main/applications/b/browser/)). The agent inherits the user's cookies for whatever they signed into, and it reads page content — so a visited page can inject instructions to post, DM, buy, change settings, or read and exfiltrate private data on the user's behalf.

- **Existing mitigations:** the application is opt-in per project; CDP is loopback-only inside the container; Chromium runs as an unprivileged user with its sandbox on; the skill prose tells the agent never to type credentials and to ask before writes.
- **Residual gap:** no technical enforcement of write-approval, no URL allowlist, unrestricted reads of authenticated content. Classic confused deputy over a live session.

### Related: default runs and skill instructions are approval-free

Remote now forwards only provider-native Default and Plan modes; it does not
prepend custom workflow prompts. Default runs still bypass provider approvals
inside the project container, and Codex Plan is implemented by provider-owned
collaboration instructions rather than an OS-level read-only sandbox. There is
no Remote human-confirmation gate for irreversible or external actions. See
[Known limitations](known-limitations.md).

---

## Boundary 3 — Container → host and container → sibling container

Unprivileged LXC namespaces plus the managed resource profile are the isolation boundary; the profile also isolates every project container's bridge port from its siblings (finding 5). The soft spot left is the missing disk quota.

### 5. Cross-container lateral movement over the LXD bridge — resolved

**Elevation of privilege.** All project containers share one `lxdbr0`. Before
this fix nothing separated them on it: code executing in container A could
connect directly to any service container B listened on — a dev server bound to
`0.0.0.0` for previews, a database, an application's unauthenticated service
socket — bypassing the web gateway. Precondition was only code execution in one
container, the platform's core function, so prompt-injection-to-lateral-movement
was a first-class path.

- **Fix:** the managed `futrx-workspace` profile defines `eth0` on `lxdbr0` with
  `security.port_isolation=true`, replacing the `default` profile's NIC
  ([`resources/manager.go`](../backend/internal/integration/containers/resources/manager.go)).
  Isolated bridge ports cannot reach one another, so container-to-container
  traffic is dropped at the bridge, while the host side stays reachable: the
  web gateway and socket relay, LXD's DNS and DHCP, and the NAT to the internet.
  The backend converges the profile on every launch and, at startup, across the
  fleet; adding the device replaces running containers' NICs, and their DHCP
  clients bring the same addresses back within seconds.
- **Residual gaps:** isolation holds only between isolated ports, so a container
  that does not carry the managed profile (created outside Remote) can still
  reach project containers. Containers can still reach the host's own listeners
  on the bridge address, which is the container → host boundary, not a sibling
  path. There is still no `security.mac_filtering`; with sibling frames dropped
  that only matters towards the host.

### 13. A single workspace can exhaust host disk — **High** ✓ code-verified

**Denial of service.** The managed profile caps memory/CPU/processes but sets **no disk quota** ([`resources/manager.go`](../backend/internal/integration/containers/resources/manager.go)). `/workspace` and the agent homes are **host bind mounts** under `/var/lib/remote/projects`, so writes go straight to the host filesystem — and LXD `size` quotas never apply to bind-mounted source devices. The default `dir` storage backend (`lxd init --auto`, no `--storage-backend`) doesn't support size quotas anyway. Any workspace running `dd`/`fallocate`/a runaway build fills the host root filesystem shared by LXD, the backend, `DATA_DIR`, and sshd — a host-wide DoS.

- **Existing mitigations:** memory/CPU/process caps (added after two real host takedowns) are enforced per cgroup; an admin-only per-project `root` disk `size` override exists but applies to the container overlay, not the bind mount.
- **Residual gap:** no disk ceiling by default. This is the exact gap the CPU/memory remediation left open. Fix with a project quota (XFS/btrfs) on the bind-mount source or a quota-capable storage pool with a default size.

### Related: `security.nesting=true` fleet-wide

Every container gets `security.nesting=true` ([`resources/manager.go`](../backend/internal/integration/containers/resources/manager.go)), which widens the kernel attack surface for a container-escape attempt. Chromium currently starts with `--no-sandbox`, so nesting is not providing a Chromium sandbox. Containers are unprivileged (no `security.privileged` anywhere), which is the main mitigation. Also note resource-cap convergence on the start path swallows its error (`_ = s.resources.Ensure(...)`), so a container can run without the intended default profile limits until a later successful reconcile.

---

## Boundary 4 — Credential lifecycle

Provider tokens, project secrets, the session key, the OAuth client secret, and the admin hash all live unencrypted under root's home / `DATA_DIR`. File mode 0600 keeps out non-root host users but is **no barrier to the root-uid agent or backend**, which own the files.

### 7. Provider tokens copied into project containers, readable by an injected agent — **High**

**Information disclosure.** Provider OAuth tokens are pushed into a project container before a run and persist in its provider-home bind mount ([`features/harness/integration/claude/manifest.go`](../backend/internal/features/harness/integration/claude/manifest.go) and the bridge's [`runner/bridge.go`](../backend/internal/features/harness/integration/runner/bridge.go), [`credentials/files.go`](../backend/internal/integration/containers/credentials/files.go)). Saved Claude and Codex accounts use a private directory scoped to account, project, and chat rather than the canonical path; Kimi and legacy logins still use their canonical provider locations. The agent runs as root, so mode 600 and per-chat directories do not hide tokens from it. An injection that makes the agent read and exfiltrate a credential hands the attacker the operator's subscription token, reusable off-box until rotation. Container root can also read other provider homes and previously materialized run-account directories in that same project.

- **Existing mitigations:** unprivileged containers; Codex refuses api-key mode (subscription-only); the backend never handles provider passwords.
- **Residual gap:** credentials are selected per chat but remain installation-wide authority with no per-user ACL or short-lived project grant. An account reaches each project where it is used and remains in that project's durable provider home.

### 8. Untrusted container poisons saved provider tokens via sync-back — **High** ✓ code-verified — partially mitigated for saved Claude/Codex accounts

**Tampering.** After a successful run (`err == nil`), the host **pulls** credential files the container wrote back, chmods 0600, and stamps `mtime` to now ([`runner/provider.go`](../backend/internal/features/harness/integration/runner/provider.go), which copies Claude's and Kimi's logins back, [`credentials/files.go`](../backend/internal/integration/containers/credentials/files.go)). The pull is unconditional. Saved Claude and Codex accounts target the run's private host directory; Kimi and a legacy Claude/Codex login with no saved default still target canonical host paths.

**Saved-account vault.** For Claude and Codex, each chat receives an immutable credential snapshot in a stable private provider home. Sync-back pulls only that home, then `CaptureRunCredential` admits a changed login into `agent-accounts.json` only after provider validation and an identity match with the account snapshot that started the run ([`account_service.go`](../backend/internal/features/harness/service/auth/account_service.go)). A foreign or identity-less login is not saved, and the vault copy overwrites the private home before the next run. If an administrator reconnected the account meanwhile, the newer vault credential wins. Another chat's files are never changed by this path. The canonical host login changes only when the captured account is the active one, and then receives the validated vault credential, the same credential activating that account writes; a login pulled from a container never reaches the host without that validation and identity match. Named API keys for Claude Code or Codex with other providers' models (`withclaude-*`, `withcodex-*`, such as MiniMax (Claude)) never enter credential sync: the selected opaque key is resolved in memory and injected only into that run's environment.

- **Existing mitigations:** sync-back only fires on a clean exit; directory sync uses basenames only (no path traversal); saved-account files are scoped per chat; pulled credentials are validated and identity-checked before entering the vault; a reconnect wins over a stale concurrent run; Codex validation refreshes through OpenAI.
- **Residual gap:** "successful run" is attacker-controlled. Claude's identity comes from the local `oauthAccount` profile and its validation (`claude auth status` plus an expiry check) never contacts Anthropic, so a container that keeps or forges the selected account's profile around foreign or unusable tokens can still poison that saved account in the installation-wide vault. Codex's server-backed refresh gives stronger identity evidence. Without a saved default, and for Kimi, the legacy canonical sync path remains: a project can poison credentials later used elsewhere. Private run-account files also persist in the project's mounted provider home until the project is removed. The vault itself is plaintext at rest (finding 18).

### 10. Members read plaintext secrets and can re-share — **High** ✓ code-verified

**Information disclosure.** Any project **member** — not just admins — can `GET /api/projects/{id}/secrets` and receive plaintext values, `PUT`/`DELETE` secrets, and add other registered users to the project ([`handler.go`](../backend/internal/features/project/transport/handler.go)). Only `limits` and project-delete are admin-gated. Sharing a project therefore shares its secrets and the ability to re-share.

- **Existing mitigations:** members can only add already-registered users; a non-admin cannot remove the last member; keys are validated for shell safety.
- **Residual gap:** this is the platform's flat admin/member model (no owner tier, no per-secret ACL) rather than a bypass — but it means one curious or compromised member account exfiltrates every project secret. Secrets are also plaintext at rest and mirrored to `.env` inside the workspace.

### 18. Plaintext secrets at rest; leaked `session.key` = permanent admin forgery — **Medium**

**Elevation of privilege / Information disclosure.** `session.key`, `oauth.json` (Google client secret), `local-admin.json` (argon2id hash), `smtp.json` (SMTP configuration including password), `agent-accounts.json` (every saved Claude/Codex subscription login and every other provider's named API key, such as MiniMax's, including inactive ones that never reach containers), and all `projectsecrets/*.json` are plaintext files. There is no encryption at rest and no key rotation mechanism. Anyone who obtains `session.key` (via findings 1/2, a backup, or a disk image) can mint a valid admin session **forever**; the only remediation is manually replacing the key (which logs everyone out). Provider CLI stderr and raw provider JSON are also persisted/logged unredacted, a potential credential sink if a CLI ever echoes a token.

- **Residual gap:** no at-rest encryption, no rotation/revocation, no secret scrubbing in logs. Treat `DATA_DIR` and root's home as crown jewels; back them up encrypted; restrict host access tightly.

---

## Boundary 5 — Host → upstreams (supply chain and operations)

The installer, updater, and base-image build pull code or packages as root from
GitHub and external registries. Release CI runs separately on GitHub-hosted
runners and does not deploy production.

### 3. An unsigned selected update ref executes as root — **High**

**Elevation of privilege.** Production is not deployed automatically from a
push. An operator explicitly invokes the in-app updater or `infra/update.sh`,
but that root-run updater fetches and hard-resets to a requested tag/ref (or
`origin/main`) and re-executes the selected script without
**`git verify-commit` / `verify-tag` / `merge.verifySignatures`**. A malicious
selected commit or tag can therefore own every container, provider token, and
project secret once an operator applies it.

- **Existing mitigations:** the update requires an explicit operator action;
  semantic-version tags pass the repository release classifier before the
  release workflow publishes them; Go dependencies are checksum-verified via
  `go.sum`.
- **Residual gap:** neither the installer nor updater requires signed commits
  or tags. Branch protection and release approval policy, if configured, live
  outside the repository. GitHub Actions used for release publication
  are pinned to mutable major tags such as `@v4`, although those workflows do
  not directly deploy production.

### 12. Unpinned/unverified upstream fetches baked in as root — **High**

**Tampering.** Several root-context fetches have no cryptographic integrity check: NodeSource `curl | bash` (major-version pinned only), the Go tarball (validated only by `tar -tzf` + the reported version string), `snap install lxd` (unpinned), and the `ubuntu:24.04` base image (floating). A compromise or MITM of these upstreams runs as root and can propagate into project containers on rebake.

- **Existing mitigations:** Caddy and GitHub CLI apt repos are GPG-signed; the Go install stages with backup/rollback; LXD's `ubuntu:` remote verifies image signatures; agent CLI and host versions are centrally pinned in one canonical manifest (`infra/versions.env` is a symlink).
- **Residual gap:** no SHA256/signature pinning on the fetches above; the base image is non-reproducible. Also note the npm agent CLIs are pinned by version but installed with lifecycle scripts enabled and no integrity hashes — a backdoored publish *at* the pinned version, or a poisoned pin commit, runs as root host-wide.

### Also in this boundary

- A `--github-token` PAT is embedded in `/opt/remote.futrx/.git/config` (0600, but root — and every agent runs as root); the Google client secret can transit `argv`/shell history when passed as an install flag.
- Production frontend builds use `npm install`, not `npm ci`, so the committed lockfile is not strictly enforced at deploy.
- The full infrastructure updater mutates the checkout, host, base image, and
  eligible workspaces incrementally and has no transaction-wide rollback if a
  later convergence step fails. The patch-only application deployer does stage
  its binary and restore the previous checkout/binary on restart or health-check
  failure.

---

## Prioritized recommendations

Roughly in order of risk reduction per unit effort:

1. **Gate the loose-chat path** (finding 1). At minimum require admin for loose-chat runs; better, run loose chats in a disposable container. This is any-invited-user → host-root.
2. **Isolate application web origins** (finding 20) — keep project-controlled scripts away from the main Remote API origin.
3. **Add a default disk quota** (finding 13) — move workspaces to a quota-capable pool or apply a project quota on the bind-mount source.
4. **Sign the update chain** (finding 3) — require verified signed commits/tags
   before the root updater re-executes selected code; preserve an explicit
   operator approval; SHA-pin GitHub Actions used for release publication.
5. **Finish validating credential sync-back** (finding 8): give Claude a server-backed identity check, clean up retired private run homes, cover providers without saved accounts, and scope provider authority per user/project if feasible (findings 7, 8).
6. **Harden auth details:** check `verified_email` + bind to `sub` (11); fix the rate-limiter IP source / set `trusted_proxies` (14); filter `/ws/workspace` events (15); add per-session revocation (16).
7. **Constrain the confused-deputy surface:** egress allowlist and/or secret-access policy for agents (6), enforced write-approval and URL allowlist for the Browser application (9).
9. **Treat `DATA_DIR` + root's home as secrets at rest** — encrypted backups, tight host access, and a plan for `session.key` rotation (18).

## What this model does not cover

This is a design/code review, not a penetration test or a formal audit. It does not include dynamic testing, fuzzing, dependency-CVE scanning, or review of the LXD/Caddy/kernel/agent-CLI code the platform depends on. The absence of a finding here is not a guarantee of safety. Report anything you discover per [SECURITY.md](../SECURITY.md).
