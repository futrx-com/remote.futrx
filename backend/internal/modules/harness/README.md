# Harness

## Owns

The agent CLIs Remote runs prompts through (Claude Code, Codex, Kimi, OpenCode, DeepSeek Harness, Pi, and
Antigravity, and Claude Code or Codex with other vendors' models, such as
"MiniMax (Claude)" and "MiniMax (Codex)") behind one provider-neutral contract: what a run request
and its events look like, which providers are configured and in what order,
what each provider can do (models, efforts, features), how a project is
prepared for a run, how provider accounts and API keys sign in and who may use
them, the last subscription-quota reading per account and its history, and how each CLI takes part
in handing a conversation's history to another harness (the run module runs
the handoff itself).

Each CLI has its own package in `integration/`. The CLIs compiled into Remote,
and their order, are listed in `integration/builtin`, which the commands that
start Remote call. How a CLI
integration works, and how to add one, is in
[`integration/README.md`](integration/README.md).

## Packages

`service/` is split into subpackages, one level deep, so each part keeps its
own entry point. A package with a `service.go` declares `Service` and `New`
there. The module root holds the types other modules and `storage/` share:
`ProviderID`, the history handed between harnesses (`History`,
`HistoryRecord`), saved accounts, and quota readings.

| Package | Entry point | Holds |
| --- | --- | --- |
| `service/` | `Registry`, `Provider` (`provider.go`) | The shared vocabulary: `ProviderID`, `RunRequest`, `Event`, capabilities, history, usage, and the interfaces providers implement |
| `service/module/` | `Catalog`, `Factory` | The contract every provider implements, and the catalog that builds the configured providers into one `Runtime` |
| `service/auth/` | `Registry`, `AccountVault`, `CodeService`, `DeviceService`, `APIKeyService` | Provider sign-in (authorization code, device code, API key), saved accounts, and their permissions. Login commands run through a `Launcher` |
| `service/accountaccess/` | `Service` | Applies the permission policy to provider accounts |
| `service/capability/` | `Service` | Aggregates and caches each provider's capability catalog |
| `service/adapter/` | `RemoteHarnessAdapter`, `Lifecycle` | The single contract a new harness CLI implements: a `Manifest` (identity, install, features, sign-in methods, the inputs it takes such as images and files, home folder, skills, and the options users can set over the CLI), `Launch` arguments, a `Protocol` that turns CLI output into `Event`s and Remote's input into stdin bytes, failure classification, capability discovery, the MCP servers Remote gives each run, and optional interfaces for preparation, context export, quota, login checks, saved accounts' logins, and extensions such as plugins. The platform reaches the CLI outside a run through a `Machine`. Also the platform's `Lifecycle` of one process: its turns, the background jobs that outlive them, the agent turns those start, and how it ended. Performs no I/O. Antigravity, Claude, and Kimi run on it; see its [README](service/adapter/README.md) |
| `service/options/` | `Service` | `Global` stores and validates reviewed, non-secret launch settings across accounts. The separate user, project and chat service remains unwired. |
| `service/mcp/` | `Service` | Stores Remote's MCP servers per user or project, with secret settings in a secret store, and builds a run's servers with each secret behind a variable. Not used yet |
| `service/extensions/` | `Service` | Checks the kind and asks an authorizer before installing, removing, or toggling an extension through a harness's adapter. Not used yet |
| `service/input/` | `Service` | Turns what a user sends (text, uploads, skills, mentions, or a command) into a harness's checked message, naming attachment files for CLIs that read them from disk. Not used yet |
| `service/compaction/` | `Integration`, `Config` | The contract a CLI implements to take part in native handoffs: recognizing a full context window (`NativeLimit`), reading or compacting a source session (`NativeSession`), and counting tokens. The run module runs the handoffs |
| `service/execution/` | `Preparer` | Prepares a project's container for a run |
| `service/provisioning/` | `Profile` | What each CLI needs installed and mounted: specs, credentials, runtime assets, and the default skills |
| `service/quota/` | `Service` | Remembers the last subscription-quota reading per provider account, and keeps the history of readings |
| `service/hostcli/` | `Installer` | Converges the CLIs installed on the host |
| `integration/process/` | `Launcher` | Starts the CLIs' login commands on this host, on a pseudo-terminal when needed |
| `integration/codex/` | `NewFactory`, `Adapter`, `NewProtocol`, `Exchange`, `Export`, `LaunchArgs`, `NewCLISpec`, `ModelCatalog` | Codex's adapter: its manifest with the device-code sign-in and saved accounts, the app-server launch, protocol, and failure classification, capabilities, plan usage, account descriptions, a login check that refuses API keys, and handoff exports. `NewFactory` hands it to `runner.NewFactory`. Its app-server protocol (a run's protocol, queries, handoff exports, and the runtime model catalog of another vendor's models, none of which does I/O itself) is shared with `withcodex/` |
| `integration/withclaude/` | `NewFactory`, `Vendors`, `Adapter` | Claude Code with other vendors' models: one paired harness per vendor in `vendors/` with an Anthropic-compatible endpoint, each with the vendor's Anthropic-compatible endpoint, key check, models, and home, running Claude's launch, protocol, and context export. For a vendor with a model list, it offers each key the models the list names, read at most once an hour per key and kept in memory, and the catalog's models while there is no key or no answer. `NewFactory` hands each to `runner.NewFactory` |
| `integration/withcodex/` | `NewFactory`, `Vendors`, `Adapter` | Codex with other vendors' models: one paired harness per vendor in `vendors/` with a Responses endpoint, each with the vendor's Responses endpoint, key check, models, published model catalog, and home, running the app-server launch, protocol, and handoff export from `codex/`. `NewFactory` hands each to `runner.NewFactory` |
| `integration/vendors/` | `Catalog`, `Vendor`, `Check`, `ModelList` | The catalog of model vendors users run with their own API key, with each vendor's key check and its endpoints for Claude Code and Codex, and the model lists Remote reads from Anthropic's API and OpenRouter. `withclaude/` and `withcodex/` build one harness per vendor and endpoint |
| `integration/claude/` | `NewFactory`, `Adapter` | Claude Code's adapter: its manifest with the pasted-code sign-in and saved accounts, stream-json launch arguments, protocol, failure classification, capabilities, plan usage, login check, saved accounts' logins, and context export (a transcript read, or `/compact` in a fork). `NewFactory` hands it to `runner.NewFactory` |
| `integration/antigravity/` | `NewFactory`, `Adapter` | Antigravity's adapter: its manifest with the pasted-code sign-in and saved accounts, each run with a `HOME` of its own (`Home.ViaHOME`), launch arguments, stream-json protocol, failure classification, capabilities, and plugins. `NewFactory` hands it to `runner.NewFactory` |
| `integration/deepseek/` | `NewFactory`, `Adapter` | Native DeepSeek Harness project chats using the headless profile, saved keys and persistent sessions. |
| `integration/pi/` | `NewFactory`, `Adapter` | Pi RPC host and project chats with assigned provider accounts, model discovery and persistent session resume. |
| `integration/opencode/` | `NewFactory`, `Adapter` | OpenCode host and project chats over ACP, with assigned provider accounts, model discovery, session resume, plan mode and tool approvals. |
| `integration/kimi/` | `NewFactory`, `Adapter` | Kimi Code's adapter: its manifest with the device-code sign-in and saved accounts, whose login is the whole credentials folder, print-mode launch arguments and project agent, stream-json protocol, failure classification, capabilities, and context export over ACP and `kimi vis`. `NewFactory` hands it to `runner.NewFactory` |
| `integration/builtin/` | `NewCatalog`, `CLIs` | The CLIs compiled into Remote, in registration order, and the catalog built from them. Only the commands under `cmd/` and tests import it |
| `integration/runner/` | `NewFactory`, `Start`, `Session`, `NewMachine` | Runs a CLI through its adapter. `NewFactory` is the bridge to the platform: it turns an adapter into the `module.Factory` the catalog registers, with the descriptor and profile from its manifest and a provider that grants each turn a login, prepares it, and runs it through a `Session`, which drives a dedicated or shared process with the adapter's `Protocol` and `Lifecycle`. A `Machine` lets adapters run their CLI and read its files inside its home. The bridge runs external, pasted-code, device-code, and api-key sign-in, or none: a managed login runs on the server through `service/auth`'s code or device sign-in, its files or folder are copied into project containers, and a login that runs refresh is copied back after each project run. A pasted-code or device-code login kept in files or a folder may keep saved accounts through `service/auth`'s account service, with project homes scoped to assignments, and a harness with plan limits has each login's read. An api-key method's keys, one or several named, reach each run in their variables. Interactions reach the chat as cards and the user's answers reach the CLI; a stopped run's turn is interrupted when the protocol can. Every built-in harness runs through it |
| `integration/runtime/` | `Target`, `Converse`, `AccountHomeScope` | The process and container command mechanics the bridge uses |
| `storage/` | `Store`, `QuotaStore` | The files in `DATA_DIR`: each provider's API key and saved accounts, and the last quota reading per account. See [Storage](#storage) |
| `transport/` | `Handler` (`handler.go`), `Socket` | The HTTP routes (sign-in, capabilities, plan limits, skills, and the provider accounts a permission can be assigned on) and the sign-in status WebSocket. They read who is calling from `core/transport` and answer 401 or 403 themselves; the service decides what an account manager or account user may see. Each sign-in binding records the logins it starts, submits, or cancels in the audit log |
| `tests/` | | Every test of the module, through its exported API. Each package's tests carry its name (`claude_protocol_test.go`, `TestClaude…`, `claude…` helpers). Also the conformance suite every CLI passes (`conformance_test.go`, with the checks a CLI does not meet yet in `knownDivergences`), and other cross-CLI tests, such as every receiver keeping native context in a handoff. `TestMain` (`environment_test.go`) starts them with a scratch `HOME` and without the CLIs' home and API-key variables, so no test touches a login on the machine running it |

