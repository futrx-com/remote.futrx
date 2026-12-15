# Known limitations

These are the constraints worth understanding before you deploy or rely on remote.futrx. They are current, deliberate consequences of the design — not a bug list. Security-specific limitations are analyzed in depth in the [threat model](threat-model.md); this document covers operational, scaling, and functional limits. Everything here is drawn from the code as it stands.

## Scale and availability

- **Single server, single process.** The backend is one systemd unit bound to `127.0.0.1:7682` on the same host as Caddy and LXD. Conversations live in authoritative SQLite with an exclusive backend/importer lease; other platform stores remain local files. A second backend is unsupported and cannot acquire the conversation store lease. There is no clustering, load balancing, failover, or multi-node support. If the server dies, everything (app, workspaces, previews, IDEs) is down. *(`backend/cmd/infra/templates/remote.futrx.service.tmpl`, `backend/internal/*/storage/`)*
- **Capacity is bounded by the one host.** Projects, chats, and exposed ports all consume resources on a single box. The "unlimited projects/chats/ports" framing is a server-bound statement, not a product guarantee.
- **No horizontal scaling of any runtime component.** The run hub, workspace hub, tus upload store, login limiter, and archive-download semaphore are all in-process. Slow WebSocket subscribers are dropped once their buffer fills.

## Data, durability, and backups

