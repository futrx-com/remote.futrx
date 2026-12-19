# Provisioning and updates

Provider packages own provisioning **policy** through a declarative
`Profile()`. Generic host, image, LXD, filesystem, credential, workspace, and
browser services own the **mechanism** that applies it. The shared agent
execution service coordinates per-run project preparation; provider packages
declare their small policy differences and still construct native host/project
CLI arguments, prompt transport, and run/probe protocols.

The contract is defined in
[`provisioning/profile.go`](../../../backend/internal/modules/harness/service/provisioning/profile.go).
Each provider passes its profile separately from its public descriptor to
`module.NewFactory` in `factory.go`. The factory validates and retains a
defensive snapshot; consumers that only need metadata never receive
installation or filesystem policy.

## Profile contract

```go
type Profile struct {
    ID                  string
    CLI                 CLISpec
    Credentials         CredentialSpec
    PersistentState     []PersistentDirectory
    WorkspaceSkills     *WorkspaceSkills
    RuntimeAssets       []RuntimeAsset
}
```

| Section | Policy owned by the provider |
| --- | --- |
| `CLI` | Human name/image label, binary, version arguments, strict semver pin, npm package or pinned script, install mode, verification flags, install timeout, and concurrent-install wait timeout |
| `Credentials` | Fixed files or a dynamic directory, host/container locations, required push/pull behavior, launch seeding, modes, and legacy LXD devices to remove |
| `PersistentState` | Stable LXD device name, private host directory name, and absolute container path below `/root` |
| `WorkspaceSkills` | Provider compatibility home under `/workspace` and optional provider-home mirror directory |
| `RuntimeAssets` | Non-secret provider configuration published before every selected-provider run |

Profiles are cloned when entering or leaving the module catalog. During
`Catalog.Build`, the module factory gives its shared project preparer and the
provider callback independent deep clones of the same validated profile. A
consumer cannot mutate catalog policy, another consumer's snapshot, or embedded
template bytes.

Factory and catalog validation fail before serving traffic when a project
module has no profile, profile/provider IDs differ, CLI policy is incomplete,
the version is not strict semver, required version arguments are absent,
install/wait timeouts are not positive, install mode data is missing, a project
image label is empty, persistent paths are unsafe, or persistent mounts collide
within/across providers. A host-only remote API integration may omit a profile;
a project-capable module may not.

## One profile, several consumers

```mermaid
flowchart TD
    Factory["Provider NewFactory + Profile"] --> Modules["Validated module catalog"]
    Modules -->|HostProfiles: host scope + profile| Host["install-host-agents"]
    Modules -->|Profiles: project scope + profile| Stack["Container stack"]
    Modules --> Build["Catalog.Build application dependencies"]
    Build --> ModuleFactory["module.Factory projects provider dependencies"]
    ModuleFactory --> Prepare["Factory-owned per-run project preparation"]
    ModuleFactory --> Callback["Provider/auth build callback"]
    Stack --> Image["Base-image recipe"]
    Stack --> Prepare
    Stack --> Credentials["Credential sync"]
    Stack --> Lifecycle["Persistent LXD mounts"]
    Stack --> Workspace["Workspace skills and links"]
    Stack --> RuntimeAssets["Selected-provider runtime assets"]
    Stack --> Browser["Browser MCP templates"]
    Stack --> Inspection["Workspace diagnostics"]
```

`Catalog.HostProfiles()` selects only modules with `host` scope and a profile.
`Catalog.Profiles()` selects only modules with `project` scope and a profile.
Both preserve registration order and return defensive copies.

The application, `cmd/build-base-image`, `cmd/upgrade-workspaces`, and
`cmd/install-host-agents` each build the same explicit catalog. There is no
parallel provider list in infrastructure shell.

## Version pins and host convergence