### Adapter parts and the packages that run them

Each part of the adapter has one platform package that runs it, named after
it:

| Adapter part | Platform package |
| --- | --- |
| `Auth` (sign-in methods, saved accounts), `CredentialChecker`, `AccountKeeper` | `service/auth/`, with `service/accountaccess/` for who may use which account |
| `Capabilities` | `service/capability/` |
| `QuotaReader` | `service/quota/` |
| `Handoff`, `Compaction` (with its `Tokenizer`), `ContextExporter` | `service/compaction/`, whose rules the run module's handoffs apply; the tokenizers in `integration/tiktoken/` |
| `Install`, `Home`, `PersistentState`, the `Skills` link | `service/provisioning/`, `service/hostcli/`, `service/execution/` |
| `Skills` (which skills a chat can select) | `service/skills/`, reading folders through `integration/skillfolders/` |
| `Options` | `service/options/` |
| `MCP` | `service/mcp/` |
| `Extensions` | `service/extensions/` |
| `Input` | `service/input/` |
| `Launch`, `Protocol`, `Lifecycle`, `Machine`, `FailureReader` | `integration/runner/` |
| The list of harnesses | `service/module/` (`Catalog`) |

Each package keeps its own constants in `constants.go` and its sentinel
errors in `errors.go`. Integration packages may import each other. Outside
the module, only the commands under `cmd/` import `integration/builtin`, and
nothing else imports an integration package except tests.

