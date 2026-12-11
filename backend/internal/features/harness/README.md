# Harness

## Owns

The agent CLIs Remote runs prompts through (Claude Code, Codex, MiniMax, Kimi,
and Antigravity) behind one provider-neutral contract: what a run request
and its events look like, which providers are configured and in what order,
what each provider can do (models, efforts, features), how a project is
prepared for a run, how provider accounts and API keys sign in and who may use
them, the last subscription-quota reading per account, and how each CLI takes part
in handing a conversation's history to another harness (the run feature runs
the handoff itself).

Each CLI has its own package in `integration/`. The CLIs compiled into Remote,
and their order, are listed in `integration/builtin`, which the commands that
start Remote call. How a CLI
integration works, and how to add one, is in
[`integration/README.md`](integration/README.md).

## Packages

`service/` is split into subpackages, one level deep, so each part keeps its
own entry point. A package with a `service.go` declares `Service` and `New`
there.

| Package | Entry point | Holds |
| --- | --- | --- |
| `service/` | `Registry`, `Provider` (`provider.go`) | The shared vocabulary: `ProviderID`, `RunRequest`, `Event`, capabilities, history, usage, and the interfaces providers implement |
| `service/module/` | `Catalog`, `Factory` | The contract every provider implements, and the catalog that builds the configured providers into one `Runtime` |
| `service/auth/` | `Registry`, `AccountVault`, `CodeService`, `DeviceService`, `APIKeyService` | Provider sign-in (authorization code, device code, API key), saved accounts, and their permissions. Login commands run through a `Launcher` |
| `service/accountaccess/` | `Service` | Applies the permission policy to provider accounts |
| `service/capability/` | `Service` | Aggregates and caches each provider's capability catalog |
| `service/compaction/` | `Integration`, `Config` | The contract a CLI implements to take part in native handoffs: recognizing a full context window (`NativeLimit`), reading or compacting a source session (`NativeSession`), and counting tokens. The run feature runs the handoffs |
| `service/execution/` | `Preparer` | Prepares a project's container for a run |
| `service/provisioning/` | `Profile` | What each CLI needs installed and mounted: specs, credentials, runtime assets, and the default skills |
| `service/quota/` | `Service` | Remembers the last subscription-quota reading per provider account |
| `service/hostcli/` | `Installer` | Converges the CLIs installed on the host |
| `integration/process/` | `Launcher` | Starts the CLIs' login commands on this host, on a pseudo-terminal when needed |
| `integration/claude/`, `codex/`, `minimax/`, `kimi/`, `antigravity/` | `NewFactory`, `Provider` | One CLI each: its module definition, runs, event parsing, capabilities, sign-in, saved accounts, and plan usage |
| `integration/builtin/` | `NewCatalog`, `CLIs` | The CLIs compiled into Remote, in registration order, and the catalog built from them. Only the commands under `cmd/` and tests import it |
| `integration/codexharness/` | `Run`, `AppServerArgs`, `NewCLISpec` | The Codex app-server protocol, shared by `codex/` and `minimax/` |
| `integration/runtime/` | `RunTurn`, `TurnSpec`, `Target` | The shared turn runner every CLI's `Run` goes through, its three access strategies and credential copy-back, and the process and container command mechanics |
| `tests/` | | The conformance suite every CLI passes (`conformance_test.go`, with the checks a CLI does not meet yet in `knownDivergences`), and other cross-CLI tests, such as every receiver keeping native context in a handoff |

Each package keeps its own constants in `constants.go` and its sentinel
errors in `errors.go`. Integration packages may import each other. Outside
the feature, only the commands under `cmd/` import `integration/builtin`, and
nothing else imports an integration package except tests.

## Storage

The harness stores are still legacy stores, wired by `internal/stores`:

- `DATA_DIR/agent-api-keys.json` and `DATA_DIR/agent-accounts.json`
  (`stores/fileauth`): saved API keys and provider accounts (mode 0600).
- `DATA_DIR/agent-quota.json` (`stores/fileagentquota`): the last quota
  reading per account (mode 0600).

## Routes

Still served by legacy handlers:

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/agent-auth` | Every provider's sign-in state |
| `GET`, `POST` | `/api/<provider>/auth-status`, `/login/*`, `/accounts/*` | One provider's sign-in, logins, and saved accounts |
| `GET` | `/api/agent-capabilities` | The capability catalogs |
| `GET` | `/api/agent-quota` | The quota readings the caller may see |
| WebSocket | `/ws/<provider>/auth-status`, `/ws/agent-auth/<provider>` | Live sign-in state |

## Configuration

The feature reads no environment variables. `core/config` reads `HOME`,
`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `KIMI_CODE_HOME`, and the whole environment
once at startup; `integration/builtin` passes them to every `NewFactory` as a
`service.HostEnvironment`, and the login launcher starts commands from the same
environment.

## Depends on

- `core/access`: who is calling and the permission policy for accounts.
- `core/audit`: recording each use of a provider account.
- `core/storage`: writing CLI credential files through a temporary copy.
- `service/project` and `service/auth` (legacy services): projects and the
  signed-in user.
- `model/conversation`: the history records handed between harnesses.
- `shared/output`: trimming CLI output kept in install errors.

## Known exceptions

- Tests stay beside the code they test, in its own package, instead of in
  `tests/`: they exercise unexported parsers and protocol handling the feature
  does not export. `colocatedTests` in the architecture check allows this for
  this feature only.
