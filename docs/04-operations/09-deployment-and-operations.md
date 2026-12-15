# Deployment and operations

Remote runs on one Ubuntu or Debian server. A teammate can close their laptop while a project processes a report. Keeping that work available depends on the server, Remote, the project and any applications the task needs.

| What you need to do | Where to start |
| --- | --- |
| Set up Remote for the first time | [Quick start](../01-overview/02-quick-start.md) |
| Check a release or update an app | [Update flow](#update-flow) |
| Protect work before maintenance | [Storage layout](../03-platform/07-data-and-frontend-state.md#host-storage-layout) and [backup procedure](../dev/conversation-storage.md#backup-recovery-and-rollback) |
| Restore tools after replacing a container | [Project setup script](#restoring-project-tools) |
| Check an unavailable project | [Health and recovery](#health-and-recovery) and [operational commands](#operational-commands) |

## Installation flow

Before you install, test SSH key access in a separate session. The installer disables password and keyboard-interactive SSH login. Verify that the server has public IPv4, that ports 80 and 443 are reachable and that DNS covers the main host, app subdomains and preview subdomains.

### Which installer runs

The public installer starts from `main` and selects the latest complete numeric release tag unless you specify a ref. [Remote 0.48.0](https://github.com/futrx-com/remote.futrx/releases/tag/0.48.0) uses `backend/remote-infra` for installation and updates. The diagram below follows that release.

If you select a release that predates `remote-infra`, such as 0.47.1, the 0.48.0 installer stops and prints the command for that release’s own installer. Review the command and run it separately if you intend to install that version. For an existing 0.47.1 server, see [Operational commands](#operational-commands).

```mermaid
flowchart TD
    Start["Run infra/install.sh with hostname"] --> Parse["Validate options, root, and distro"]
    Parse --> Packages["Install git, curl, ca-certificates if missing"]
    Packages --> Clone["Clone main, or move the existing checkout to main or the --ref candidate"]
    Clone --> Go["Install that checkout's pinned Go and build backend/remote-infra"]
    Go --> Exec["exec remote-infra install"]
    Exec --> Select["Select the latest release tag, or --ref"]
    Select --> Legacy{"Release predates remote-infra?"}
    Legacy -->|"Yes"| Shell["Stop and show the older release’s install command"]
    Legacy -->|"No"| Moved{"Checkout moved?"}
    Moved -->|"Yes"| Handoff["Install the release's Go pin, build its remote-infra, exec it with --selected"]
    Handoff --> Select
    Moved -->|"No"| DNS["Check public DNS"]
    DNS --> Deps["Install base packages and pinned host dependencies"]
    Deps --> Agents["Converge catalog-declared host agent CLIs"]
    Agents --> Build["Build frontend and Go backend"]
    Build --> Proxy["Render, validate, and reload Caddy"]
    Proxy --> Service["Install and start systemd backend service"]
    Service --> Health["Poll backend health for up to 30 seconds plus 2 seconds per registered project"]
    Health --> Image["Build reusable LXD workspace image"]
    Image --> SSH["Disable SSH password authentication"]
    SSH --> Heal["Enable minutely LXD IPv4 repair timer"]
    Heal --> Ready["Open app and claim administrator"]
```

The shell installer does only what must happen before Go exists. It installs
`git`, `curl`, and `ca-certificates` when they are missing, shallow-clones
`main` into `/opt/remote.futrx` (or moves an existing checkout to `main`, or to
the `--ref` candidate), installs the Go release that checkout's
`infra/versions.env` pins, builds `backend/remote-infra` from
[`backend/cmd/infra`](../../backend/cmd/infra), and execs
`remote-infra install`. A pre-rename `/opt/remote.futrx.dev` checkout is
prepared in place; `remote-infra` moves it to the canonical path.

`remote-infra install` selects the release: the highest complete numeric
release tag, or the `--ref` candidate. When switching to another Go-based release, it installs that release's Go pin, builds that release's
`remote-infra`, and execs it with `--selected`, so the host is always converged
by the selected release's own code and never by a mix of two commits. Install
and update share this one hand-off. The boot-time forwarding unit, the IPv4
repair timer, and the in-app application updater run the same binary.

### Cross-release contracts

Several releases' code meets on one host, so these interfaces must stay
backward compatible:

| Contract | Caller | Guarded by |
| --- | --- | --- |
| `bash <install-dir>/infra/update.sh --ref=<tag>` after the checkout is reset to `<tag>`, with `FUTRX_INSTALL_DIR`, `FUTRX_LEGACY_INSTALL_DIR`, `FUTRX_UPDATE_REEXECED=1`, and `FUTRX_UPDATE_PROGRESS_PATH` | Older backends' in-app updater | `infra/tests/release-entrypoints-test.sh`, `updatecli_client_test.go` |
| `sudo bash infra/update.sh [hostname] [--ref=X] [--include-busy] [--skip-workspaces] [-h]`; `FUTRX_UPDATE_SELECTED_REF` is the ref when `--ref` is absent | Operators, older updaters' re-exec | `release-entrypoints-test.sh`, `update_test.go` |
| `remote-infra install … --selected` and `remote-infra update … --selected` accept every flag an earlier release passes | An older `remote-infra` handing over to a newer one | `handoff_test.go` |
| `infra/install.sh` re-executed with `FUTRX_INSTALL_REEXEC_SECRETS_FD` (NUL-separated GitHub token and Google client secret), `FUTRX_INSTALL_CHECKOUT_SELECTED=1`, `FUTRX_CHECKOUT_REF`, and `FORCE_REBUILD_BASE_IMAGE=1`, mapped to `--selected`, `--checkout-ref`, and `--rebuild-base-image` | Older installers after selecting a release | `release-entrypoints-test.sh` |

Credentials never appear in a long-lived command line: the GitHub token is used
only for the clone and stays in the owner-only `.git/config`, and the Google
client secret reaches `remote-infra` in `FUTRX_GOOGLE_CLIENT_SECRET`, which it
removes from its environment before starting any child process.

## Installed components

| Component | Purpose |
| --- | --- |
| `/opt/remote.futrx` | Application checkout, built binaries (`backend/remote`, `backend/remote-infra`), frontend assets, infrastructure scripts, and data |
| `remote.futrx.service` | Go backend on loopback port `7682` by default |
| Caddy | Public HTTPS, compression, authentication, and proxy routing |
| LXD | Project-container runtime and base-image store |
| Catalog-declared host agent CLIs | Local binaries for host-scoped execution and managed authentication |
| `futrx-remote-dev-base` | Reusable Ubuntu workspace image |
| `.lxd` DNS integration | Resolves container names through the LXD bridge |
| Container API DNS pin | Resolves the installation's public hostname to the LXD gateway for container-to-host HTTPS |
| `futrx-lxd-forward.service` | Re-allows `lxdbr0` through a restricted `FORWARD` chain (Docker's `DROP` policy) at boot; rewritten first on every install and update |
| `lxc-ipv4-heal.timer` | Every minute, re-applies the container forwarding rules and repairs running containers that lose IPv4 (`journalctl -t lxc-ipv4-heal`) |
| Main application PWA | Installable chat/control surface, Web Push, and a network-failure offline page |

## Package repository failures

Host package refreshes use APT's strict error mode: unavailable required
repositories and signature verification errors stop installation or updates.

If Caddy is already usable and its stable Cloudsmith repository returns
HTTP 402, `remote-infra` retries with temporary copies of the APT source files
that omit only that repository. Ubuntu/Debian, NodeSource, and custom sources
retain their signature settings and must refresh successfully. It logs the
recovery; it does not edit the host's source files or disable APT
signature verification. Genuine Caddy signature errors do not qualify for
this recovery. The same behavior applies to NodeSource's setup refreshes,
which run `remote-infra apt-get` as their `apt-get`. `remote-infra` refreshes
APT on every install and update, before installing missing packages. The
shell bootstrap refreshes APT, without the recovery, only on a host that
lacks `git`, `curl`, `ca-certificates`, or `jq`, which a host with Caddy
installed already has.

Fresh installations download the official Caddy Debian package from its
latest stable GitHub release, check its published SHA-512 checksum and package
metadata, then install it through APT. They do not add a Cloudsmith source.
Existing Caddy binaries and administrator-managed package sources are kept.

Regression tests: `go test ./cmd/infra/internal/apt ./cmd/infra/internal/caddy`
in `backend/`. Validate the full updater on QA with
the failing repository still configured; manually disabling it does not test
the production recovery path.

## Build flow

```mermaid
flowchart LR
    Frontend["Preact and TypeScript source"] --> Vite["tsc and Vite build"]
    Vite --> Public["backend/public embedded assets"]
    GoSource["Go source"] --> GoBuild["go build"]
    Public --> Binary["Single remote binary"]
    GoBuild --> Binary
    Binary --> Systemd["remote.futrx.service"]
```

The backend embeds the compiled frontend, so Caddy only needs to proxy the main origin to the Go process.

The Vite build fingerprints the bundle's `index.html`, which lists its
content-hashed scripts and stylesheets. The page includes the fingerprint in
`<meta name="remote-build">`, and the server also returns it from the
uncached `/build.json` endpoint. An open page compares the values and reloads
after a deploy changes the frontend. See [Frontend build after a deploy](#frontend-build-after-a-deploy).

## Host agent CLI convergence

After the host toolchain is available and the target checkout is selected, the
application step builds the explicit compiled-in agent module catalog and runs
`backend/cmd/install-host-agents`, which selects profiles for modules declaring
the `host` execution scope. A host-scoped local CLI module supplies a profile;
a host-only remote integration may omit one and requires no local install.
Each profile originates from the provider's local `NewFactory()`/`Profile()`;
the installer applies the catalog without provider-specific branches.

For each selected profile, the installer runs the provider-declared version
arguments against its application-managed executable under
`/opt/remote.futrx/data/host-clis/bin` and compares the detected semver with the
exact pin (or checks binary existence when version checks are disabled). npm
and standalone-script installers target the same managed prefix. The installer
and backend service put that directory first on `PATH`, and convergence rejects
any state where ordinary command resolution selects a different executable.
The global
`config.HarnessOptions.HostCLIVersionTimeout` currently caps each host version
command at 15 seconds. The installer
installs stale/missing npm CLIs at the exact package pin or runs the profile's
pinned install script, then applies the profile's post-install verification
policy with a fresh version-probe budget from that same global setting. The
provider-declared profile timeout bounds only the mutating install command.
Providers are converged sequentially because they share the managed prefix.
Each install runs in an
isolated process group; cancellation terminates its descendants before the
updater returns. Any provider-scoped install or verification error aborts the
infrastructure step. Preview the derived plan without changing the host:

```bash
cd /opt/remote.futrx/backend
go run ./cmd/install-host-agents --plan
```

The same profile CLI policy is consumed by the project base-image and runtime
repair paths, preventing a second provider list from drifting away from host
execution. A CLI pin or module-profile change therefore requires the full
infrastructure update; the application-only deployer does not rerun host
convergence or rebuild project images.

## Public routing

```mermaid
flowchart TD
    Internet["Internet"] --> Caddy
    Caddy --> Main["host → Go backend"]
    Main --> Launch["/apps/slug/app → redirect to installation origin"]
    Caddy --> AppWeb["label--project.host → Go gateway → declared project web port"]
    Caddy --> Preview["slug--port.dev.host → slug.lxd:port"]

    Preview --> Auth["forward_auth /auth/verify"]
    AppWeb --> Membership["project membership and running install"]
    Preview --> TLS["on-demand TLS checked by /internal/tls-ask"]
```

Caddy validates its rendered configuration before replacing the live file. On-demand certificate requests are accepted only for existing project previews and running web installations with permitted hostname formats. Configure `*.<host>` DNS for installed applications.

## Container-to-host API DNS

Application tools in project containers call the public installation origin at
`https://<hostname>/agent-api/applications`. If the host's `/etc/hosts` maps that
hostname to `127.0.1.1`, the bridge's dnsmasq can expose the loopback answer to
containers. A container then connects to itself instead of the host API.

The installer's bootstrap step installs `dnsutils` for `dig`. During host
dependency convergence, `remote-infra install` detects the `lxdbr0` IPv4
gateway and applies the container API DNS pin
([`backend/cmd/infra/internal/network`](../../backend/cmd/infra/internal/network)).
It preserves custom `raw.dnsmasq` settings outside its marked block and writes:

```text
# BEGIN remote.futrx container API DNS
no-hosts
host-record=<installation hostname>,<bridge gateway IPv4>
# END remote.futrx container API DNS
```

`no-hosts` prevents the bridge DNS from importing the host's `/etc/hosts`.
Other host aliases from that file therefore stop being exposed to containers;
LXD container/DHCP records and explicit custom DNS records remain available.
The exact-hostname pin avoids public-IP hairpin routing. The HTTPS URL and
certificate hostname remain unchanged: traffic reaches Caddy through the
gateway with normal TLS verification.

The helper validates its inputs and ownership markers, replaces an old managed
block when the hostname or gateway changes, and skips configuration writes
when the desired block is already present. It queries the bridge resolver for
both A and AAAA records, requiring only the gateway IPv4 and no IPv6 answer.
Verification has up to five attempts. If it fails after a configuration change,
the helper attempts to restore the previous configuration and reports failure;
the installer stops host convergence. A failed rollback is also reported.

Fresh installs and full infrastructure updates apply this configuration.
A full update applies the host configuration even with `--skip-workspaces`.
`--skip-dns-check` skips public DNS validation, not this bridge DNS check.
Application-only deployments do not apply it. The managed configuration is
stored in LXD; no per-container hosts entry is needed. Containers configured
to bypass the bridge resolver are outside this mechanism.

### Verify resolution and HTTPS

On the host, set the actual installation hostname and an existing disposable
project container name:

```bash
API_HOST=remote.example.com
TEST_CONTAINER=your-test-project-container
BRIDGE=lxdbr0
GATEWAY=$(sudo lxc network get "$BRIDGE" ipv4.address)
GATEWAY=${GATEWAY%/*}

dig @"$GATEWAY" "$API_HOST" A +short
dig @"$GATEWAY" "$API_HOST" AAAA +short
sudo lxc exec "$TEST_CONTAINER" -- getent ahostsv4 "$API_HOST"
sudo lxc exec "$TEST_CONTAINER" -- \
  curl --noproxy '*' --connect-timeout 5 --max-time 15 \
  -sS -o /dev/null -w 'peer=%{remote_ip} status=%{http_code}\n' \
  "https://$API_HOST/"
```

Expect the gateway IPv4 from the A lookup and container resolution, no AAAA
answer, and a successful HTTPS connection without disabling certificate
verification. Retry an application tool from a new agent turn to verify its
authenticated API call; do not print or share `REMOTE_APPLICATION_GRANT`.

For regression testing on a disposable QA host, back up `/etc/hosts` and the
bridge's `raw.dnsmasq` before injecting a loopback mapping for the actual API
hostname. Before applying the pin, reload bridge DNS and confirm loopback
resolution and a refused container HTTPS connection. Apply the helper while
leaving the bad hosts entry present, then repeat the checks above. Restore the
host's original hosts file after testing. Test both fresh installation and
full update paths separately; copying and invoking the helper alone does not
verify installer integration.

The hermetic regression suite is `go test ./cmd/infra/internal/network` in
`backend/`. It covers configuration preservation, repeat runs, replacing an old
pin, invalid input, configuration errors, wrong DNS answers, and rollback. Its
LXD and DNS commands are simulated; a real host test is still required to
verify network reloads and container HTTPS.

## Base-image build

```mermaid
sequenceDiagram
    participant Builder as build-base-image
    participant LXD
    participant Ubuntu as Ubuntu 24.04 builder
    participant Alias as futrx-remote-dev-base

    Builder->>LXD: Delete leftover builder if present
    Builder->>Ubuntu: Launch temporary container
    Builder->>Ubuntu: Install system tools, Node, GitHub CLI, catalog-declared project CLIs
    Builder->>Ubuntu: Stop container
    Builder->>Alias: Publish reusable image
    Builder->>LXD: Remove temporary builder
```

The recipe is generated from the project-scoped module profiles used by
runtime CLI repair. Host convergence uses the host-scoped subset of the same
catalog, keeping provider packages and pins consistent across execution
environments.

## Update flow

Sign in as an administrator. A **Remote release** updates the server itself. An **application update** changes an installed app such as Browser and can restart that app.

- **0.48.0** combines the notices. Choose **Review updates** to open **Settings → Updates** for both Remote and apps. Review the versions before applying changes. A running app can restart immediately. A stopped app picks up the change when started.
- **0.47.1** shows **Update now** for a Remote release. Open **Settings → Updates** for Remote. **Review updates** for apps opens **Applications**.

Before a server update, back up Remote and the project files. Confirm that important runs have finished. Schedule time for the backend to restart and, for infrastructure updates, for project containers to be replaced. The maintenance screen can show progress during replacement while Remote rejects new prompts. Some data migrations need separate downtime.

### How the updater selects a release

```mermaid
flowchart TD
    Check["In-app updater finds newest release tag"] --> Line{"Installed and target major/minor match?"}
    Line -->|"Yes: patch release"| App["Run backend/remote-infra update --kind=application"]
    App --> AppBuild["Build frontend/backend into a staged binary"]
    AppBuild --> AppRestart["Replace binary, restart, and health-check"]
    AppRestart --> AppDone["Keep host, base image, and containers unchanged"]
    Line -->|"No: major/minor release"| Reset["Fetch and reset installed checkout to release tag"]
    Reset --> Script["Run the release's infra/update.sh"]
    Script --> Go["Install its Go pin, build its remote-infra"]
    Go --> Update["remote-infra update --kind=infrastructure"]
    Update --> Select["Select the release; hand over if the checkout moved"]
    Select --> Install["Converge dependencies, rebuild, restart, and health-check"]
    Install --> Rebuild["Rebuild base image"]
    Rebuild --> Scan["Read project container names from metadata"]
    Scan --> Busy{"Active lxc exec agent process?"}
    Busy -->|"Yes, default"| Skip["Skip busy container"]
    Busy -->|"No"| Delete["Delete replaceable container"]
    Delete --> Relaunch["Launch replacement from the new image"]
    Relaunch --> Mount["Reattach persistent workspace and provider homes"]
    Mount --> Provision["Replay setup, restore tools and validate"]
```

`infra/update.sh` is a thin forwarder: it installs the Go release its own
checkout pins, builds that checkout's `backend/remote-infra`, and execs
`remote-infra update --kind=infrastructure` with its arguments. The Go updater
selects the release exactly as `remote-infra install` does and hands over the
same way when a manual run moves the checkout, then converges the host in the
same process as an install would, rebuilds the base image, and recycles
workspaces. Run without `--kind`, `remote-infra update` classifies the update
from the installed and target versions.

Release tags use `MAJOR.MINOR.PATCH`. Crossing a major or minor boundary runs
the full infrastructure updater; movement within one major/minor line runs the
application-only deployer. The decision is relative to the installed version:

| Upgrade | Deployment path |
| --- | --- |
| `0.47.1` → `0.48.0` | Infrastructure |
| `0.3.1` → `0.4.0` | Infrastructure |
| `0.3.1` → `0.4.2` | Infrastructure, because the host missed the `0.4` baseline |
| `0.4.0` → `0.4.2` | Application only |

The application deployer stages the new binary, restores the previous checkout
and binary when restart or health verification fails, and refuses to cross a
major/minor boundary. Unknown and legacy two-component installed versions take
the conservative infrastructure path.

`--include-busy` forces busy workspace recycling. `--skip-workspaces` updates only the host and application. `remote-infra upgrade-workspaces --dry-run` shows the workspace plan without changing it.

Busy detection is best effort. A command the detector does not recognize can still be interrupted. To defer the workspace phase of a full update, use `--skip-workspaces` and schedule a full update later. This does not prevent the backend restart.

The updater intentionally resets the installed application checkout to the
requested tag/ref, defaulting to the highest complete numeric release tag when
none is supplied. The in-app updater supplies its selected release tag. Persistent application data
and project workspaces live outside the tracked source tree.

### Versioned workspace migrations

The full infrastructure updater builds `backend/cmd/migrate` and supplies it
to `upgrade-workspaces` as a per-project command with the selected release tag. After a project container is replaced and running,
the command applies outstanding workspace scripts in numeric release order
before restoring its applications. Busy projects and `--skip-workspaces`
remain eligible on a later workspace upgrade. Dry runs execute no scripts.
Patch-only deployments do not run the workspace phase.

Add a release folder to
[`backend/cmd/migrate/releases`](../../backend/cmd/migrate/releases).
Use the numeric release as the directory name, a `meta.json` with a stable,
unique `id`, and a `migrate.sh` that runs under `sh -eu` inside the project
container. A folder may carry a [host script](#host-migrations) instead of, or
as well as, `migrate.sh`. Keep released scripts and IDs immutable. Scripts must tolerate a
retry after interruption. Successful executions have a host-owned receipt in
`DATA_DIR/workspace-migrations/<project-id>/<id>.done`. A failed script stops
that project's migration sequence and makes the upgrade command report failure.

Projects created by a release build skip scripts at or before their creation
release. Older projects have no recorded baseline and apply outstanding scripts
through the target release. Untagged development checkouts skip versioned
scripts by default. To exercise one on a QA checkout, pass
`--target-version=X.Y.Z` to `backend/remote-infra upgrade-workspaces`.

### Host migrations

A release folder may also carry `host.sh`: a one-time script for the server
itself rather than for each project. `remote-infra install` builds
`backend/cmd/migrate` and runs `migrate --host` after the new binary is built
and before `remote.futrx.service` restarts onto it, so the new release finds the
state it expects on its first start, and so does the workspace phase that
follows. The QA `deploy-app.sh` and `deploy-local.sh` wrappers run the same step
before swapping the binary.

Each script runs as root under `sh -eu` with `DATA_DIR` set, once per server:
receipts live in `DATA_DIR/host-migrations/<id>.done`. Scripts apply in release
order through the selected release tag. A build that is not a numeric release,
such as a QA candidate or an untagged checkout, applies every host script it
contains, because its binary already has every change they prepare for. A failed script stops the update before the restart and leaves the
previous service running; rerunning the update resumes at that script, so
scripts must be retry-safe and must do nothing on a fresh installation.

`host.sh` may ship only in a `MAJOR.MINOR.0` release folder. Every minor
release reaches a server through the infrastructure updater. Set `"offline": true`
in the release's `meta.json` when the script needs exclusive access to conversations.
The updater runs these scripts after the chat import while the “Updating conversations”
page is serving. A failure keeps that page up for a retry. The application startup
health check begins after all offline scripts succeed.

**0.44.0** uses the offline phase to move legacy MiniMax data and project homes
to MiniMax (Codex). Installations with the original startup migration receipt skip the move.

**0.42.0** uses it to move installed applications out of the binary. Remote
no longer builds in Browser, Code Server, File Manager, Hello Remote, Scheduled
Tasks, or Terminal. For each of them that is installed anywhere on the server
and is not already in the package store, the script verifies the signed
marketplace index, downloads the release of the version the server last
shipped, checks its digest, and stores it as a package. Installed copies keep
their records, settings, and data, and see the same version and container build,
so none is reinstalled. Administrators then update them from **Marketplace
releases** like any other package. The update needs to reach
`github.com/futrx-com/remote-applications` release downloads; without it the
update stops before the restart and can be retried.

**0.43.0** removes application installation records left behind by deleted
projects. The host migration checks each project's installation file against
`DATA_DIR/projects/<id>/meta.json`. It removes the file only when the project
is missing and every entry belongs to that project. Global installations,
application packages and application-owned data stay in place.

### Frontend build after a deploy

An open tab checks `/build.json` when it starts, comes back into view, or
regains its connection. It also checks once a minute while visible. The
Updates screen checks while it polls a running update. A backend-only change
leaves the web build stamp the same.

When a tab sees a new stamp, it reloads right away. You'll get your draft and
queued prompts back from `sessionStorage`, but you'll need to reattach any
files you hadn't sent. The tab remembers which build prompted the reload.
If the browser still gets an old `index.html`, the tab won't keep trying
for the same build.

## Startup reconciliation

At startup Remote loads its stores, builds the agent and container services, compares project records with LXD, and reconciles status and resource limits. The backend serves the interface, API and live connections. Installed applications manage their own background work. If a scheduled job is missing, check that the project and Scheduled Tasks are running and that the owner still has access to the project and chat.

## Pseudonymous version telemetry

From `0.21.0`, production builds send `{installationId, version}` to
`https://remote.futrx.com/api/telemetry/version`:

- once when telemetry first runs;
- once immediately after the version changes; and
- at most once every seven days otherwise.

The random installation ID, last attempted version, and attempt time are kept
under `DATA_DIR/telemetry` with owner-only permissions. Recording the attempt
before the request prevents restarts or failures from causing extra retries.
Telemetry never blocks startup or updates. `dev` and `qa-*` builds do not send.

The collector stores the ID, version, and receipt time for three months. It
does not receive hostnames, users, projects, providers, chats, prompts, source
code, or resource data. Counts represent active reporting installations, not
all installs: old, offline, cloned, and spoofed instances can make them
incomplete or approximate.

## Restoring project tools

An executable `/workspace/setup.sh` runs as root inside its own project
container, from `/workspace`, after the platform prepares the container. The
project's stored environment values are passed to the script, including
multiline secrets. Missing or non-executable scripts are skipped.

Keep setup idempotent; `bash -e` propagates unhandled command failures. Each run
has a 15-minute limit. Successful setup records the script checksum at
`/var/lib/remote/user-setup.sha256` inside the replaceable container filesystem.
The same script is skipped on later starts; a changed script or replacement
container runs it again. Concurrent attempts serialize inside the container.

A setup failure leaves the container available to agents and marks the
project as errored with a bounded error message. Agent preparation bypasses
only confirmed project-script failures in a running container; infrastructure
errors still prevent agent startup. Failed attempts never record success.
Setup output capture retains at most 64 KiB; displayed failures retain at most
4 KiB of output and redact supplied secret values.

Full infrastructure updates replace project containers. APT packages and other
tools installed outside the durable mounts must therefore be reinstalled by
`setup.sh`, even after a successful update. Application-only updates do not
replace containers. Setup instructions must include the project's own required
packages and referenced installer files.

After maintenance and active project chats finish, Remote automatically creates
an **Automatic setup repair** chat using the most recently used eligible project
chat's provider, account, model, and permission settings. The originating user
must still be registered and have project access. The recovery prompt asks the
agent to back up and repair the actual script and required dependencies. It does
not hardcode project-specific packages or authorize placeholder installers,
disabled signature verification, credential changes, or publishing changes.

One automatic repair is allowed per failed container setup, with a 30-minute
deadline including verification. The durable attempt survives backend restarts;
interrupted or unsuccessful attempts do not retry indefinitely. Projects without
an eligible chat wait for one. The repair chat remains available for follow-up,
and project settings show its status and link. Repairs run one project at a time
and hold exclusive prompt admission for that project while running and verifying.

Remote independently reruns the executable setup script, bypassing the success
cache, before reporting recovery. Removing or disabling the script fails this
check. Successful verification restores installed applications and clears the
project error without replacing its container. Explicit Start or Restart remains
available to retry a script repaired outside the automatic workflow.

During a workspace upgrade, a failed project setup script is reported separately
from infrastructure failures. If the replacement container is still running,
the update completes with a list of projects that reported setup failures.
Their application restoration waits until setup is repaired, preserving which
applications should run. This historical update summary stays unchanged;
current recovery status appears in each project's settings and repair chat.
Automatic recovery starts after workspace maintenance releases its lock. Other
projects are not recycled by a repair. Container, transport,
state-storage, and application-restoration failures still fail the update.

## Container creation reliability

Fresh installs and full infrastructure updates enable lingering for root's
systemd user manager. This keeps snap-packaged LXD client commands alive when
an SSH session logs out while a container is being created. If `loginctl` is
unavailable or enabling linger fails, installation continues with a warning.
Application-only deployments do not apply this host setting.

`FUTRX_LAUNCH_TIMEOUT` bounds each `lxc init` and `lxc start` command. The default is
10 minutes per command. If the start command times out, Remote checks for up to
30 more seconds whether LXD finished starting the instance. On slow
storage, set a positive Go duration through `systemctl edit remote.futrx.service`:

```ini
[Service]
Environment=FUTRX_LAUNCH_TIMEOUT=20m
```

Run `systemctl daemon-reload` and `systemctl restart remote.futrx.service` to
apply it. Unset, invalid, zero, or negative values use the 10-minute default.
An earlier deadline or cancellation from the caller still takes precedence.

## Agent capability discovery timeout

Capability discovery probes all registered agents compatible with the selected
host/project execution scope concurrently. One global
deadline applies to each provider's complete probe, including any primary and
fallback commands it runs:

| Environment variable | Default | Meaning |
| --- | ---: | --- |
| `AGENT_CAPABILITY_TIMEOUT` | `30s` | Maximum duration of one provider capability probe; Go duration syntax; `0` disables the deadline |

Set it with a systemd override when slower provider CLIs need more time:

```ini
[Service]
Environment=AGENT_CAPABILITY_TIMEOUT=45s
```

Restarting the service applies the value and also clears the process-local
capability cache. Invalid or negative values fall back to 30 seconds.

## Application agent workflows

Applications independently opt into `backend.agentTurns` (start/read/forget),
`backend.agentTools` (agent access to their backend commands), and
`backend.background` (process recovery). Running background backends are
restored at startup and checked every 15 seconds after child crashes; stopped
installations stay stopped. Default backends recover on a later call or event.

The shared application runtime admits two active agent turns server-wide,
across all applications, and preserves the normal single-turn-per-chat and
maintenance boundaries. Turns use the existing chat settings and the captured
owner's current registration/project authority.

Workflow state belongs in the application's `DataDir`; core stores execution
receipts under `DATA_DIR/application-turns/`. Completed receipts survive server
restarts; unfinished ones become interrupted and may be retried with the same
request ID. Host-crash delivery is at least once, so application side effects
must tolerate retries. Tool grants are issued per run, revoked when it ends,
and expire after four hours. See the
[agent runtime guide](../dev/installable-applications/25-application-agent-runtime.md).

## Scheduled-task guardrails

Scheduled Tasks is installed and controlled through a project’s Applications
page. Its instance data is retained by stop/start and upgrades and removed by
uninstall. Scheduled work uses the shared application agent runtime and its
admission limits. Each Scheduled Tasks installation keeps at most 100
definitions. Use `maxRuns` for bounded monitoring. The retired core scheduler’s
deployment environment settings are no longer used. See the
[application README](https://github.com/futrx-com/remote-applications/blob/main/applications/s/scheduled-tasks/README.md).

## Health and recovery

```mermaid
flowchart LR
    Backend["Backend restart"] --> Reconcile["Container status and limits reconcile"]
    Timer["Every minute"] --> MissingIP{"Running container has no IPv4 after boot grace?"}
    MissingIP -->|"Yes"| Reconfigure["networkctl reconfigure eth0"]
    UI["Manual Repair network"] --> Reconfigure
    Reconfigure --> Inspect["Reinspect for IPv4 up to five times"]
```

The server-info settings page reports host, CPU, memory, storage, network, and Go-process metrics. The project page reports the corresponding per-container diagnostics.

## Security controls

- The backend listens on loopback by default; Caddy is the public entry point.
- Platform sessions use secure, HTTP-only cookies.
- Preview requests use forward authentication; application web routes check project membership and a running installation.
- Platform cookies are removed before container proxying.
- Internal Caddy helper routes are denied externally.
- Secret, auth, access, and user files use restrictive permissions.
- SSH password and keyboard-interactive authentication are disabled after install.
- On-demand TLS issuance is restricted to valid, existing project hosts.
- Project containers are unprivileged and receive host workspaces through mapped ownership.
- Project containers share the LXD bridge with port isolation from the managed `futrx-workspace` profile: they reach the host (Remote's proxy, DNS, the internet) but not one another. Application web services rely on Remote for public authentication.

## Operational commands

Check status and follow the backend log. Keep logs private, especially during first-time setup.

```bash
sudo systemctl status remote.futrx caddy
sudo journalctl -u remote.futrx -f
```

Preview workspace replacements using the command for your checkout.

**0.48.0**

```bash
sudo /opt/remote.futrx/backend/remote-infra upgrade-workspaces --dry-run
```

**0.47.1**

```bash
sudo bash /opt/remote.futrx/infra/upgrade-workspaces.sh --dry-run
```

When you are ready for a **full infrastructure update**, both versions support the following command. It resets the installed checkout and can replace project containers.

```bash
sudo bash /opt/remote.futrx/infra/update.sh
```

## Code map

- Installer: [`infra/install.sh`](../../infra/install.sh)
- Host convergence command: [`backend/cmd/infra`](../../backend/cmd/infra)
- Container API DNS: [`backend/cmd/infra/internal/network/bridge_dns.go`](../../backend/cmd/infra/internal/network/bridge_dns.go)
- Release selection and hand-off: [`backend/cmd/infra/handoff.go`](../../backend/cmd/infra/handoff.go)
- Updater: [`infra/update.sh`](../../infra/update.sh), [`backend/cmd/infra/update.go`](../../backend/cmd/infra/update.go)
- Application deployer: [`backend/cmd/infra/deploy.go`](../../backend/cmd/infra/deploy.go)
- Workspace upgrade: [`backend/cmd/infra/workspaces.go`](../../backend/cmd/infra/workspaces.go)
- Systemd template: [`backend/cmd/infra/templates/remote.futrx.service.tmpl`](../../backend/cmd/infra/templates/remote.futrx.service.tmpl)
- Base-image builder: [`backend/internal/modules/container/service/image/builder.go`](../../backend/internal/modules/container/service/image/builder.go)