## Storage

`storage/` keeps the harness's files in `DATA_DIR`, each written through a
temporary copy with mode 0600. The types it reads and writes (`AccountSet`,
`AccountQuota`, `Quota`) live in the module root, and the service packages
alias them.

- `DATA_DIR/agent-api-keys.json` and `DATA_DIR/agent-accounts.json`
  (`Store`, which `auth.OpenCredentials` opens): saved API keys and provider
  accounts.
- `DATA_DIR/agent-quota.json` (`QuotaStore`, which `quota.Open` opens): the
  last quota reading per account: the session and weekly windows, and the
  credit balance if the provider reports one.
- `DATA_DIR/agent-quota-history/YYYY-MM.jsonl` (`QuotaStore`): every changed
  reading, and an unchanged one at most every five minutes, one append-only
  file per UTC month. Each run adds the readings known when it started
  (`before`) and ended (`after`).

## Routes

Served by `transport/`, which `cmd/remote/harness.go` builds:

| Method | Path | Purpose |
| --- | --- | --- |
| `GET`, `PUT` | `/api/harness-options/{provider}` | Inspect or replace global overrides with `agents.options.manage`. An empty object resets overrides. |
| `GET` | `/api/agent-auth` | Every provider's sign-in state, as the caller may see it |
| `GET` | `/api/<provider>/auth-status` | One provider's raw sign-in status, for account managers |
| `POST`, `DELETE` | `/api/<provider>/login/*`, `/api/<provider>/accounts/*` | One provider's logins, API keys, and saved accounts, for administrators |
| `GET` | `/api/agent-capabilities` | The capability catalogs |
| `GET` | `/api/agent-quota` | The quota readings the caller may see |
| `GET` | `/api/agent-quota/history` | One page of past readings of the accounts the caller may see, newest first, by default of the last 30 days. Filters: `provider`, `accountId`, `from`, `to`. With `runId`, the readings before and after that run instead. `measuredAt` says how old each is. Other runs and devices share the account, so their difference is not what the run consumed |
| `GET` | `/api/skills` | The skills a chat can select |
| `GET` | `/api/admin/permissions/accounts` | The provider accounts a permission can be assigned on |
| WebSocket | `/ws/<provider>/auth-status`, `/ws/agent-auth/<provider>` | Live sign-in state |

## Configuration

The module reads no environment variables. `core/config` reads `HOME`,
`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `KIMI_CODE_HOME`, and the whole environment
once at startup; `integration/builtin` passes them to every `NewFactory` as a
`service.HostEnvironment`, and the login launcher starts commands from the same
environment. `core/config` also reads `AGENT_CAPABILITY_TIMEOUT`. The capability
cache lifetimes, the credential sync timeout, and the host CLI version probe
timeout are this module's constants (`constants.go`), which the wiring passes
in.

## Depends on

- `core/access`: who is calling and the permission policy for accounts.
- `core/audit`: recording each use of a provider account and each sign-in
  step.
- `core/transport`: who is calling, and JSON responses.
- `core/storage`: writing CLI credential files and the module's own files
  through a temporary copy.
- `service/project` and `service/auth` (legacy services): projects and the
  signed-in user.
- `shared/output`: trimming CLI output kept in install errors.