- **No external database service.** Conversations use `DATA_DIR/conversations.sqlite` with WAL transactions, full synchronous durability and an exclusive process lease. Other JSON stores retain their own durability behavior and do not participate in the conversation transaction. SQLite permits one writer at a time per database; large concurrent workloads need measurement. *(`backend/internal/modules/chat/storage/`)*
- **Backups remain operator-managed.** Use a supported SQLite online backup for the conversation database, and separately protect other Remote state, native provider homes and workspaces. Copying only the live SQLite main file can omit WAL changes. Git safety checkpoints protect code rather than chat or harness state. See [conversation backup and recovery](dev/conversation-storage.md#backup-recovery-and-rollback).
- **Conversation history grows without automatic retention.** Event payloads, indexes and retained branch history consume host disk. Native harness stores also retain their own data. The authoritative SQLite database must never be deleted as a cache. Large history handoffs are not silently truncated, but can exceed native input limits.
- **No cross-store transactions.** Project metadata, membership, and secrets are three separate files that can go out of sync. Deleting a project does not cascade-delete chats that reference it; deleting a user does not sweep their project-access records.
- **Secrets are plaintext at rest.** Project secrets, the Google OAuth client secret, and the session signing key are unencrypted files (mode 0600). Encryption at rest is not provided. See the [threat model](threat-model.md).

## Platform and deployment

- **Ubuntu/Debian only.** The installer hard-exits on any other distro and assumes systemd, Caddy, root execution, public DNS pointing at the box, and outbound reachability to Let's Encrypt. LXD is normally installed through snap. Inside an unprivileged Proxmox LXC, the installer uses Debian's native LXD package because snap requires host SquashFS/AppArmor facilities that are not exposed by default. The outer container must still have nesting enabled and delegate UID/GID `1000000-1065535`; the installer refuses to replace Remote's unprivileged project containers with privileged ones when that range is missing. There is no air-gapped, Docker, or non-Linux deployment path. *(`infra/install.sh`, `backend/cmd/infra/environment.go`, `backend/cmd/infra/internal/lxd`)*
- **Debian's native LXD cannot run containers under a kernel that mediates AppArmor Unix sockets.** Debian 12 and 13 ship LXD 5.0.2, whose generated AppArmor profiles carry no Unix-socket rules. When the outer host gives the guest its own AppArmor namespace and its kernel mediates Unix sockets (Ubuntu 24.04 kernels; verified with a Debian guest nested in LXD on Ubuntu 24.04), the kernel denies LXD's dnsmasq (`lxd init` fails with `dnsmasq: cannot open log : Permission denied`) and every project container (`lxd forkstart ... exit status 1`). Remote will not run them unconfined. Proxmox kernels are Ubuntu-based, so check `dmesg | grep 'apparmor="DENIED"'` there; if it shows these denials, use a VM. *(`backend/cmd/infra/internal/lxd`)*
- **Ubuntu inside an unprivileged Proxmox LXC still uses snap LXD.** The native-package path is Debian-only. An Ubuntu guest needs nesting enabled on the outer container (and the host facilities snap needs); without it LXD does not start. Use a Debian guest or a VM instead. *(`backend/cmd/infra/internal/lxd`)*
- **Only iptables and UFW firewalls are managed.** Container forwarding is allowed through iptables (`FORWARD` or Docker's `DOCKER-USER`), and an active UFW gets the 80/443 and LXD bridge rules. Hosts whose firewall is nftables-only or firewalld are not configured: allow forwarding to and from `lxdbr0` and the bridge's DHCP/DNS yourself, or containers lose IPv4. *(`backend/cmd/infra/internal/network/forwarding.go`, `backend/cmd/infra/install.go`)*
- **IPv6-only hosts are unsupported.** The DNS check, the bridge's container DNS pin, container egress, and several downloads assume public IPv4.
- **Ubuntu 22.04 can conflict over `libnode72`.** Ubuntu's own `nodejs` package and its `libnode72` block NodeSource's `nodejs`, and the installer stops at the Node step. Remove them first (`sudo apt-get remove nodejs libnode72`) and re-run.
- **The Caddy release lookup uses the unauthenticated GitHub API.** A host without Caddy finds Caddy's latest release through `api.github.com`, which allows 60 requests an hour per IP address, so on shared or NAT'd addresses the install can stop at the Caddy step until the limit resets. Remote's own release selection reads git tags and is not affected. *(`backend/cmd/infra/internal/caddy/installer.go`)*
- **The backend runs as root.** With `KillMode=process`, a compromise of the app process is a compromise of the host. There is no privilege separation for the backend. *(`backend/cmd/infra/templates/remote.futrx.service.tmpl`)*
- **The installer disables SSH password login.** Confirm your SSH key works before running it (this is called out in the README, and repeated here because it is easy to lock yourself out).
- **Infrastructure updates hard-reset the installed checkout.** `update.sh`
  selects the requested release tag/ref and defaults to the latest release tag,
  so any local source changes are discarded. It converges the host,
  application, base image, and workspaces incrementally, with no
  transaction-wide rollback if a later step fails. A patch-only application
  update (`remote-infra update --kind=application`) is narrower and does
  restore its previous checkout/binary when build, restart, or health
  validation fails.

## Updates and workspace upgrades

- **Container upgrades are lossy outside `/workspace`.** Upgrading to a new base image re-clones the container: only `/workspace` and the agent homes (bind mounts) survive. Anything installed in the rootfs — ad-hoc `apt`/`npm` installs, caches, system config — is lost on every upgrade. *(`backend/cmd/infra/workspaces.go`)*
- **The updater's active-run skip is currently unreliable, and the app goes down during recycling.** The intended default is to skip containers with a running agent, but the busy-process matcher does not match every provider command shape and can classify active work as idle. Coordinate a maintenance window or use `--skip-workspaces` while agents are active. The recycle step also stops the main backend service for its duration, so updates that recycle workspaces take the whole UI down. `--include-busy` explicitly permits disruptive recycling; it is not needed to trigger the current detector gap.
- **A plain `install.sh` re-run can leave a stale base image.** The base-image build is skipped when the alias already exists; only `update.sh` (which forces a rebuild) or the runtime self-heal converges containers to new agent-CLI pins.

## Resource management

- **Default per-container caps are fixed in the binary and applied best-effort.** The backend-managed LXD profile targets 4 GiB memory, 6 CPUs, and 2000 processes (added after two real host takedowns — an ffmpeg CPU peg and a Node OOM). Changing the fleet default means editing source and redeploying. Launch attempts to restore the profile, but default-convergence errors are swallowed; explicit project overrides fail launch when they cannot be applied. Heavier workloads need a per-project override. *(`backend/internal/modules/container/integration/resources/manager.go`)*
- **No default disk quota, and no cap on project count.** A single workspace can fill the host disk, and any invited user can create unlimited projects/containers (each `boot.autostart=true`, so a host reboot starts them all at once). The per-container caps bound one container, not the aggregate. See the [threat model](threat-model.md) for the DoS implications.
- **Local sign-in and password changes limit failed attempts.** Chat/agent runs, project creation, terminal/IDE sessions, and uploads (up to 10 GiB) have no per-user request-rate or quota limit.
- **No audit logging and no metrics endpoint.** There is no record of who created/deleted projects, read or changed secrets, ran agents, or invited users (the code has a placeholder comment where caller identity is discarded). Forensics rely on generic journald output. There is no Prometheus/OpenTelemetry instrumentation.

## Authentication and access

- **One password account.** Only the first-claimed local admin uses a password; every other user must sign in through Google OAuth. Until an admin configures Google client credentials, the box is effectively single-user, and users without a Google account can never log in. *(`backend/internal/modules/auth/`)*
- **No password reset flow.** Recovering a lost owner password requires manually deleting `local-admin.json` on the host, then running `sudo remote setup-token` to print a fresh setup link (deleting the credential alone leaves the claim gated).
- **TOTP 2FA, single-active-session enforcement, sign-in history, and recovery-code alerting exist but are opt-in per account, off by default, and each independently toggleable** from Settings → Security. An account that leaves all four off is unaffected by any of them: no history or recovery-code alert. The server still checks the password-change cutoff. There is still no admin-facing "force disable 2FA" affordance for a member who has lost both their authenticator and all recovery codes — the local admin's only lever today is manually deleting that account's `DATA_DIR/twofactor/<hash>.json` file on the host, mirroring the existing `local-admin.json` recovery path above. Note also that TOTP codes are single-use: signing in twice inside the same 30-second step requires waiting for the authenticator to roll to the next code.
- **Individual sessions cannot be revoked on demand.** Changing a local password invalidates the account’s previous sessions. Single active session enforcement is optional. Turning that preference on makes a new login on any device immediately invalidate the account's previous session.
- **Flat admin/member roles.** There is no per-project "owner" tier. Any project member can read and change that project's secrets and edit its membership. Sharing a project shares its secrets.
- **Public sharing covers app previews only, and is bearer-token access.** A project member can hand out a time-boxed public link to one `<slug>--<port>.dev.<host>` preview (default 24h, max 30 days, revocable, SHA-256-hashed at rest). Everything else — application web routes, Chromium's DevTools port, and the main application — still requires an invited account, and there is still no way to give an outsider read-only access to chats or files. Anyone who obtains a link is the viewer: there is no per-recipient identity, no password on the link, and no audit trail of who opened it. *(`backend/internal/modules/projectshare/service/`)*

## Agents

- **Agent modules are compiled in, not runtime plugins.** Each provider package
  owns a validated factory combining its adapter, auth, feature policy, and
  provisioning profile. A new integration still requires an explicit reviewed
  factory entry in `builtin.CLIs` (`internal/modules/harness/integration/builtin`), followed by a rebuild and
  deployment.
  Remote does not load third-party provider modules from configuration or
  shared objects.

- **The saved-account vault is host-wide.**
  Claude, Codex, Kimi, and Antigravity can each retain several named
  subscription logins. A chat
  selects one account, and Remote materializes it in a stable private provider
  home keyed by account, project, and chat; concurrent chats may therefore use
  different accounts without switching one shared credential file. The vault
  is still installation-wide rather than per-user or per-project: anyone who
  can use a provider can consume any saved account exposed by the installation.
  A reconnect must sign in to the same account.
  If the selected credential cannot be written to the host, the selection
  still stands and the request reports the failure; Remote writes it again
  before legacy runs that have no saved account and refuses those runs while
  that keeps failing.
  Codex validation asks the Codex app server to refresh the account; Claude's
  `claude auth status` reads only local files, so a Claude account whose
  tokens were revoked upstream is detected on its next run rather than when it
  is selected. Claude's account identity also comes from the locally stored
  profile, so Remote cannot tell when a project container keeps that profile
  but swaps the tokens it syncs back (see
  [threat model](threat-model.md) finding 8). Kimi validation only checks that
  the saved refresh token has not expired, because Kimi has no headless account
  check; a Kimi account revoked upstream is detected on its next run.
  Antigravity validation asks `agy models`, which needs a working Google login.
  Kimi and Antigravity tokens name no plan, so their saved accounts show no
  plan. An Antigravity account's runs get a `HOME` of their own that links the
  rest of the user home, so a tool that resolves `~` sees those links rather
  than the real folder.
- **Keys for other providers' models are installation-wide named API keys.**
  [Claude Code or Codex with another provider's models](02-user-guide/10-global-settings-users-providers.md#use-other-models-with-claude-code-or-codex),
  such as MiniMax (Claude) or MiniMax (Codex), use administrator-managed keys.
  Each key is stored in a
  mode-`0600` control-plane file without application-level encryption, and only
  the chat's selected key is injected into that run. Each provider uses a
  separate runtime home under `/root/.withclaude` or `/root/.withcodex`, but
  container root can also read the other mounted provider
  homes; that separation is not a security boundary.
- **Codex's API-key guard inspects only the host record.** Remote rejects a
  host `auth.json` explicitly marked `apikey`, clears `OPENAI_API_KEY`, and
  pushes the host record over the project copy before every project run. An
  agent can still switch its project copy to API-key mode during a run; a
  successful pull detects that only afterward, and the sync error is logged
  without failing the completed run.
- **The supported Antigravity authentication flow is project-local.** Users
  run `agy` in the project Terminal. Its credential and conversation state
  under `/root/.gemini/antigravity-cli` is a durable provider mount and survives
  container replacement. It remains shared by everyone with access to that
  project. A loose chat can use operator-prepared host `agy` state, but Remote
  exposes no host Antigravity login UI and a loose-chat Terminal cannot create
  that state.
- **Run control does not survive a backend restart.** Agent runs are owned by in-process state around an `lxc exec` child. A backend restart loses the run lock, cancellation handle, and event-stream ownership. With the production unit's `KillMode=process`, the child may remain alive but orphaned rather than being killed. There is no server-side run persistence, reattachment, or restart recovery.
- **One backend run per chat; interactive queueing remains browser-owned.** A
  direct concurrent run request is rejected. Drafts and queued prompts are
  mirrored to per-tab `sessionStorage`, so they survive navigation and reloads
  in that tab, but not tab closure or another tab/browser/device. A background
  chat's queue sends only after that chat is opened again. Use scheduled tasks
  for host-owned future work.
- **Portable history cannot recreate native session state.** Forks and rewinds
  prefer native forks at saved checkpoints. Missing or unsupported checkpoints,
  including older history without them, and missing-session recovery start
  fresh with retained user and assistant messages, tool calls/results and
  attachments. A harness switch delivers the giver's native context, which
  the giver compacts on a fork when it does not fit the receiver. Antigravity
  cannot compact as a giver, so its history is trimmed from the oldest turn
  instead, losing early details. A receiver can reject an export that exceeds
  its input capacity.
- **Provider Plan modes differ.** Remote forwards provider-native Default and
  Plan modes instead of adding workflow prompts. Claude Plan is read-only;
  Codex Plan, also in Codex with other providers' models, uses a Codex-harness
  collaboration-instruction preset
  rather than an OS-level read-only sandbox. Default project runs bypass provider approvals,
  and Remote has no human-confirmation gate for irreversible or external
  actions.
- **Provider-specific gaps.** Kimi reports no usage data. Its discovered per-model
  Thinking choice is displayed and saved but is not forwarded to the Kimi run,
  and the currently pinned Kimi CLI rejects its advertised Plan flag with the
  prompt mode Remote requires. Antigravity print mode exposes plain streamed
  text rather than structured tool/usage events, and Browser MCP is
  unavailable. Model catalogs
  reflect the installed CLI, its configuration,
  the signed-in account, and current entitlements; they are not a promise that
  every provider model in existence is available to that account. Claude Fast
  mode requires an eligible Opus model, usage credits, and provider/account
  enablement. Failed Claude tool calls are currently rendered as successes.
- **Capability catalogs can lag external changes.** A fully live catalog is
  cached in backend process memory for 24 hours; any fallback or warning uses a
  2-hour TTL. CLI, configuration, and entitlement changes do not directly
  invalidate it. Managed authenticated-state changes and completed-login
  revisions detected by the browser, plus the sidebar's project **Start**
  action, request selected refreshes; intermediate login-status changes, the
  Project workspaces Start/Restart actions, and terminal-based changes such as
  Antigravity login require **Refresh models**. Restarting the backend clears
  the entire cache. Provider-level fallback and
  partial-discovery warnings are present in the API but, except for the
  Antigravity sign-in disable reason, are not currently rendered in the
  composer.

## Scheduled tasks

See the [Scheduled Tasks limitations](https://github.com/futrx-com/remote-applications/blob/main/applications/s/scheduled-tasks/docs/limitations.md).

## Previews, IDE, and the Browser application

- **Preview ports must be 4–5 digits.** The dev-URL scheme only routes ports 1024–65535 (`<slug>--<port>.dev.<host>`). A server on port 80/443/999 inside the container cannot be exposed without rebinding higher.
- **Loopback-bound apps can't be previewed.** Port discovery deliberately excludes `127.0.0.1` binds, because Caddy proxies to the container's bridge address. Bind to `0.0.0.0` to get a preview URL.
- **On-demand TLS means first-hit latency and CA dependency.** Each new project/port triggers an individual Let's Encrypt certificate at first visit, with a hard dependency on the CA being reachable and exposure to per-domain rate limits as projects × ports grow. There is no DNS-challenge wildcard option.
- [Browser limits and shared profile behavior](https://github.com/futrx-com/remote-applications/blob/main/applications/b/browser/docs/user-guide.md#security-and-operating-boundaries).
- **Launch provisioning is best-effort.** Credential seeding and skill links swallow their errors, so a container can come up missing credentials. Project applications are installed explicitly; install errors surface through their application status.

## Workspace tools and files

See application-owned limits for [File Manager](https://github.com/futrx-com/remote-applications/blob/main/applications/f/file-manager/docs/limitations.md),
[Terminal](https://github.com/futrx-com/remote-applications/blob/main/applications/t/terminal/docs/limitations.md),
and [Git History](https://github.com/futrx-com/remote-applications/blob/main/applications/g/git-history/README.md#limits).

- **Git History needs a project.** It runs Git only inside the project container, never on the Remote server, so chats outside a project, which have no container, have no History drawer. Its backend answers any project member; the `workspace.git.use` permission no longer restricts it.

## Frontend

If your connection drops, Remote shows an offline page. Reconnect to open a
chat or continue working with project files. The offline page also appears in
the installed web app, which can receive push notifications.

The Terminal application can reconnect to the same shell after a dropped
connection. It closes the shell after ten minutes without a viewer. Stopping,
restarting, or upgrading the application ends all its shells.

Remote's gateway checks project membership before forwarding requests to the
Terminal application. Inside the container network, the Terminal service
listens without its own login, like other application web services.

- **No URL routing.** The active chat, current view, and open drawers are all in-memory state — a page refresh loses your selection, and nothing is deep-linkable.
- **The PWA is not an offline workspace.** The main app is installable and can
  receive Web Push notifications, but navigation remains network-first. Its
  service worker caches only a self-contained offline status page, not the app
  shell, chats, API data, or project content. Work cannot continue without a
  connection.
- **Automated tests cover only pure state modules.** Hooks, transport, API clients, and UI components are untested by the frontend test suite.
