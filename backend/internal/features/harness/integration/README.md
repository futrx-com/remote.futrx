# Harness integrations

Each folder here connects Remote to one agent CLI, or holds code those CLIs
share. The rest of the harness feature only knows the provider-neutral
contract in [`service/`](../service/): a run request in, normalized events out.
Everything native to a CLI (its flags, protocol, output format, files, sign-in,
and errors) stays in its folder here.

| Folder | What it is |
| --- | --- |
| [`claude/`](claude/) | Claude Code, on the adapter contract: stream-json runs through the `runner` bridge, pasted-code sign-in with saved accounts, plan usage, native compaction |
| [`codex/`](codex/) | Codex, on the adapter contract: app-server runs through the `runner` bridge, device-code sign-in with saved accounts, plan usage, approvals and questions during a turn, and handoffs (fork reads, native compaction, incoming history compacted on an isolated thread) |
| [`minimax/`](minimax/) | MiniMax: the Codex app-server with a MiniMax endpoint and API keys |
| [`kimi/`](kimi/) | Kimi Code, on the adapter contract: print-mode runs through the `runner` bridge, device-code sign-in, context export over ACP and `kimi vis` |
| [`antigravity/`](antigravity/) | Antigravity (`agy`), the first harness on the adapter contract: stream-json runs through the `runner` bridge, Google sign-in from the browser, plugins |
| [`builtin/`](builtin/) | The CLIs compiled into Remote, in order, and the catalog built from them |
| [`codexharness/`](codexharness/) | The Codex app-server protocol, shared by `codex/` and `minimax/`: `NewProtocol` (a run), `Exchange` (queries), and `Export` (handoffs) for adapters, and the hand-written run loop MiniMax still uses |
| [`runtime/`](runtime/) | The shared turn runner of the hand-written providers, its access strategies and credential copy-back, and the process and container commands the bridge uses too |
| [`runner/`](runner/) | Runs a CLI through its `service/adapter` contract: `NewFactory`, the bridge to a `module.Factory`; a `Session` per process; and a `Machine` for work outside a run. Antigravity, Claude, and Kimi run through it |
| [`process/`](process/) | Starts the CLIs' login commands on the host, on a pseudo-terminal when needed |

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

### 2. It runs turns through a shared runner

A provider implements `service.Provider`: `ID`, `Capabilities`, and `Run`.
A hand-written provider's `Run` is one call to
[`runtime.RunTurn`](runtime/turn.go) with a `runtime.TurnSpec`; the `runner`
bridge runs the same steps itself for a harness on the adapter contract. The
runner does the steps every CLI shares, and calls the CLI's own code in
between:

```text
RunTurn
 ├─ Access: check the caller, reserve the account        (strategy)
 ├─ Prepare: request rules, account home, Target, binary  (the CLI)
 ├─ Access again: preparation can take long               (strategy)
 ├─ Verify a resume that must stay in the account's home
 ├─ Execute: run the CLI, parse its output, map errors    (the CLI)
 └─ WriteBack: copy a refreshed login back                (optional)
```

Access is one of three strategies in [`runtime/access.go`](runtime/access.go);
the bridge has its own copy of the first two
([`runner/access.go`](runner/access.go)), picked from the manifest:

| Strategy | Used by | What it does |
| --- | --- | --- |
| `DefaultLoginAccess` | kimi, antigravity (both through the `runner` bridge) | The host login only. A named account and a resume that requires an isolated account home are refused |
| `SavedAccountAccess` | claude and codex, both through the `runner` bridge | The requested or active saved account, each in its own isolated CLI home, or the host login when none is active |
| `APIKeyAccess` | minimax | The key the caller may use, pinned to its account |

`Prepare` returns where the CLI runs as a `runtime.Target` (the host with a
directory and environment, or a project container prepared through the
injected `ProjectPreparer`) and the binary. `Execute` builds the command with
`turn.Target.Command(...)`, runs it with the CLI's parser or protocol, and
maps native failures to shared errors such as `service.ErrSessionNotFound` or
`service.ErrContextLimit`. A CLI whose runs refresh a login sets
`WriteBack` to a `runtime.CredentialWriteBack`.