All external pins live in
[`backend/internal/modules/harness/service/provisioning/versions.env`](../../../backend/internal/modules/harness/service/provisioning/versions.env).
`infra/versions.env` is a symlink to it, while the backend embeds the same file
through `versions.go`. `MustCLIVersion` fails fast on a missing or malformed
strict semver pin.

After selecting the target checkout and installing Node/Go, the infrastructure
application step runs:

```text
cd backend && go run ./cmd/install-host-agents --prefix "$INSTALL_DIR/data/host-clis"
```

The command reads `HostProfiles()` and converges providers sequentially into
one application-owned prefix. npm profiles receive that explicit prefix and
script profiles receive the exact managed executable path. The installer,
systemd unit, and login-shell profile put the prefix's `bin` directory first
on `PATH`. Before accepting a provider, convergence verifies both the managed
executable's exact pin and that a normal command lookup resolves to that same
path. For a checked CLI it runs the profile's version arguments with the application-wide
`config.HarnessOptions.HostCLIVersionTimeout`, currently 15 seconds, and requires
the **exact host pin**. Missing/stale npm and image-repair profiles install their exact npm
package pin; script profiles run their pinned install program. The profile's
`InstallTimeout` bounds the mutation. Post-install verification receives a
fresh version-probe budget. Canceled commands run in their own process group,
receive TERM, then KILL after a short grace period so descendants do not strand
the updater.

Preview this catalog-derived plan without changing the host:

```bash
cd backend
go run ./cmd/install-host-agents -plan
```

### CLI self-updates

Remote sets the following controls for commands it launches on the host and in projects.
They leave explicit upgrades through the installer available. They do not change
the environment of a separate terminal session.

| CLI | Update policy |
| --- | --- |
| Antigravity | `AGY_CLI_DISABLE_AUTO_UPDATE=true`. The pinned CLI ignores `1` for this setting. |
| Claude Code, including vendor pairings | `DISABLE_AUTOUPDATER=1` |
| Kimi | `KIMI_CODE_NO_AUTO_UPDATE=1` |
| OpenCode | `OPENCODE_DISABLE_AUTOUPDATE=1` for model discovery and ACP sessions |
| Codex, including vendor pairings | `-c check_for_update_on_startup=false` on app-server commands |
| Pi | `--offline` on RPC runs and discovery skips startup checks |
| DeepSeek Harness | The pinned headless command has no automatic installer. |

When changing a pin, verify that login, discovery and a turn leave the executable
at the installed version. Check for detached update processes as well.

## Project base image

`cmd/build-base-image` passes `Catalog.Profiles()` into the container stack. The
image builder:

1. launches a disposable Ubuntu 24.04 container;
2. verifies IPv4 egress;
3. generates the shared system/Node/tool recipe plus every project profile's
   CLI install;
4. stops the builder and publishes `futrx-remote-dev-base`;
5. removes the disposable builder.

Project applications, including Browser and its Chromium, are installed separately.

Npm-backed CLIs are installed together at their exact package pins.
`InstallWithScript` contributes a provider-owned, self-contained, idempotent,
pinned shell program. The generated recipe shell-quotes packages, binaries,
and version arguments, checks every binary, and reports configured versions.

The base image contains tools, not project identity. Credentials and durable
provider state are added through project-specific mounts and provisioning.

## Per-run container preparation

The base image is an optimization, not the only readiness check. Before a
project run, each provider delegates to
[`harness/service/execution.Preparer`](../../../backend/internal/modules/harness/service/execution/preparer.go),
constructed by the generic module factory with the validated profile and its
declared `ProjectPreparationPolicy`. Provider callbacks receive the resulting
`ProjectPreparer`; they do not receive `ProjectResolver` or full container
ports. Partial dependency wiring is rejected after the project is
started/reconciled and before any provisioning port is used; the zero port set
is allowed in focused/test composition and skips the container-provisioning
phase.

The current common sequence is:

1. reconcile/start the project container;
2. ensure the provider CLI is ready;
3. seed credentials when that provider has a credential policy;
4. publish the selected provider's runtime assets and native instruction file, if any;
5. converge workspace skill links;
6. ensure `boot.autostart`;
7. load project secrets and return the prepared target;
8. build the shared `lxc exec` envelope and run the provider's native CLI.

The preparer emits `system/container_starting` before reconciliation only when
the stored status is not running; it still calls `Start` every time. It emits
`system/container_preparing` only when nonzero container ports enter the
provisioning phase.

CLI-specific error wording, credential prechecks, strict versus best-effort
skill links, and Browser asset/runtime participation are explicit options in
the provider's `factory.go`. The sequence and error ownership are implemented
once rather than copied into every `command.go`.

On the normal path the CLI provisioner only runs the provider's version command.
Container readiness accepts a detected semver at least as new as the pin. A
missing/stale CLI is repaired as follows:

- `script`: run the provider's install script;
- `image-repair`: run the complete current base-image CLI recipe;
- `npm`: install the exact package when npm exists, otherwise use the complete
  recipe to repair old containers that predate Node/npm.

Concurrent prompts notice a matching npm install and wait up to the profile's
`WaitTimeout`; mutations use `InstallTimeout`. If one installer reports failure
but another concurrent install made the CLI ready, readiness wins. Required
post-install verification fails the run when the binary/version is still
unavailable.

These install/wait limits are provider provisioning policy. They are not the
global capability-discovery timeout described in
[`03-capabilities-cache-and-refresh.md`](03-capabilities-cache-and-refresh.md).

## Persistent provider state

Every project workspace is mounted at `/workspace`. Provider
`PersistentState` adds sibling private directories under:

```text
<project-parent>/agent-home/<profile HostDirectory>
```

Each becomes a writable LXD disk at the provider's declared path below `/root`.
The lifecycle service creates/remaps these host directories and sets mode
`0700`. When adding a durable mount to an existing container, it refuses to
modify a busy container, pulls existing in-container state into an empty host
directory, changes the LXD device while stopped, restarts as needed, and
verifies the mount is active. This is why provider sessions and project-local
login can survive container replacement and workspace image upgrades.

The module catalog rejects duplicate device names or host directories and
equal/nested container mount paths across providers, except that harnesses
of one CLI family, such as every `withclaude-*` vendor, may share a folder by
declaring it identically; it is mounted once. The lifecycle service
validates the same safety boundary again before touching LXD.

Current durable paths are:

| Provider | LXD device | Private host directory | Container path |
| --- | --- | --- | --- |
| Claude | `claude-home` | `claude` | `/root/.claude` |
| Codex | `codex-home` | `codex` | `/root/.codex` |
| Every `withclaude-*` harness | `withclaude-home` | `withclaude` | `/root/.withclaude` (each vendor's home is `/root/.withclaude/<vendor-id>`) |
| Every `withcodex-*` harness | `withcodex-home` | `withcodex` | `/root/.withcodex` (each vendor's home is `/root/.withcodex/<vendor-id>`) |
| Kimi | `kimi-home` | `kimi` | `/root/.kimi-code` |
| Antigravity | `antigravity-home` | `antigravity` | `/root/.gemini/antigravity-cli` |

## Credential synchronization

The credential service applies either a fixed-file or dynamic-directory shape
without knowing the provider. Its concrete `CredentialSynchronizer` implements
two deliberately segregated ports: `CredentialProvisioner.Ensure` is exposed
only to shared pre-run preparation, while `CredentialCollector.SyncFromContainer`
is the only credential operation projected into provider callbacks for
optional post-success pull-back.

For fixed files it validates all required host files before creating the provider directory or
pushing files. It creates that directory with mode `0700` and pushes a host
file only when it is newer than the container copy, unless the file is
`HostAuthoritative`, in which case the host file is pushed before every run. Optional missing files are
skipped. Pull-required files must exist after a successful run; pulled files
are stored with mode `0600`.

For dynamic directories it discovers regular files, creates declared container
directories, and transfers each file at mode `0600`. Policy can allow an
already-authenticated container when the host has no files, treat unavailable
sync as a no-op, or avoid pulling project-only state until a host identity
already exists.

| Provider | Current credential policy |
| --- | --- |
| Claude | Seeds `/root/.claude/.credentials.json` and `/root/.claude.json` from the resolved host paths (`CLAUDE_CONFIG_DIR/.credentials.json` and `CLAUDE_CONFIG_DIR/.claude.json` when the server sets it, `~/.claude/.credentials.json` and `~/.claude.json` otherwise) when the host's copy is newer, each optional: a project with no Remote login keeps any login made inside it. Both are pulled back when present, and a pulled login reaches the [saved-account vault](04-authentication-and-access.md#saved-accounts) only after validation. Launch seeding is disabled. Remote prepares the login at run time. A run on a saved account seeds and pulls its isolated home instead. The adapter bridge builds this policy from the manifest's `Credentials` (`Files`, `Refreshed`, `SeedOnLaunch`) and `Home.Beside`. |
| Codex | Seeds and pulls `auth.json` from the resolved host Codex home (`CODEX_HOME`, the Snap data directory, or `~/.codex`); explicitly detected API-key mode in the host record is rejected, and subscription auth is the intended flow. The file is host-authoritative, so the selected [saved account](04-authentication-and-access.md#saved-accounts) replaces the project copy before every run. Launch seeding is disabled. |
| Kimi | Synchronizes regular files under `.kimi-code/credentials` (`$KIMI_CODE_HOME/credentials` on a server that sets it), newer copy winning; container-only login is allowed, launch seeding is disabled, and host-empty state remains project-local. The adapter bridge builds this policy from the manifest's `Credentials.Directory` and `Refreshed`. While the host holds the login, its `config.toml`, where `kimi login` records the provider and models, is also published into the container's Kimi home before each run (`Credentials.Settings`) and never copied back; without it Kimi stops with "No model configured". |
| Antigravity | Copies the legacy token, unified token and empty session marker from the selected home into its project counterpart under `.gemini/antigravity-cli/`. The marker selects the unified token. Default host files are optional and host-authoritative. Saved accounts use isolated homes and the account service validates changes before accepting them. |

Claude, Codex and Kimi attempt a bounded pull after project execution.
A rotating saved account also reconciles failed and canceled turns. A legacy
login without a saved default only syncs after success. The shared `config.HarnessOptions.CredentialSyncTimeout` currently defaults
to 30 seconds. `newServices` passes it through application-facing
`module.BuildDependencies`; each module factory then projects the collector and
timeout through provider-facing `module.Dependencies`. Providers that support
pull-back retain those narrow dependencies. The
follow-up uses a background context so completion is not lost when the prompt
context ends; sync failures are logged and do not turn the completed agent run
into an error. Antigravity has no sync step.

## Instructions, runtime assets, skills, Browser, and schedules

Remote renders the platform instructions with the installation hostname and
project slug. Each project owns its editable `/workspace/AGENTS.md`. Creating
or upgrading a workspace creates an empty file if it is missing. Existing
files stay in place. Project conventions take precedence over Remote defaults.

| Harness | Project instruction delivery |
| --- | --- |
| Claude and `withclaude-*` | Appends the platform text followed by the workspace rules on each run, with system prompt snapshots disabled so resumed turns pick up edits. Uses the native prompt-file flag when the text cannot travel in one argument. |
| Codex and `withcodex-*` | Send the same combined text as `developerInstructions` on thread start, resume and fork. |
| Kimi | Selects a Remote agent file when creating a native session. The template retains Kimi's base prompt and expands its native workspace instruction variable after the platform rules. Kimi binds that prompt to the session. When either layer changes, Remote starts a fresh native session in the same chat with its retained history. |
| Antigravity | Publishes the platform text as a global `always_on` rule. The CLI loads the workspace file itself on every turn, subject to its native rule budgets (24,000 bytes per rule file). |

To add a workspace migration, create `backend/cmd/migrate/releases/<version>/`
with a `meta.json` containing a unique `id` and a retry-safe `migrate.sh`.
See [Versioned workspace migrations](../../04-operations/09-deployment-and-operations.md#versioned-workspace-migrations).
A one-time change to server state instead uses `host.sh`; see
[Host migrations](../../04-operations/09-deployment-and-operations.md#host-migrations).

The [`runtimeassets.Adapter`](../../../backend/internal/modules/container/integration/runtimeassets/adapter.go)
publishes the selected profile's `RuntimeAssets` and any provider-native
instruction file for the project run. Keeping that adapter out of the shared workspace
provisioner prevents provider-specific runtime configuration from being
conflated with installation-wide instructions and cross-provider skill links.
It verifies the destination bytes even when the in-container hash marker is
current, because both files live in a root-writable provider home.

The canonical project skill directory is `/workspace/.agents/skills`. Kimi
and Antigravity read it themselves. For a CLI that does not, the profile's
`WorkspaceSkills` creates a compatibility link (`/workspace/.claude/skills`,
`/workspace/.codex/skills`), migrates legacy
children into the canonical directory when safe, and can mirror canonical
skills into a provider-home directory (currently Codex's
`/root/.codex/skills`); project
preparation fails a run of such a CLI when the link cannot be made. An
adapter's link comes from its manifest's `Skills.Folders`. Each harness
invokes a selected skill as its CLI documents.

Application tooling is provider-neutral. A module declares `ApplicationTools`;
the prompt service injects application-owned skills and short-lived runtime
grants for running opted-in installations. Application install scripts publish
their CLI and skills; shared preparation does not provision scheduler assets.

On first launch or after mount changes, the launch provisioner performs
credential seeding, skill links, browser script/skill/nesting in a stable order. Those launch steps are deliberately
best-effort so optional tooling cannot prevent the container from starting.
Shared run preparation repeats the required pieces and surfaces failures that
would make that selected run unusable.

## Current CLI policy

| Provider | Install mode | Binary/version command | Install / concurrent wait |
| --- | --- | --- | ---: |
| Claude | npm `@anthropic-ai/claude-code` | `claude --version` | 5m / 2m |
| Codex | npm `@openai/codex` | `codex --version` | 5m / 2m |
| `withclaude-*` | npm `@anthropic-ai/claude-code` (Claude's CLI) | `claude --version` | 5m / 2m |
| `withcodex-*` | npm `@openai/codex` (Codex's CLI) | `codex --version` | 5m / 2m |
| Kimi | image repair using `@moonshot-ai/kimi-code` | `kimi --version` | 8m / 5m |
| Antigravity | pinned release archive script with per-architecture SHA-512 verification | `agy --version` | 8m / 5m |

Read exact versions and checksums from `versions.env`; do not duplicate them in
documentation or tests.

## Deployment and release implications

An application-only deployment rebuilds the frontend/backend and restarts the
service. It does **not** converge host CLIs, rebuild the base image, or replace
existing workspace containers. Therefore a change to any of the following
requires a minor/major release and the full infrastructure updater:

- an agent CLI pin, package, install script, version command, or install mode;
- host/project execution scope when it changes which environments need a CLI;
- credentials, persistent state, instructions, skill links, or Browser MCP
  profile policy;
- the factory/profile/catalog contracts or host/base-image installers;
- infrastructure needed by a provider CLI.

### Install and update flows

Install and update share one hand-off: select the release, install that
release's Go pin, build that release's `backend/remote-infra`, and exec it. The
shell in `infra/` runs only until Go exists; everything that reads manifests or
the agent catalog runs in the selected release's `remote-infra`
([`backend/cmd/infra`](../../../backend/cmd/infra)), so one convergence never
mixes policy from two commits.

```mermaid
flowchart LR
    Install["infra/install.sh"] --> Clone["Clone main or refresh the checkout"]
    Clone --> Pin["Install the checkout's Go pin, build remote-infra"]
    Pin --> Cmd["remote-infra install"]
    Cmd --> Select["Select latest release or --ref"]
    Select -->|"checkout moved"| Handoff["Release's Go pin + remote-infra, exec with --selected"]
    Handoff --> Converge["Converge host, host CLIs, app, base image"]
    Select -->|"unchanged"| Converge
```

```mermaid
flowchart LR
    Backend["In-app updater resets to the tag"] --> Update["infra/update.sh --ref=tag"]
    Operator["sudo bash infra/update.sh"] --> Update
    Update --> Pin["Install the checkout's Go pin, build remote-infra"]
    Pin --> Cmd["remote-infra update --kind=infrastructure"]
    Cmd --> Select["Select the release"]
    Select -->|"checkout moved"| Handoff["Release's Go pin + remote-infra, exec with --selected"]
    Handoff --> Converge
    Select -->|"unchanged"| Converge["Converge like install, force-rebuild base image"]
    Converge --> Recycle["Recycle eligible workspaces"]
```

Convergence (`installer.Run`, which install and update share) first rewrites
the boot units that run `remote-infra`: `futrx-lxd-forward.service` always
(rendered, reloaded and enabled; it needs no LXD and does nothing where
`FORWARD` is unrestricted), and the `lxc-ipv4-heal` units when present. Hosts
upgraded from the shell installer had units pointing at scripts the new
checkout deleted, so this happens before any step that can fail. It then
refreshes APT unconditionally (with the Caddy 402 recovery) and then installs
the base packages unconditionally, as the shell installer did, so every
convergence also upgrades `ca-certificates`, `openssl` and `curl`. Swap provisioning only warns when it fails. An active
UFW gets 80/443 plus LXD's bridge rules (`ufw allow in on lxdbr0`,
`ufw route allow in|out on lxdbr0`). The minutely `lxc-ipv4-heal` run
re-applies the container forwarding rules (only missing ones) before its
sweep, so Docker installed after Remote cannot strand containers until the
next reboot; a container it cannot reconfigure is logged, not failed. Its
journal stays under `journalctl -t lxc-ipv4-heal`.

The infrastructure update converges host dependencies and catalog-derived host
CLIs, rebuilds/restarts the application, force-rebuilds the project base image,
and recycles eligible workspaces onto that image. Busy workspace detection is
best-effort; use a maintenance window. The `--skip-workspaces` option
intentionally omits the image rebuild/recycle and is not sufficient for a
profile/toolchain change. Application updates run
`backend/remote-infra update --kind=application` from the installed checkout.

Cross-release contracts (keep them backward compatible; the tests named guard
them):

- `bash "$install_dir/infra/update.sh" "--ref=$target"`, run by older backends
  after resetting to the tag, with `FUTRX_INSTALL_DIR`,
  `FUTRX_LEGACY_INSTALL_DIR`, `FUTRX_UPDATE_REEXECED=1`, and
  `FUTRX_UPDATE_PROGRESS_PATH`; the manual form
  `update.sh [hostname] [--ref=X] [--include-busy] [--skip-workspaces] [-h]`;
  and `FUTRX_UPDATE_SELECTED_REF` from older updaters' re-exec
  (`infra/tests/release-entrypoints-test.sh`, `update_test.go`).
- `remote-infra install|update --selected` accepts every flag an earlier
  release passes when it hands over (`handoff_test.go`).
- Older installers re-execute `infra/install.sh` with the GitHub token and
  Google client secret NUL-separated on `FUTRX_INSTALL_REEXEC_SECRETS_FD`, and
  with `FUTRX_INSTALL_CHECKOUT_SELECTED=1`, `FUTRX_CHECKOUT_REF`, and
  `FORCE_REBUILD_BASE_IMAGE`, which become `--selected`, `--checkout-ref`, and
  `--rebuild-base-image` (`release-entrypoints-test.sh`).
- Selecting a release that predates `remote-infra` (no
  `backend/cmd/infra/main.go` in its commit, such as a rollback to 0.47.0) is
  detected before the checkout moves. `update` resets to it and execs its own
  `infra/update.sh` with the hostname and flags, `FUTRX_UPDATE_REEXECED=1` and
  `FUTRX_UPDATE_SELECTED_REF=<ref>`, the re-exec those updaters expect;
  `install` refuses and prints that release's own installer command
  (`handoff_test.go`, `internal/release/select_test.go`).
- `infra/lib/container-forwarding.sh` is a legacy copy of the 0.47.0 script:
  `futrx-lxd-forward.service` units rendered by releases <= 0.47.0 run it
  until `remote-infra install` rewrites them. Between the backend's reset to
  the new tag and that rewrite a failed Go build plus a Docker host reboot
  would otherwise leave containers without IPv4, so it must not be removed
  while such hosts can exist (`release-entrypoints-test.sh`).

Release classification rejects an application-only patch when changes touch
protected infrastructure paths, including:

- `backend/internal/modules/harness/service/provisioning`;
- provider `assets/`, `factory*.go`, `profile*.go`, `install*.go`, and
  `provisioning*.go` under `backend/internal/modules/harness/integration`;
- `backend/internal/modules/harness/integration/builtin` and
  `backend/internal/modules/harness/service/module`;
- host-agent installer/runtime and container-image services;
- everything under `infra/` except `infra/qa` and `infra/tests`, and the host
  tool in `backend/cmd/infra`.

For QA, use a pushed immutable ref and run the full updater rather than
`qa:deploy-app`:

```bash
npm run qa:update -- <ref>
```

After it completes, verify the deployed SHA, host CLI versions, published base
image, recycled workspace versions, persistent provider state, and public
health. Use an install test on a rebuilt VM as well when fresh-install behavior
changed.

## Tests to extend

Provisioning changes should normally cover:

- provider `profile_test.go` and factory/catalog declarations;
- module validation and cross-provider mount collision tests;
- host plan/install/version/process-group behavior;
- base-image recipe quoting and provider inclusion;
- runtime container CLI readiness/repair;
- credential shape and transfer behavior;
- persistent mount migration and lifecycle behavior;
- instructions, runtime assets, skill links, Browser templates, and launch order;
- infrastructure host-install, updater, and release-classification tests
  (`backend/cmd/infra` and the shell tests in `infra/tests/`).

Run backend build/tests/vet, focused race tests, frontend tests/build when the
public descriptor shape changes, `go test ./cmd/infra/...`, every
`infra/tests/*-test.sh`, and
`.github/scripts/classify-release-test.sh` before release.

## Restoring installed project applications

A project container can be recreated while the host's installed-application
records survive. After the missing-container start path recreates it and syncs
secrets, `internal/modules/project/service.Service` invokes the application restorer wired in
`cmd/remote/composition.go`. `cmd/upgrade-workspaces` also invokes it after a
successful workspace upgrade, using both embedded catalog entries and stored packages.

The restorer reinstalls only running applications with container capabilities.
Stopped installations remain stopped; busy instance locks are skipped. Project
start logs restoration failures and can still finish, while the upgrade command
reports the workspace as failed if restoration fails. This restores software
from the catalog, not arbitrary application data. A later app Start can detect
a missing declared service unit and reinstall it.

See [Project application runtime](../installable-applications/24-application-container-recovery.md#recovering-after-container-replacement)
for state handling, lock behavior, persistence requirements, and the exact
source files. The built-in editor is still provisioned separately on the core
capabilities branch; replacing it with an application is a separate change.
