# Threat model

Use one Remote server for a group you trust. Projects separate files, applications, credentials and membership, but every project depends on the same host. A chat outside a project can execute directly on that host. Give unrelated customers separate installations when they require independent security boundaries.

Before inviting anyone, review [who can do what](02-workspaces/02-auth-users-and-access.md#project-access-rules).

1. Restrict host chat creation and saved agent accounts to the people who need them. Review existing loose chats too. Registered users can see them.
2. Use a separate project for each set of people and credentials. Use limited service accounts in shared browsers, applications and scheduled jobs.
3. Enable two-factor authentication, secure SSH access, encrypt backups and practice restoring the server.
4. Review the behavior of apps and tools before letting them handle confidential data. Test public previews with sample data.

## Scope and method

This guide describes the backend, browser client and installation code in the repository. Ratings combine the possible impact with the access needed. The numbered entries include historical findings and the controls that now address them. They are a guide to review, not a penetration test or a certification of a specific installation.

The standard installation runs Remote as root on the server. Project agents can run as root inside an unprivileged container and may act without interactive approval. A project member, an installed application and content an agent reads can each influence that work.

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

| # | Threat | Boundary | STRIDE | Severity |
| --- | --- | --- | --- | --- |
| 1 | Loose chats can run with host administrator privileges | Agent / Web | Elevation of privilege | **Critical** |
| 2 | Host tmux routes → host shell as root, no admin gate | Web | Elevation of privilege | **Resolved — routes removed** |
| 3 | Operator-selected update ref executes as root without commit/tag signature verification | Supply chain | Elevation of privilege | **High** |
| 4 | Any invited user reaches another project's application web service | Web | Elevation of privilege | **Resolved at edge** |
| 5 | Cross-container lateral movement over the shared LXD bridge | Container | Elevation of privilege | **Resolved — port isolation** |
| 6 | Prompt-injected agent exfiltrates secrets over unrestricted egress | Agent | Information disclosure | **High** |
| 7 | Provider credentials written to a project can be read by project processes | Secrets | Information disclosure | **High** |
| 8 | Untrusted container poisons host-canonical provider tokens via post-run sync-back | Secrets | Tampering | **High** |
| 9 | Browser application skill drives the user's live authenticated web sessions | Agent | Elevation of privilege | **High** |
| 10 | Project members can normally read secrets and share access | Secrets | Information disclosure | **High** |
| 11 | Google OAuth authorizes on an unverified email claim | Web | Spoofing | **High**¹ |
| 12 | Unpinned/unverified upstream fetches baked into host and every container as root | Supply chain | Tampering | **High** |
| 13 | A single workspace can exhaust host disk (no disk quota) | Container | Denial of service | **High** |
| 14 | Login rate limiter bypassed via `X-Forwarded-For` spoofing | Web | Spoofing | **Medium** |
| 15 | Workspace summary visibility | Web | Information disclosure | Mitigated for project and chat updates |
| 16 | Limited revocation of 30-day sessions | Web | Spoofing | **Medium** |
| 17 | Cross-origin browser requests / WebSocket handshakes | Web | Tampering | Mitigated (previously **Medium**) |
| 18 | Secrets at rest and exposure of the session signing key | Secrets | Elevation of privilege | **Medium** |
| 19 | `return_to` open redirect into untrusted preview/IDE subdomains | Web | Spoofing | **Low** |
| 20 | Project application content shares the platform browser origin | Web | Elevation of privilege | Mitigated (previously **High**) |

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

### 11. Google OAuth authorizes on an unverified email — **High** (conditional)

**Spoofing.** The Google userinfo response is decoded as `{id, email, name, picture}` — `verified_email` is never read ([`googleoauth/client.go`](../backend/internal/modules/auth/integration/googleoauth/client.go)) — and authorization is a bare normalized-email match against the invited-users list, never bound to the immutable Google `sub` or a hosted-domain (`hd`) ([`google_authenticator.go`](../backend/internal/modules/auth/service/google_authenticator.go)). An attacker who can get Google to emit an invited user's email while unverified logs in as that user, inheriting their memberships (and admin role, if that invited user is a role-admin).

- **Precondition:** Google OAuth must be admin-enabled (it is off until configured), and the target email must be on a domain where an attacker can create an account with that address unverified — realistic for custom/corporate domains, **not** for `@gmail.com` (Google won't present a gmail address unverified). The local bootstrap admin is immune (blocked from the Google path).
- **Residual gap:** reject `verified_email == false`, bind to `sub` on first login, and/or enforce an `hd` allowlist. None of these exist.

### 14. Login rate limiter bypassed via `X-Forwarded-For` — **Medium**

**Spoofing.** The 5-failures-per-5-minutes limiter on `/auth/local/login` and `/auth/local/claim` keys on the **leftmost** `X-Forwarded-For` value ([`login_limiter.go`](../backend/internal/modules/auth/transport/login_limiter.go) `localClientIP`), and Caddy is not configured with `trusted_proxies`, so it appends the real client IP rather than replacing the header. Rotating the spoofed value per request defeats the lockout entirely.

- **Existing mitigations:** argon2id (m=19 MiB) makes each guess CPU-costly; uniform error responses resist enumeration; the admin password minimum is 12 chars.
- **Residual gap:** key the limiter on the trusted rightmost hop / `RemoteAddr`, or configure `trusted_proxies`. There is no account-wide throttle to fall back on.

### 15. Workspace project and chat summaries — mitigated

The [workspace feed](../backend/internal/modules/workspacehub/service/feed.go) filters the snapshot and live summaries. For members, a project update rechecks membership. The connection updates its allowed projects and emits a removal when access is lost. Project chat summaries use that list. Administrators receive all projects.

Loose chats remain visible to registered users. Deletion events can carry identifiers outside the current list. Keep resource checks on reads and writes, and review the visibility of each new event type.

### 16. Session token lifetime and revocation — **Medium**

**Spoofing.** Remote issues a [session token](../backend/internal/modules/auth/service/session_codec.go) signed with [HMAC-SHA256](../backend/internal/modules/auth/service/signed_payload.go) that expires after 30 days. The browser sends this token in the [`remote_session` cookie](../backend/internal/modules/auth/transport/cookie.go). Anyone who obtains a copy can replay it until it expires or the server revokes it.

- **Password changes.** Changing the local administrator password records a per-account cutoff (`sessionsValidAfter`, in Unix nanoseconds) in the [session registry](../backend/internal/modules/auth/service/session_registry.go). On the next authenticated request, the server rejects tokens issued before that cutoff, even when single-session mode is off. The current browser receives a fresh token in the same cookie. Existing WebSocket connections remain open. Rolling back to a version that ignores the cutoff can make revoked tokens valid again until their original expiry.
- **Single active session.** When enabled in Settings → Security, a new login supersedes the previous session and logout revokes the active session. Two-factor authentication protects sign-in independently and does not change token revocation.
- **Residual risk.** With single-session mode off (the default), logout clears the browser cookie but leaves copied tokens usable. There is no idle timeout or way to revoke an individual token. A token leak raises the severity to High.

### 16b. Second-factor token and code handling

**Elevation of privilege.** The signed-payload envelope backing sessions, pending 2FA logins, and pending enrollments is one primitive keyed by the same `session.key` ([`signed_payload.go`](../backend/internal/modules/auth/service/signed_payload.go)), and the three payload shapes overlap on `email`/`exp`. Each codec therefore binds a distinct domain string into the HMAC, so a token minted for one purpose cannot verify as another.

- **Why it matters:** without domain separation the half-authenticated pending-login token decodes as a fully valid `Session`. A caller who knows only the first factor could present it as `remote_session` and skip the second factor entirely. The session codec deliberately keeps the empty domain so cookies issued before this existed still verify.
- **Replay.** A TOTP code is accepted for exactly one sign-in: `TwoFactorRecord.LastUsedTOTPCounter` records the matched time step and anything at or below it is refused (RFC 6238 §5.2). An observed code is otherwise usable for the rest of its ~90s window.
- **Single use.** Recovery codes are consumed under a per-account lock ([`keyed_mutex.go`](../backend/internal/modules/auth/service/keyed_mutex.go)), so two concurrent challenges cannot redeem the same code.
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

### 1. Loose chat → root code execution on the host — **Critical**

A [chat outside a project](../backend/internal/modules/chat/service/access.go) runs a supported agent on the host under the backend's account. In production that account is root. A mistaken instruction or untrusted input could affect every project.

[Creating or forking a loose chat](../backend/internal/modules/chat/service/permissions.go) is allowed for registered users by default. Restrict this permission, review saved account grants and limit registration to trusted people. Restricting creation alone does not hide existing loose chats. Use project chats for ordinary work.

### 6. Injected agent exfiltrates secrets over unrestricted egress — **High**

**Information disclosure.** Project secrets are injected into the agent's environment (`lxc exec --env KEY=VALUE`) and mirrored to `/workspace/.env` ([`secret_store.go`](../backend/internal/modules/project/storage/secret_store.go)), and the bundled `AGENTS.md` tells the agent the network is fully open and even how to enumerate tokens. There is no egress filtering ([`resources/manager.go`](../backend/internal/modules/container/integration/resources/manager.go) adds none) and no data-loss guardrail. Injected content (web page, project file, attachment) can steer the agent to read `GITHUB_SSH_KEY`, cloud tokens, etc. and POST them to an attacker endpoint.

- **Existing mitigations:** secret files are 0600 on the host; Codex drops `OPENAI_API_KEY` from container env; multiline values are kept out of persistent LXD env.
- **Residual gap:** no outbound allowlist, no exfiltration guardrail. The only "policy" is prose in the `browser` skill, and it covers browser writes only.

### 9. The Browser application drives the user's authenticated web sessions — **High**

**Elevation of privilege.** When the Browser application is installed and the `browser` skill is selected, the agent drives the **same** Chromium the user logs into by hand, through the `browser` command over CDP on `127.0.0.1:9222` ([`applications/b/browser`](https://github.com/futrx-com/remote-applications/tree/main/applications/b/browser/)). The agent inherits the user's cookies for whatever they signed into, and it reads page content — so a visited page can inject instructions to post, DM, buy, change settings, or read and exfiltrate private data on the user's behalf.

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
  ([`resources/manager.go`](../backend/internal/modules/container/integration/resources/manager.go)).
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

### 13. A single workspace can exhaust host disk — **High**

**Denial of service.** The managed profile caps memory/CPU/processes but sets **no disk quota** ([`resources/manager.go`](../backend/internal/modules/container/integration/resources/manager.go)). `/workspace` and the agent homes are **host bind mounts** under `/var/lib/remote/projects`, so writes go straight to the host filesystem — and LXD `size` quotas never apply to bind-mounted source devices. The default `dir` storage backend (`lxd init --auto`, no `--storage-backend`) doesn't support size quotas anyway. Any workspace running `dd`/`fallocate`/a runaway build fills the host root filesystem shared by LXD, the backend, `DATA_DIR`, and sshd — a host-wide DoS.

- **Existing mitigations:** memory/CPU/process caps (added after two real host takedowns) are enforced per cgroup; an admin-only per-project `root` disk `size` override exists but applies to the container overlay, not the bind mount.
- **Residual gap:** no disk ceiling by default. This is the exact gap the CPU/memory remediation left open. Fix with a project quota (XFS/btrfs) on the bind-mount source or a quota-capable storage pool with a default size.

### Related: `security.nesting=true` fleet-wide

Every container gets `security.nesting=true` ([`resources/manager.go`](../backend/internal/modules/container/integration/resources/manager.go)), which widens the kernel attack surface for a container-escape attempt. Chromium currently starts with `--no-sandbox`, so nesting is not providing a Chromium sandbox. Containers are unprivileged (no `security.privileged` anywhere), which is the main mitigation. Also note resource-cap convergence on the start path swallows its error (`_ = s.resources.Ensure(...)`), so a container can run without the intended default profile limits until a later successful reconcile.

---

## Boundary 4 — Credential lifecycle

Provider tokens, project secrets, the session key, the OAuth client secret, and the admin hash all live unencrypted under root's home / `DATA_DIR`. File mode 0600 keeps out non-root host users but is **no barrier to the root-uid agent or backend**, which own the files.

### 7. Project processes can read agent credentials — **High**

When a chat uses a saved account, Remote makes its credentials available to that run. Separate account and chat directories keep concurrent sessions distinct. A process with root access inside the project can still read files left there by other runs. Long-lived provider homes survive container replacement.

Grant account access narrowly and keep unrelated teams in separate projects. Review the project's existing credentials when access changes. Revoke or rotate exposed tokens with the provider. Removing a permission cannot recall a copy.

### 8. Untrusted container poisons saved provider tokens via sync-back — **High** — partially mitigated for saved Claude/Codex accounts

**Tampering.** After execution, including failed or canceled turns for rotating saved logins, the host **pulls** credential files the container wrote back, chmods 0600, and stamps `mtime` to now ([`runner/provider.go`](../backend/internal/modules/harness/integration/runner/provider.go), which copies Claude's and Kimi's logins back, [`credentials/files.go`](../backend/internal/modules/container/integration/credentials/files.go)). Saved Claude, Codex and Kimi accounts target the run's private host directory. Legacy logins only sync to canonical paths on success.

**Saved-account vault.** For Claude and Codex, each chat receives an immutable credential snapshot in a stable private provider home. Sync-back pulls only that home, then `CaptureRunCredential` admits a changed login into `agent-accounts.json` only after provider validation and an identity match with the account snapshot that started the run ([`account_service.go`](../backend/internal/modules/harness/service/auth/account_service.go)). A foreign or identity-less login is not saved, and the vault copy overwrites the private home before the next run. If an administrator reconnected the account meanwhile, the newer vault credential wins. Another chat's files are never changed by this path. The canonical host login changes only when the captured account is the active one, and then receives the validated vault credential, the same credential activating that account writes; a login pulled from a container never reaches the host without that validation and identity match. Named API keys for Claude Code or Codex with other providers' models (`withclaude-*`, `withcodex-*`, such as MiniMax (Claude)) never enter credential sync: the selected opaque key is resolved in memory and injected only into that run's environment.

- **Existing mitigations:** directory sync uses basenames only (no path traversal); saved-account files are scoped per chat; pulled credentials are validated and identity-checked before entering the vault; a reconnect wins over a stale concurrent run; Codex validation refreshes through OpenAI.
- **Residual gap:** Claude's identity comes from the local `oauthAccount` profile and its validation (`claude auth status` plus an expiry check) never contacts Anthropic, so a container that keeps or forges the selected account's profile around foreign or unusable tokens can still poison that saved account in the installation-wide vault. Codex's server-backed refresh gives stronger identity evidence. Without a saved default, the legacy canonical sync path remains: a project can poison credentials later used elsewhere. Private run-account files also persist in the project's mounted provider home until the project is removed. The vault itself is plaintext at rest (finding 18).

### 10. Project secrets and membership — **High**

Members normally manage both secrets and membership. Administrators can limit these actions through [permissions](dev/permissions.md). Membership changes only apply to registered users. Restricting the secret editor still leaves the project's generated `.env` and process environment available to tools and agents with enough access. Scope each secret to one project and use the minimum privileges it needs.

### 18. Sensitive files on the server — **Medium**

The server stores the session signing key, saved provider credentials, SMTP and OAuth settings, and project secrets in restricted files without application-level encryption. The local administrator password is hashed. Disclosure of `session.key` compromises session integrity until the key is replaced.

Protect the data directory, provider homes, logs and backups. Restrict host access, encrypt backup copies, and plan for revoking credentials, rotating keys and signing users in again after an incident.

---

## Boundary 5 — Host → upstreams (supply chain and operations)

The installer, updater, and base-image build pull code or packages as root from
GitHub and external registries. Release CI runs separately on GitHub-hosted
runners and does not deploy production.

### 3. An unsigned selected update ref executes as root — **High**

**Elevation of privilege.** Production is not deployed automatically from a
push. An operator explicitly invokes the in-app updater or `infra/update.sh`,
but that root-run updater fetches and hard-resets to a requested tag/ref (or
the latest release tag), then builds and execs the selected release's
`remote-infra` without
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

1. Limit access to host execution and consider container isolation for loose chats (1).
2. Keep application content on separate origins and preserve project authorization checks (4, 20).
3. Monitor disk usage and apply quotas where supported (13).
4. Verify software provenance before running updates with administrator privileges (3, 12).
5. Strengthen provider-side credential validation and remove retired account files (7, 8).
6. Check external identity claims, review trusted proxy settings and improve individual session revocation (11, 14, 16).
7. Limit agent credentials, outbound access and browser sessions to what each workflow needs (6, 9, 10).
8. Encrypt backups and rehearse credential rotation and recovery (18).

## What this model does not cover

This is a design/code review, not a penetration test or a formal audit. It does not include dynamic testing, fuzzing, dependency-CVE scanning, or review of the LXD/Caddy/kernel/agent-CLI code the platform depends on. The absence of a finding here is not a guarantee of safety. Report anything you discover per [SECURITY.md](../SECURITY.md).
