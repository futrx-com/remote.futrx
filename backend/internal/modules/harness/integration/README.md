# Harness integrations

Each folder here connects Remote to one agent CLI, or holds code those CLIs
share. The rest of the harness module only knows the provider-neutral
contract in [`service/`](../service/): a run request in, normalized events out.
Everything native to a CLI (its flags, protocol, output format, files, sign-in,
and errors) stays in its folder here.

| Folder | What it is |
| --- | --- |
| [`claude/`](claude/) | Claude Code, on the adapter contract: stream-json runs through the `runner` bridge, pasted-code sign-in with saved accounts, plan usage, native compaction |
| [`codex/`](codex/) | Codex, on the adapter contract: app-server runs through the `runner` bridge, device-code sign-in with saved accounts, plan usage, approvals and questions during a turn, and handoffs (fork reads, native compaction, incoming history compacted on an isolated thread). Its app-server protocol, shared with `withcodex/`, is `NewProtocol` (a run), `Exchange` (queries), `Export` (handoffs), and `ModelCatalog` (the runtime model catalog of another vendor's models), none of which does I/O itself |
| [`withclaude/`](withclaude/) | Claude Code with other vendors' models, on the adapter contract: one paired harness per vendor, such as "MiniMax (Claude)", each vendor in `vendors/` with an Anthropic-compatible endpoint, running Claude Code's stream-json protocol from `claude/` against it with the vendor's key and models, in a home of its own inside the family's one persistent folder, `/root/.withclaude`, so adding a vendor adds no container mount |
| [`withcodex/`](withcodex/) | Codex with other vendors' models, on the adapter contract: one paired harness per vendor, such as "DeepSeek (Codex)", running the app-server protocol from `codex/` against the vendor's Responses endpoint with the vendor's key, a published model catalog that leaves reasoning to the vendor, and a home of its own inside the family's one persistent folder, `/root/.withcodex`. |
| [`vendors/`](vendors/) | The catalog of model vendors users run with their own API key: each vendor's key page and check, its Anthropic-compatible endpoint for `withclaude/`, its Responses endpoint for `withcodex/`, and the models at each. Adding a vendor here adds its harnesses |
| [`kimi/`](kimi/) | Kimi Code, on the adapter contract: print-mode runs through the `runner` bridge, device-code sign-in with saved accounts whose login is a folder, context export over ACP and `kimi vis` |
| [`deepseek/`](deepseek/) | [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness) via `dsh --profile headless --json`, with managed DeepSeek API keys and per-project session storage |
| [`pi/`](pi/) | [Pi](https://docs.pi.dev/latest/rpc) over JSONL RPC, with provider-qualified models, images, tool events, cancellation and session resume |
| [`opencode/`](opencode/) | OpenCode via [ACP](https://opencode.ai/docs/cli/acp/), with streamed replies, tool approvals, plan mode, usage and session resume |
| [`antigravity/`](antigravity/) | Antigravity (`agy`), the first harness on the adapter contract: stream-json runs through the `runner` bridge, Google sign-in from the browser with saved accounts, each run with a `HOME` of its own, plugins |
| [`builtin/`](builtin/) | The CLIs compiled into Remote, in order, and the catalog built from them |
| [`runtime/`](runtime/) | The process and container command mechanics the bridge uses: `Target`, container commands, `Converse`, and account home scopes |
| [`runner/`](runner/) | Runs a CLI through its `service/adapter` contract: `NewFactory`, the bridge to a `module.Factory`; a `Session` per process; and a `Machine` for work outside a run. Antigravity, Claude, and Kimi run through it |
| [`process/`](process/) | Starts the CLIs' login commands on the host, on a pseudo-terminal when needed |

## Assigning OpenCode and Pi accounts

Under **Settings → Harnesses**, add one named provider login per account.
[`nativeauth/`](nativeauth/) accepts a literal `provider:key`, a native API
key entry, or a dedicated ChatGPT OAuth entry from `auth.json`. For OpenCode
2, paste a one-entry JSON array from `opencode auth export`. OAuth uses
`openai` in OpenCode and `openai-codex` in Pi. Other OAuth schemes and
multi-provider files are rejected. The administrator assigns each saved
account to one user in **Settings → Users**.

Remote renews the OAuth login once for all chats on that account. Discovery
and chat processes receive only the current access token or the literal API
key. The default host login stays untouched. A project shares one CLI home per
assignment across independent sessions. Reassigning an account changes its
home. Users with several logins see models for the selected provider.

## Using OpenCode

Choose OpenCode in a host or project chat. Auto uses the session's model
within the selected provider. OpenCode reads the workspace's `AGENTS.md`
and Remote supplies platform instructions and selected skill names.
Project data persists under `/root/.local/share/opencode`.

OpenCode 2 imports `auth.json` only when creating or migrating its database.
Before each ACP turn, [sync-login.cjs](opencode/sync-login.cjs) updates the
assigned credential in the private account database from Remote's access-only
file. Model discovery uses a fresh home and `models --standalone`. When
upgrading OpenCode, verify both a v1 session migration and a second turn after
an access token change. The helper depends on the v2 SQLite schema.

An approval applies to one tool request, including when the UI offers a
session grant. OpenCode's persistent approval would extend beyond that scope.

## Using DeepSeek Harness

Add a DeepSeek API key under Settings → Harnesses → DeepSeek Harness.
Assign the account in Settings → Users. In a project chat, select DeepSeek Harness and choose Flash or V4 Pro.
The native `dsh` CLI keeps sessions under `/root/.dsh` by assignment.
The Claude Code and Codex pairings have separate settings and sessions.

Remote passes the selected key in the process environment and selects
the model in a temporary overlay. The headless profile takes text on
stdin. Its workspace-write policy rejects actions that require interactive
approval. A follow-up turn reopens the session with `--session-id`.

## Using Pi

Pi stores project sessions under `/root/.pi/agent`. Remote scopes the model
list to the selected provider. It starts Pi with built-in tools and disables extensions,
MCP and trust-gated project configuration. Pi tools run with the permissions
of the host or project process. Remote supplies project instructions and
selected skills. Pi reports when automatic retries and follow-ups have
settled, which ends the turn.

## How a harness works

### 1. It is registered and built

[`builtin/`](builtin/builtin.go) lists every CLI's `NewFactory`, in order.
At startup `cmd/remote` reads the host environment once (`core/config`) and
calls `builtin.NewCatalog`, which calls each `NewFactory(host)`. A factory returns a
`module.Factory` made of three things:

- a **descriptor** (`module.Descriptor`): the stable ID, label, execution
  scopes (host chats, project chats, or both), auth mode and sign-in
  instructions, and features such as session resume and fork, skills, and
  streaming;
- a **provisioning profile** (`provisioning.Profile`, from `Profile()`): what a
  project container needs (the CLI install, credential files, persistent
  folders, runtime assets);
- a **build function**: given the shared `module.Dependencies` (project
  preparer, credential collector, account vault, API-key store, permission
  authorizer, login launcher), it builds the `Provider` and its sign-in
  `auth.Binding`.

The factories form a `module.Catalog`; `Catalog.Build` turns it into a
`module.Runtime` that the chat, capability, sign-in, and quota services use.

### 2. It runs turns through the bridge

Every harness implements the adapter contract in
[`service/adapter/`](../service/adapter/README.md), and
[`runner.NewFactory`](runner/bridge.go) turns it into the platform's
provider. A turn goes through the same steps for every CLI, calling the
adapter in between:

```text
Run
 ├─ Access: check the caller, reserve the login            (from the manifest)
 ├─ Prepare: the account's isolated home, host or project, keys
 ├─ Preparer: network or CLI work before the launch         (the adapter, optional)
 ├─ Launch: arguments, variables, assets, temporary files   (the adapter)
 ├─ Access again: preparation can take long
 ├─ Verify a resume that must stay in the account's home    (SessionFiles)
 ├─ Session: the process, driven by the adapter's Protocol
 └─ Copy back a login the run refreshed                     (Refreshed logins)
```

Access follows the first sign-in method ([`runner/access.go`](runner/access.go)):

| Access | Used by | What it does |
| --- | --- | --- |
| The default login | none of the built-in CLIs | The host login only. A named account and a resume that requires an isolated account home are refused |
| Saved accounts | claude, codex, kimi, antigravity | The requested or active saved account, each in its own isolated CLI home, or the host login when none is active. A CLI with no variable that moves its home, such as agy, finds the isolated home through a `HOME` of its own (`Home.ViaHOME`), with the user home's other entries linked in |
| Keys | withclaude-\*, withcodex-\* | The key the caller may use, pinned to its account, in the method's variable |

The bridge runs the CLI on the host, or in a project container prepared
through the injected `ProjectPreparer`, and maps what the adapter recognizes
to shared errors such as `service.ErrSessionNotFound` or
`service.ErrContextLimit`. A stopped run's turn is interrupted when the
protocol can send interrupts, with ten seconds to end, and the user's answers
to interactions reach the CLI.

### 3. It reports what it can do

`Capabilities` probes the host or project CLI through the `Machine` the
bridge gives the adapter, or the vendor with the login's keys, and returns
its models, reasoning efforts, modes, and defaults. When the probe
fails, it returns the CLI's conservative fallback catalog, a short warning, and
the reason as the error, so the capability cache retries sooner.

### 4. It signs in

The descriptor's auth mode picks the sign-in flow, and the build function
returns the matching binding from `service/auth`:

| Auth mode | Binding | Used by |
| --- | --- | --- |
| `managed-code` | `NewCodeBinding` (paste an authorization code) | claude and antigravity, with saved accounts (both built by the `runner` bridge) |
| `managed-device` | `NewDeviceBinding` (enter a device code) | codex and kimi, with saved accounts (both built by the `runner` bridge) |
| `managed-api-key` | `NewImportBinding` | OpenCode and Pi, with a single native provider credential per account |
| `managed-api-key` | `NewAPIKeyBinding` | DeepSeek Harness, withclaude-\* and withcodex-\*, with named keys (built by the `runner` bridge) |
| `external` | `NewExternalBinding` (the user signs in inside the CLI) | none of the built-in CLIs; the `runner` bridge builds it for an adapter's external method |

Login commands start through the injected `auth.Launcher`
([`process/`](process/)), never `os/exec` in the service. Saved accounts and
their isolated homes are optional; claude, codex, kimi, and antigravity have
them through the `runner` bridge, whose account login, validation, import,
activation, and deletion go through `service/auth`'s account service while
the adapter's `AccountKeeper` says what one account's login is.

### 5. It takes part in handoffs and quota

Every provider also implements `HistoryInput` (another CLI's history as input
to a new turn) and `CompactionConfig`, the `service/compaction` contract (how
it recognizes a full context window and reads or compacts its native context
for a handoff). The run module runs the handoff itself and only reads this
contract. A provider with subscription limits implements `ReadPlanUsage`
(claude and codex, and MiniMax's Token Plan in withclaude-minimax and
withcodex-minimax, whose adapters' `QuotaReader` the bridge
calls for each saved account in a private home and for the host login).

### How they compare

| | Scopes | Auth | Access | Runs through | Plan usage | Copies a login back |
| --- | --- | --- | --- | --- | --- | --- |
| claude | host, project | managed-code | saved accounts | the `runner` bridge with its adapter's stream-json `Protocol`; get_usage, `claude auth status`, and `/compact` in a fork through a `Machine` | yes | yes, per account |
| codex | host, project | managed-device | saved accounts | the `runner` bridge with its app-server `Protocol`; its queries and handoffs over the app server through a `Machine` | yes | yes, per account |
| opencode | host, project | managed-api-key | saved accounts | ACP with a scoped data home | no | no |
| pi | host, project | managed-api-key | saved accounts | JSONL RPC with a scoped agent directory | no | no |
| deepseek | project | managed-api-key | API keys | headless JSON with a scoped DSH_HOME | no | no |
| withcodex-* | project | managed-api-key | API keys | the `runner` bridge with the app-server `Protocol` from `codex/`; the vendor's model provider and published catalog | MiniMax's Token Plan | no |
| withclaude-* | project | managed-api-key | API keys | the `runner` bridge with Claude's stream-json `Protocol`; the vendor's endpoint, key, and models in Claude Code's variables | MiniMax's Token Plan | no |
| kimi | host, project | managed-device | saved accounts | the `runner` bridge with its adapter's print-mode `Protocol`; ACP and `kimi vis` through a `Machine` for export | no | yes |
| antigravity | host, project | managed-code | saved accounts | the `runner` bridge with its adapter's stream-json `Protocol` | no | no |

## Adding a harness

A new harness should implement the adapter contract in
[`service/adapter/`](../service/adapter/README.md) and register
`runner.NewFactory(Adapter{}, host)`. Start from [`antigravity/`](antigravity/),
[`kimi/`](kimi/), or [`claude/`](claude/): `manifest.go` describes the CLI,
`adapter.go` builds its arguments, classifies its failures, and reads its
capabilities, `protocol.go` turns its output into events, and `factory.go`
is one line. Kimi also shows a device-code sign-in whose login folder runs
refresh, a prompt too large for one argument (`LaunchSpec.Program`), and a
context export that talks JSON-RPC to its CLI and reads a local server
through the `Machine` (`acp.go`, `native_context.go`, `model_context.go`).
Claude shows saved accounts (`AccountKeeper`, in `accounts.go` and
`account_validation.go`), a login file kept beside the home
(`Home.Beside`), plan limits read over a two-way exchange
(`plan_usage.go`), forks at a checkpoint, and a compaction run through the
`Machine` with a private file (`native_context.go`). Codex shows a two-way
JSON-RPC protocol with interactions and interrupts, device-code saved
accounts, and handoff exports that read the CLI's files between requests
(`codex/`); `withclaude/` and `withcodex/` show API keys, a
`Preparer` that picks the model and publishes a catalog before each launch,
and one package
registering a harness per vendor, each paired (`Manifest.Pairing`) and
reusing another adapter's launch, protocol, and export.

1. **Decide the contract.** Pick a stable ID (`[a-z][a-z0-9-]*`; it is stored
   in chats and settings, so changing it later is a data migration), the
   execution scopes, the sign-in, and the features the CLI really supports.
   See [Adding an agent](../../../../../docs/dev/agents/07-adding-an-agent.md)
   for each choice.
2. **Write the adapter** in `integration/<name>/`: `manifest.go`,
   `adapter.go` with every method of `Adapter`, `protocol.go`, and a
   one-line `factory.go` returning `runner.NewFactory(Adapter{}, host)`.
3. **Register it** in `CLIs()` in [`builtin/builtin.go`](builtin/builtin.go).
   The [conformance suite](../tests/conformance_test.go) runs every CLI in
   that list, and fails while a folder with a `factory.go` is missing from it.
4. **Test it.** The conformance suite runs every CLI through the same contract:
   descriptor and profile rules, host paths from the host environment, history,
   compaction, the fallback catalog, refusing runs without access before
   anything starts, reporting a missing CLI, and stopping on cancel. Pass it
   without adding to `knownDivergences`. Then add the CLI's own tests to
   [`tests/`](../tests/), through its exported API, with a fake CLI on PATH
   run through the bridge. Name them after the package, such as
   `tests/acme_adapter_test.go` with `TestAcme…` tests and `acme…` helpers,
   so every package's tests can share the one `tests` package. Capture
   fixtures from the pinned CLI with `HOME` and the CLI's home variable set
   to empty scratch folders, never a real login.
5. **Check release safety.** Profile paths, download URLs, and version pins in
   `factory*.go`, `manifest*.go`, `install*.go`, `provisioning*.go`,
   `constants.go`, and `assets/` are protected by the
   [release classifier](../../../../../.github/scripts/classify-release.sh):
   changing them requires an infrastructure release.
6. **Document it** in the [harness README](../README.md) and the
   [agent docs](../../../../../docs/dev/agents/README.md).

## Rules for these folders

From [Backend guardrails](../../../../../.development/guardrails/backend/README.md):

- An integration package may import its own module's `service/` packages,
  other integration packages here (such as `runtime`, or `codex` from
  `withcodex`), core,
  and shared packages, never another module.
- No environment reads: values come in through `NewFactory(host)` and the
  injected dependencies.
- No mutable package-level variables; build values such as profiles in
  functions.
- Each package keeps its constants in `constants.go` and its sentinel errors
  in `errors.go`; every function and type has a doc comment.
- Tests live in the module's [`tests/`](../tests/) package and test this code
  through its exported API, each file and helper named after its package.

## Read next

- [Harness module README](../README.md): the service packages, storage, and routes
- [Adding an agent](../../../../../docs/dev/agents/07-adding-an-agent.md): every contract decision in detail
- [Runtime and event parsing](../../../../../docs/dev/agents/02-runtime-and-event-parsing.md)
- [Capabilities, cache, and refresh](../../../../../docs/dev/agents/03-capabilities-cache-and-refresh.md)
- [Authentication and access](../../../../../docs/dev/agents/04-authentication-and-access.md)
- [The Codex app-server](../../../../../docs/dev/agents/08-codex-app-server-architecture.md)