A harness on the adapter contract does not write a `TurnSpec`: the `runner`
bridge grants the login, prepares the target from the manifest (in a saved
account's isolated home when the run uses one), calls the adapter's
`Launch`, runs the CLI through a `Session` driven by the adapter's
`Protocol`, checks a resume that must stay in its account's home against
the adapter's `SessionFiles`, and copies a login back when the sign-in
method's login is `Refreshed`: to the run's saved account, or to the host.

### 3. It reports what it can do

`Capabilities` probes the host or project CLI and returns its models,
reasoning efforts, modes, and defaults: a hand-written provider through
`runtime.NewCapabilityCommand`, an adapter through the `Machine` the bridge
gives it. When the probe
fails, it returns the CLI's conservative fallback catalog, a short warning, and
the reason as the error, so the capability cache retries sooner.

### 4. It signs in

The descriptor's auth mode picks the sign-in flow, and the build function
returns the matching binding from `service/auth`:

| Auth mode | Binding | Used by |
| --- | --- | --- |
| `managed-code` | `NewCodeBinding` (paste an authorization code) | claude, with saved accounts, and antigravity (both built by the `runner` bridge) |
| `managed-device` | `NewDeviceBinding` (enter a device code) | codex, with saved accounts, and kimi (both built by the `runner` bridge) |
| `managed-api-key` | `NewAPIKeyBinding` | minimax |
| `external` | `NewExternalBinding` (the user signs in inside the CLI) | none of the built-in CLIs; the `runner` bridge builds it for an adapter's external method |

Login commands start through the injected `auth.Launcher`
([`process/`](process/)), never `os/exec` in the service. Saved accounts and
their isolated homes are optional; claude and codex have them through the
`runner` bridge, whose account login, validation, import,
activation, and deletion go through `service/auth`'s account service while
the adapter's `AccountKeeper` says what one account's login is.

### 5. It takes part in handoffs and quota

Every provider also implements `HistoryInput` (another CLI's history as input
to a new turn) and `CompactionConfig`, the `service/compaction` contract (how
it recognizes a full context window and reads or compacts its native context
for a handoff). The run feature runs the handoff itself and only reads this
contract. A provider with subscription limits implements `ReadPlanUsage`
(minimax, and claude and codex, whose adapters' `QuotaReader` the bridge
calls for each saved account in a private home and for the host login).

### How the five compare

| | Scopes | Auth | Access | Runs through | Plan usage | Copies a login back |
| --- | --- | --- | --- | --- | --- | --- |
| claude | host, project | managed-code | saved accounts | the `runner` bridge with its adapter's stream-json `Protocol`; get_usage, `claude auth status`, and `/compact` in a fork through a `Machine` | yes | yes, per account |
| codex | host, project | managed-device | saved accounts | the `runner` bridge with the app-server `Protocol` from `codexharness`; its queries and handoffs over the app server through a `Machine` | yes | yes, per account |
| minimax | project | managed-api-key | API keys | `codexharness` app-server | yes | no |
| kimi | host, project | managed-device | default login | the `runner` bridge with its adapter's print-mode `Protocol`; ACP and `kimi vis` through a `Machine` for export | no | yes |
| antigravity | host, project | managed-code | default login | the `runner` bridge with its adapter's stream-json `Protocol` | no | no |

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
`Machine` with a private file (`native_context.go`). The bridge runs
harnesses that sign in externally, with a pasted code, with a device code,
or not at all so far, and saved accounts of a pasted-code or device-code
login kept in files; until it runs API keys, a harness that needs them is
written by hand as below. Start that kind from [`minimax/`](minimax/).

1. **Decide the contract.** Pick a stable ID (`[a-z][a-z0-9-]*`; it is stored
   in chats and settings, so changing it later is a data migration), the
   execution scopes, the auth mode, and the features the CLI really supports.
   See [Adding an agent](../../../../../docs/dev/agents/07-adding-an-agent.md)
   for each choice.
2. **Create the folder** `integration/<name>/` with these files, as needed:

   | File | Holds |
   | --- | --- |
   | `factory.go` | `NewFactory(host service.HostEnvironment)`: descriptor, profile, and build function |
   | `provider.go` | `Provider`, its constructor, and every method on it: `ID`, `Run`, `Capabilities`, `HistoryInput`, `CompactionConfig` |
   | `command.go` | Native arguments, environment, and prompt transport |
   | `parser.go` | Native output to `service.Event` values |
   | `capabilities.go`, `capability_parser.go` | Fallback catalog and parsing of the CLI's model and control listings |
   | `auth.go` | The managed sign-in service, when the auth mode is managed |
   | `profile.go` | `Profile()`, the provisioning policy |
   | `constants.go`, `errors.go` | The package's constants and sentinel errors |

3. **Write `Run` as a `TurnSpec`:**

   ```go
   func (p *Provider) Run(ctx context.Context, req service.RunRequest, emit func(service.Event)) error {
   	return harnessruntime.RunTurn(ctx, harnessruntime.TurnSpec{
   		Provider: service.ProviderID("acme"),
   		Access:   harnessruntime.DefaultLoginAccess("acme", p.accountAuthorizer),
   		Prepare:  p.prepare, // request rules, then turn.Target and turn.Binary
   		Execute:  p.execute, // turn.Target.Command(...), run, map errors
   	}, req, emit)
   }
   ```

   Read files and folders from the `HostEnvironment` passed to `NewFactory`,
   never from the process environment.
4. **Register it** in `CLIs()` in [`builtin/builtin.go`](builtin/builtin.go).
   The [conformance suite](../tests/conformance_test.go) runs every CLI in
   that list, and fails while a folder with a `factory.go` is missing from it.
5. **Test it.** The conformance suite runs every CLI through the same contract:
   descriptor and profile rules, host paths from the host environment, history,
   compaction, the fallback catalog, refusing runs without access before
   anything starts, reporting a missing CLI, and stopping on cancel. Pass it
   without adding to `knownDivergences`. Then add the CLI's own tests to
   [`tests/`](../tests/), through its exported API: arguments and
   environment, parser fixtures, capability parsing, sign-in, and the profile.
   Name them after the package, such as `tests/acme_parser_test.go` with
   `TestAcme…` tests and `acme…` helpers, so every package's tests can share
   the one `tests` package. Capture fixtures from the pinned CLI with
   `HOME` and the CLI's home variable set to empty scratch folders, never a
   real login.
6. **Check release safety.** Profile paths, download URLs, and version pins in
   `factory*.go`, `profile*.go`, `install*.go`, `provisioning*.go`,
   `constants.go`, and `assets/` are protected by the
   [release classifier](../../../../../.github/scripts/classify-release.sh):
   changing them requires an infrastructure release.
7. **Document it** in the [harness README](../README.md) and the
   [agent docs](../../../../../docs/dev/agents/README.md).

## Rules for these folders

From [Backend guardrails](../../../../GUARDRAILS.md):

- An integration package may import its own feature's `service/` packages,
  other integration packages here (such as `runtime` and `codexharness`), core,
  and shared packages, never another feature.
- No environment reads: values come in through `NewFactory(host)` and the
  injected dependencies.
- No mutable package-level variables; build values such as profiles in
  functions.
- Each package keeps its constants in `constants.go` and its sentinel errors
  in `errors.go`; every function and type has a doc comment.
- Tests live in the feature's [`tests/`](../tests/) package and test this code
  through its exported API, each file and helper named after its package.

## Read next

- [Harness feature README](../README.md): the service packages, storage, and routes
- [Adding an agent](../../../../../docs/dev/agents/07-adding-an-agent.md): every contract decision in detail
- [Runtime and event parsing](../../../../../docs/dev/agents/02-runtime-and-event-parsing.md)
- [Capabilities, cache, and refresh](../../../../../docs/dev/agents/03-capabilities-cache-and-refresh.md)
- [Authentication and access](../../../../../docs/dev/agents/04-authentication-and-access.md)
- [The Codex app-server](../../../../../docs/dev/agents/08-codex-app-server-architecture.md)
