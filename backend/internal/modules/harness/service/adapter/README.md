# Harness adapter

`RemoteHarnessAdapter` is the one contract a harness CLI implements to run in
Remote. The adapter **describes** the CLI and **translates** between it and
Remote. The platform **runs** it: processes, the run lifecycle, accounts,
credentials, containers, and timeouts are written once for every CLI.

Nothing here performs I/O. When an adapter needs its CLI or the CLI's files
outside a run, the platform hands it a `Machine`.

Status: every built-in harness runs on it: Antigravity, Claude, Codex, Kimi,
and Claude Code and Codex with other vendors' models
(`integration/withclaude/`, `integration/withcodex/`).
The process runner and the `Machine` implementation are in
`integration/runner/`, because they start processes; the platform packages
for options, MCP servers, extensions, and input are `service/options/`,
`service/mcp/`, `service/extensions/`, and `service/input/`.
`runner.NewFactory` is the bridge that turns an adapter into the
`module.Factory` the platform registers; it runs harnesses that sign in
externally, with a pasted code, with a device code, with an API key, or not at
all, with the login in files or in a folder, refreshed by runs or not; saved
accounts of a pasted-code or device-code login kept in files or a folder,
each account in an isolated home, and named API keys; with every login's plan
limits read for a harness that has them. It refuses a login kept in both files
and a folder, and a key form other than one secret field
(`ErrUnsupportedSignIn`).

## Required

| Method | Returns | Holds |
| --- | --- | --- |
| `Manifest()` | `Manifest` | Plain data, see below |
| `Launch(run, at)` | `LaunchSpec` | Arguments, extra environment, files kept across runs (`Assets`), files for this run only (`TempFiles`, in `at.TempDir`), and a helper `Program` that starts in place of the binary when needed, such as `sh` handing a CLI a prompt too large for one argument. `run` is the request plus its resolved `Options`, its `MCPServers`, and its compaction rules (`Compaction`) |
| `NewProtocol(run)` | `Protocol` | Per-run state that turns stdout lines into `Event`s and Remote's input into stdin bytes |
| `ClassifyFailure(f)` | `error` | Native errors mapped to typed ones: `service.ErrSessionNotFound`, `service.ErrNativeCheckpointUnavailable`, `service.ErrContextLimit`, `ErrNotSignedIn`, `ErrRateLimited`. `f.Started` says whether a turn began, and `f.Run` is the run, so the session or checkpoint it named can be told from another |
| `Capabilities(ctx, login)` | `service.Capabilities` | Models, efforts, and modes, through `login.Machine` or the vendor with `login.Keys`; the fallback catalog with an error when that fails |

## Optional

| Interface | Implement when | Used for |
| --- | --- | --- |
| `Preparer` | Work is needed before launch, such as resolving the model with the run's key | Returns the run `Launch` receives, and extra assets |
| `ContextExporter` | `Handoff.NativeCompaction` is set (required) | Reading or compacting the CLI's own session for a handoff: the native items, and the compaction's usage and plan-limit readings, which the platform records like a run's. With `Handoff.ProbeIncoming`, it also compacts incoming history on an isolated receiver session and names that session, which a later run restores (`RestoreCompactedSession`) |
| `QuotaReader` | `Platform.Quota` is set (required) | One login's plan limits; the platform picks which logins and when |
| `LimitResetter` | `Platform.LimitResets` is set (required) | One login's plan limits with the usage-limit resets saved up on the plan, read in place of `QuotaReader`, and using one reset when an administrator asks |
| `FailureReader` | The CLI may keep why a run failed only in its own files | After a failed run, reading the reason through the `Machine` the run ran on; a non-nil error replaces `ClassifyFailure`'s |
| `LoginPlanReader` | A pasted-code sign-in can ask for a plan | Read the numbered options after the code so the user can choose a plan before the CLI exits |
| `CredentialChecker` | A file-based login needs more than "the files exist" | Sign-in status, the end of a login, and before and after copying a login into a container |
| `ConcurrentLogin` | A managed login supports concurrent chats | Describe a private host renewal and produce access-only credentials for runs. |
| `Multiplexer` | One CLI process can serve multiple threads | Route responses, events and approvals to the owning run. The runner owns process lifetime. |
| `AccountKeeper` | A file-based sign-in method keeps `SavedAccounts` (required) | Which part of the credential files is one account's login (`ReadLogin`, `WriteLogin`), whose it is (`AccountIdentity`), whether the CLI accepts it (`DescribeAccount`, through the `Machine` of a private home), and where a session's files are (`SessionFiles`), for a resume that must stay in its account's home |
| `KeyValidator` | A sign-in method is an API key (required) | The keys' format offline, and the keys with the vendor before saving them |
| `ExtensionManager` | `Extensions.Kinds` lists kinds (required) | Listing, installing, removing, and turning on or off what is installed in a login's CLI home |
| `HistoryImporter` | Another harness's history needs a custom format | Otherwise `service.PromptWithHistory` |

`Validate(a)` checks the manifest, and that claimed features and implemented
interfaces agree both ways (`ErrFeatureMismatch`).

## Machine

The platform's handle on where a CLI runs (host or container) with one CLI
home (the default login's or a saved account's). It applies the manifest's
environment to every command. Relative paths are inside the CLI home, and
nothing outside it or a `PrivateDir` can be read (`ErrOutsideHome`).

| Method | For |
| --- | --- |
| `Output(args...)` | One-shot commands, such as listing models |
| `CombinedOutput(args...)` | One-shot commands whose answer goes to stderr, such as some CLIs' `--help` |
| `Converse(protocol, args...)` | Two-way commands driven by a `Protocol`, such as a JSON-RPC model list, a usage request, or an export through ACP. A `Pusher` protocol also writes between lines, so its caller can send the next request after work of its own; a `ProtocolEnvironment` adds variables the platform does not own, such as a token a local server checks, and may set the home variable only to one of its `PrivateDir` folders, to run the CLI in a private home. Ending the context asks the CLI to stop with SIGTERM before it is killed. A CLI that stops reading its input gets no more writes, but what it prints still reaches the protocol; one that exits with a failure before the protocol closed its input is an error carrying its stderr |
| `Fetch(url, headers)` | A GET from inside the machine, on its loopback, for a CLI that serves what an adapter needs from a local server it started with `Converse`; headers, such as a token, never reach a command line |
| `ReadFile(path, offset)`, `Glob(pattern)`, `Remove(path)` | The CLI's own files, such as session transcripts; `ReadFile` reads only what follows `offset`, so a journal can be followed |
| `PrivateDir()`, `WriteFile(path, data)`, `Link(target, link)` | A folder for a receipt or a hook's output, removed afterwards; a private file in it, such as instructions too large for an argument; and a link in it to part of the CLI home, such as the one session a local server should see when the CLI runs with the folder as its home |
| `Home()`, `WorkDir()` | Paths as the CLI sees them; a context export's `WorkDir` has its links resolved, as a CLI records the folder it ran in |

A `Login` names the sign-in a call is for: its sign-in `Method`, `AccountID`,
`Machine`, and for an API-key method its `Keys`.

## Manifest

| Section | Holds |
| --- | --- |
| `ID`, `Label`, `Scopes`, `Default`, `UnlocksOnboarding` | Identity, where it runs, the default for new chats, and whether its login counts toward unlocking the app (until one such harness is signed in, users only see the screen to connect a provider) |
| `Install` | Binary, version pin, install method (`provisioning.CLISpec`) |
| `Features` | Four groups: `Sessions` (resume, fork, fork at a checkpoint, instructions fixed at creation), `Turns` (plan mode, execution policies, steering, background jobs, interactions), `Handoff` (native compaction, native history import, probing incoming history), `Platform` (application tools, streaming style, quota) |
| `Auth` | The sign-in methods users pick from, see below |
| `Home` | The CLI home relative to the user's home, the variable that moves it, and what is shared into account homes |
| `Input` | What a message may hold besides text, see below |
| `Skills` | How the CLI invokes skills, and which folders it reads them from, see below |
| `MCP` | Which kinds of MCP server the CLI can load (`Transports`: stdio, HTTP) |
| `Extensions` | Which kinds of extension the adapter can install and manage in the CLI's home (`Kinds`: plugins, CLI-managed MCP servers) |
| `Options` | Every control users can set over the CLI, see below |
| `Compaction` | When the chat's context is compacted for this harness: the CLI's message limit, what it lets Remote set about its own compaction, and the rules, see below |
| `PersistentState` | Folders that survive container replacement. Every project container mounts every harness's folders, and a new one stops a running container once to attach it; harnesses of one family share a folder by declaring it alike, so it is mounted once |
| `Pairing` | Set on a harness that runs another harness's CLI against a third-party vendor's models, such as Claude Code with MiniMax's: the CLI's family (`withclaude`, `withcodex`), its label, and the vendor. It signs in with a key first; clients group paired harnesses by family in settings and list each in chats only once it has a saved key |
| `LimitResetGuide` | Set when the vendor gives plans usage-limit resets users decide when to use. A note, shown before Remote uses one when `Platform.LimitResets` is set; otherwise shown under each account with a link to where the vendor lets users use theirs |

`Input`, `Skills`, `MCP`, and `Extensions` describe what the CLI supports,
never the items themselves. Which skills and MCP servers a run gets is
Remote's data: the project's shared skills, which the CLI reads from the
folders `Skills` names, and the MCP servers in `Run.MCPServers`. Which extensions are
installed is read from the CLI through the `ExtensionManager`.

## Sign-in methods

A CLI often has several ways to sign in, such as a subscription, an API key,
or a cloud provider. `Auth.Methods` lists them in the order offered; none
means the CLI needs no sign-in. Each `SignInMethod` has an ID, a label,
instructions, and a kind:

| Kind | The platform | Where the login lives |
| --- | --- | --- |
| `AuthDeviceCode` | Runs `Login.Args` and shows the link and code it prints | Files in the CLI home (`Credentials`) |
| `AuthPastedCode` | Runs `Login.Args`, shows the link, and passes back the code the user pastes | Files in the CLI home |
| `AuthAPIKey` | Shows `Key`: one or more fields, such as a key and a region | Each field in its own variable for every run, plus fixed `Key.Env` variables |
| `AuthImported` | Accepts one native provider credential through the write-only account form | The account store owns the login. `ImportedLogin` supplies the vendor, access-only files and renewal. |
| `AuthExternal` | Shows the instructions; the user signs in inside the CLI | Wherever the CLI keeps it |

Each method also says which variables would override it (`StripEnv`), which
variables every command using it needs (`Credentials.Env`, such as one that
keeps the login in a file rather than the system keyring), and whether users
can keep several logins (`SavedAccounts`). The bridge runs a pasted-code or
device-code login on the server and copies its files (`Credentials.Files`)
or folder (`Credentials.Directory`) into each project container before
every run, and also when the container starts with
`Credentials.SeedOnLaunch`. A login no run
refreshes replaces the container's own. One that runs refresh
(`Credentials.Refreshed`) is copied in only when the server's copy is
newer, and copied back to the server after each successful project run, one
run at a time. A project with no login folder on the server or in the
container fails before the CLI starts; one without login files runs, and the
CLI reports that it is not signed in. Files of the CLI's own configuration
that the login needs (`Credentials.Settings`, such as Kimi's `config.toml`)
are published into the container before each run while the server holds the
login, the server's copy winning, and never copied back. In a container the
variables `StripEnv` names are left unset, not set empty: an empty value is
not an unset one to every CLI. On the server, the CLI home follows the
server's own value of `Home.EnvVar` when it sets one. A CLI that keeps a
login file next to its default home rather than in it, such as Claude's
`.claude.json`, names it in `Home.Beside`: the default home then runs with
`Home.EnvVar` as the server has it, and the file is copied from beside the
server's home to beside the container's. A run uses one method, named in
`LaunchContext.Method` and `Login.Method`.

With `SavedAccounts` on a pasted-code, device-code or imported login, the platform
keeps each account's login in its account store. With `Home.ProjectScoped`,
new project chats share a CLI home per project and account assignment.
Existing conversation homes remain available for resumes and forks.
Independent sessions can run concurrently. A second writer to the same
native session waits. Host runs and adapters without this option retain
conversation homes. The runner links the default home's `Home.Shared`
entries into each home and copies the server's `Credentials.Settings` files
(published as assets in a project).
A login kept in a folder (`Credentials.Directory`) is the whole folder: the
account's home holds exactly its files. The home is moved with
`Home.EnvVar`; a CLI that has no such variable and finds its home only in
`HOME`, such as agy, sets `Home.ViaHOME`, and each isolated home is then
`Home.Dir` inside a user home of its own, which runs get as `HOME`, with
every other entry of the real user home linked in so tools still find the
user's settings. The caller must be
allowed to use the account before and again after the run is prepared; a
run on the default login, while no account is active, holds it so accounts
cannot change under it. Logins, imports, activations, and validations go
through `service/auth`'s account service, with the adapter's
`AccountKeeper` saying what one account's login is; a refreshed login is
copied back to the account it came from, which keeps it only once it
validates as the same account. Plan limits are read for each account in a
private home, never while a run uses it.

### Choosing a credential policy

Set `Credentials.AuthPolicy` on the sign-in method. The choice applies to
the account across chats and projects. Keep provider-specific file layouts,
identity and validation in the adapter.

| Login | Policy |
| --- | --- |
| A CLI that can invalidate the previous token when it renews | `adapter.ManagedOAuth()` (Claude, Codex and Kimi) |
| Independently renewable files | `adapter.FileOAuth()` |
| Static files like Antigravity's, API keys, external or no login | Leave the policy at its zero value. The existing sign-in kind handles delivery. |

Managed OAuth requires saved accounts and forbids launch seeding. Implement
`ConcurrentLogin` to let independent chat homes share a login. `Renewal`
describes the host command that refreshes the login in a temporary home.
`AccessOnly` returns the files a chat needs, excluding refresh tokens and
checking the lifetime of the access token. The manager saves each renewal
once and updates live homes. Their files never sync back. Without this
interface all turns on the same managed account take turns. Legacy logins
copy back only on success.

Model and quota probes use a temporary home while the saved account is idle.
When it is busy, usage skips it and discovery reuses the last authorized
catalog for the same login or calls the adapter with a nil Machine.
An adapter can set `policy.OfflineDiscovery = true`
to always use that fallback. Implement `Capabilities` for a nil Machine
before selecting either option. Never start a second CLI in a project's
default home to work around a busy login.

## Input

A user message is a `Message`: its parts, in order. Text works everywhere;
the manifest's `Input` section lists the other kinds the CLI takes, and the
platform offers only those.

| Part | Holds |
| --- | --- |
| `PartText` | Text |
| `PartImage`, `PartAudio`, `PartVideo`, `PartFile` | An attachment: `MediaType`, its bytes in `Data`, and with `Input.FilesOnDisk` a copy at `Path` the CLI can read |
| `PartSkill` | A skill to use, by `Name` |
| `PartMention` | A file, folder, or app to look at, by `Path` |
| `PartCommand` | One of the CLI's own commands listed in `Input.Commands`, such as `compact`, alone in its message |

`Input` can also limit attachments to some media types (`MediaTypes`, such as
`image/png` or `image/*`) and a size (`MaxBytes`). The platform checks a
message with `Message.Validate(manifest.Input)` before it reaches the adapter.
The first message arrives as `Run.Message` (its text alone is also
`Run.Request.Prompt`); later ones and steering arrive in `Input.Message`.
`Message.Text()` gives the text alone for CLIs that take only text.

## Options

`Features` say what the platform does differently for a CLI. `Options` are
what users can control in the CLI itself: any flag, config key, or variable
it reads, such as overriding the system prompt, turn and budget limits, or
which tools it may use. Compaction is not an option: its rules are the
manifest's `Compaction` section.

Each `Option` has an ID, a label, a type (`bool`, `number`, `string`, `text`,
`choice`, `list`, `secret`), choices or bounds, an optional default (none
leaves the CLI's own), and whether a change needs a new native session
(`SessionBound`).

- **Standard IDs** (`StandardSystemPrompt`, `StandardAppendSystemPrompt`,
  `StandardMaxTurns`, `StandardMaxBudgetUSD`, `StandardWebSearch`,
  `StandardAllowedTools`, `StandardDeniedTools`) mean the same on every CLI, so one control in Remote
  works for each harness that declares it. Each has a fixed type.
- **Custom IDs** are `<harness ID>.<name>`, such as `claude.strict_mcp_config`,
  for anything only one CLI has.

The catalog exposes an independent copy of each schema in
`module.Descriptor.Options`. Use it to discover controls by harness ID.
The runner reads JSON values from the optional `BuildDependencies.GlobalOptions`
callback before each normal launch, validates them with `Manifest().Options.Resolve`,
and passes the result in `Run.Options`. A read or validation failure stops the
launch. Context maintenance uses manifest defaults. The server uses
`service/options.Global` to load per-harness overrides from the data directory.
Set `Global` only on reviewed non-secret controls. The UI supports booleans,
numbers, choices and single-line strings. Keep string patterns compatible with
both Go and HTML validation. Never use an unvalidated value as a CLI flag.

| Harness | Control | Behavior when unset |
| --- | --- | --- |
| Claude and WithClaude | Background task wait after a reply | [Claude Code default](https://code.claude.com/docs/en/env-vars) |
| Claude | Fallback model and estimated USD budget | Omit both flags |
| Codex and WithCodex | [Cached web search](https://developers.openai.com/codex/config-reference) or disabled search | Inherit app-server configuration |
| Antigravity | Print timeout and sandbox | Four hours and CLI sandbox default |
| Kimi | Default model alias for new sessions without an explicit selection | Account default |

Kimi rejects `--plan` with the `--prompt` mode used here. Only declare options
supported by the actual launch path. Keep transport and authentication under
adapter control.

The adapter reads it with `Bool`, `Number`, `String`, or `List`, which report
whether the option has a value, and turns it into the CLI's arguments,
configuration, or protocol fields:

```go
if prompt, ok := run.Options.String(adapter.StandardSystemPrompt); ok {
	args = append(args, "--system-prompt", prompt)
}
```

**Secrets.** An `OptionSecret`, such as a token, names the `EnvVar` it reaches
the CLI in. Its value stays in the platform's secret store: `OptionValues`
only says `true` when one is stored, the platform sets the variable for each
run, and `Options.Secret` gives the adapter the variable's name, never the
value. No other option, launch spec, or MCP setting may use that variable.

## Skills

The harness module owns skills; each adapter says how its CLI finds and
invokes them, from the CLI's documentation:

- `Skills.Folders` are where the CLI reads skills, each relative to the
  workspace (`SkillRootWorkspace`), the CLI home (`SkillRootCLIHome`), or the
  user's home (`SkillRootUserHome`). `Portable` marks a folder whose skills
  follow the login into every container, such as Claude's account skills.
- A project's skills live in `ProjectSkillsFolder` (`.agents/skills`), with
  the skills Remote ships. When the CLI does not read that folder, the
  platform links the CLI's first workspace folder, which must be named
  `skills`, to it, and a project run fails without the link.
- The skills catalog (`service/skills`) offers, for a host chat, the skills in
  the CLI's home and user folders on the server, and for a project chat the
  project's, the CLI's other workspace folders', its portable folders', and
  Remote's.
- A selected skill reaches `Launch` and `NewProtocol` as a `PartSkill` of
  `Run.Message` (`Message.Skills`); a CLI with skills lists `PartSkill` in
  `Input.Parts`. The adapter writes them into the message as the CLI invokes
  them, before the prompt and any history in it.

| CLI | Folders | Invocation |
| --- | --- | --- |
| Claude Code | `.claude/skills` (linked), `$CLAUDE_CONFIG_DIR/skills`, its `synced/` (portable) | The first as `/name` starting the message, the others named after it |
| Kimi Code | `.kimi-code/skills`, `.agents/skills`, `$KIMI_CODE_HOME/skills`, `~/.agents/skills` | `Use these skills: /skill:a /skill:b` |
| agy | `.agents/skills`, `~/.gemini/antigravity-cli/skills`, `~/.gemini/skills`, `~/.gemini/config/skills` | `/a /b` starting the message |

## Compaction

The rules for when a chat's context is compacted are defined once, in
`service/compaction` (`Rules`, `DefaultRules`), and each harness declares its
own in `Manifest.Compaction`. They have two parts:

| Rule | Default | Meaning |
| --- | --- | --- |
| `Auto.Enabled` | `true` | The CLI keeps its own compaction on, making room in its window itself |
| `Auto.ThresholdPercent` | `0` | The share of the window at which the CLI compacts; `0` keeps its own |
| `Handoff.BudgetPercent` | `100` | The share of the receiver's window a handoff may fill: history, request, and a new session's instructions |
| `Handoff.BytesPerToken` | `3` | How tokens are estimated for a receiver whose tokenizer Remote does not have; `0` sends such a handoff unmeasured |
| `Handoff.RetryOnOverflow` | `true` | A handoff the receiver rejects as too long, before any work, is sent again with less history |
| `Handoff.Fallbacks` | `compact-giver`, `compact-receiver`, `trim` | What is done, in order, with history over the budget; with none, a handoff whose history does not fit whole fails |
| `Handoff.OmitToolOutput` | `true` | Trimmed history keeps each tool call but drops its result, so more turns fit |
| `Handoff.ExcerptNewest` | `true` | When not even the newest turn fits, its newest message's end is handed over |

Beside the rules, the section states three facts about the CLI:
`MaxMessageBytes`, the most one message may hold (agy cuts a longer one);
`Auto` (`compaction.AutoSupport`), whether its own compaction can be turned off
and which thresholds it takes; and `Tokenizer`, the official tokenizer of its
models, which Remote ships in `integration/tiktoken` so a handoff to it is
counted exactly. `Validate` refuses rules the CLI cannot follow and a
tokenizer Remote does not ship. A manifest that sets no rules follows
`DefaultRules`.

| CLI | `Tokenizer` | Source |
| --- | --- | --- |
| Kimi Code | `kimi` | Moonshot's `tiktoken.model`, shared by Kimi K2 through K3.1 |
| Claude Code | none | Anthropic publishes no tokenizer for its current models, only a counting API that needs an API key |
| agy | none | Google's local tokenizer stops at Gemini 3; Gemini 4 is counted only by its API |
| Codex (not yet on the adapter) | the encoding tiktoken lists, else `o200k_base` for a GPT model | OpenAI's tiktoken encodings |

A harness without a tokenizer is estimated at `Rules.Handoff.BytesPerToken`.

Everyone applies them:

- The platform gives each run its rules (`Run.Compaction`), and refuses a
  message larger than `MaxMessageBytes` with `service.ErrPromptTransportLimit`
  before the CLI starts.
- The run service applies the handoff rules to every receiver (`compaction.Config`
  carries them, with the message limit). History over the budget or the
  message limit goes through the receiver's `Handoff.Fallbacks` in order,
  each only where the CLIs can: `compact-giver` has the giver's CLI compact a
  fork of its session (`Features.Handoff.NativeCompaction`),
  `compact-receiver` compacts it on a trial session of the receiver
  (`Features.Handoff.ProbeIncoming`), and `trim` drops the oldest turns,
  whole. The request is always sent whole, and one that does not fit alone
  is refused; history still too large after the fallbacks fails the run with
  `run.ErrNoHistoryFits`. A receiver whose CLI compacts itself
  (`Auto.Enabled`) is measured only on what is handed over; otherwise what
  its session already holds counts too.
- The adapter passes the auto rules to its CLI in `Launch`. Claude Code takes
  `DISABLE_AUTO_COMPACT` and `CLAUDE_AUTOCOMPACT_PCT_OVERRIDE`; Kimi reads
  its threshold only from `config.toml` and agy has no setting, so they
  declare no `Auto` support and follow the defaults.

The rules' JSON form (`{"auto": {...}, "handoff": {...}}`) is what users will
change; overrides must pass `Rules.Problems` for the CLI's `AutoSupport`.

## MCP servers

Remote keeps one list of MCP servers and gives it to every run as
`Run.MCPServers`, described the same way for every CLI: a stdio server
(command, args, environment) or an HTTP server (URL, headers). The platform
checks it with `MCPServers.Validate(manifest.MCP.Transports)`, which also
refuses transports the CLI does not load, and a CLI whose manifest lists no
transports gets no servers. Each adapter writes the list in
its CLI's own format, usually a config file in `LaunchSpec.TempFiles` passed
with a flag.

A setting that needs a secret has `FromEnv`, the variable the platform puts the
secret in, instead of `Value`. The adapter writes a reference to that
variable in its CLI's syntax, such as `${REMOTE_MCP_GITHUB_TOKEN}`, so no
secret is written to a file or an argument.

## Extensions

Some CLIs install things into their home: plugins from a marketplace, or MCP
servers kept in their own configuration (`claude mcp add`). An adapter that
lists kinds in `Extensions.Kinds` implements `ExtensionManager`, which
lists, installs, removes, and turns them on or off through a login's
`Machine`. Extensions installed in the default home reach saved accounts
through `Home.Shared`. These are separate from the servers Remote gives each
run.

## Events

A `Protocol` reports what the CLI does with these kinds. Chat content (text,
reasoning, tools, usage, accepted input) travels as `EventContent` wrapping a
`service.Event`.

| Kind | Meaning |
| --- | --- |
| `EventSessionIdentified` | The native session ID, for resume and fork, and the model it runs when the CLI names it |
| `EventTurnStarted` / `EventTurnCompleted` | A turn's bounds, with usage, checkpoint, context size, and whether it was interrupted. Reporting the start is optional: accepted input, text, reasoning, or tool content opens a turn |
| `EventJobStarted` / `EventJobFinished` | Background work that outlives its turn (needs `Turns.BackgroundJobs`) |
| `EventInteractionRequested` / `EventInteractionResolved` | An approval or question waiting for an answer (needs `Turns.Interactions`). The chat shows a card from the `Interaction`'s method, payload, and kind (`InteractionApproval`, `InteractionUserInput`, ...), and closes it with the status and the recorded answers. The protocol resolves a request when it sends the user's answer, when the CLI withdraws it, and when the turn ends |
| `EventFailed` | A failure, typed when recognized, with what the failed turn spent when the CLI says |

## Lifecycle

`Lifecycle` is the platform's record of one process. One process can run
several turns: the user's, and agent turns that a finished background job
starts.

```text
starting ──▶ turn ──▶ background ──▶ turn (agent) ──▶ idle ──▶ exited
                 └──────────────────────────────────────▶ idle
```

`Exited` returns the `Outcome`: completed, interrupted, or failed (for
example `ErrTurnIncomplete` when the process died mid-turn), whether a turn
started, and the jobs it abandoned.

## Writing a harness

Here is a one-way print-mode CLI. [`tests/adapter_test.go`](../../tests/adapter_test.go)
has a complete two-way example with approvals, a background job, a two-way
capability probe, a context export, and a login check.

```go
type Adapter struct{}

func (Adapter) Manifest() adapter.Manifest {
	return adapter.Manifest{
		ID: "acme", Label: "Acme",
		Scopes:   []adapter.Scope{adapter.ScopeHost, adapter.ScopeProject},
		Install: provisioning.CLISpec{
			Binary: "acme", PackageName: "@acme/cli", Version: "1.2.3", InstallMode: provisioning.InstallWithNPM,
			InstallTimeout: 5 * time.Minute, WaitTimeout: 2 * time.Minute,
		},
		Features: adapter.Features{Sessions: adapter.SessionFeatures{Resume: true}},
		Auth: adapter.Auth{Methods: []adapter.SignInMethod{{
			ID: "subscription", Label: "Acme subscription", Kind: adapter.AuthDeviceCode,
			Instructions: "Starts `acme login` on the host.",
			Login:        adapter.LoginCommand{Args: []string{"login"}, URLPattern: `https://acme\.dev/device\S*`, CodePattern: `[A-Z0-9]{4}-[A-Z0-9]{4}`},
			Credentials:  adapter.Credentials{Files: []string{"auth.json"}, AuthPolicy: adapter.FileOAuth()},
		}}},
		Home: adapter.Home{Dir: ".acme", EnvVar: "ACME_HOME"},
	}
}

func (Adapter) Launch(run adapter.Run, _ adapter.LaunchContext) (adapter.LaunchSpec, error) {
	args := []string{"-p", "--output-format", "stream-json"}
	if run.Request.ResumeID != "" {
		args = append(args, "--resume", run.Request.ResumeID)
	}
	return adapter.LaunchSpec{Args: args}, nil
}

func (Adapter) NewProtocol(run adapter.Run) adapter.Protocol { return &protocol{prompt: run.Request.Prompt} }

func (Adapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	out, err := login.Machine.Output(ctx, "models")
	// parse out, or return the fallback catalog with err
}

type protocol struct{ prompt string }

// Start sends the prompt on stdin and closes it.
func (p *protocol) Start() (adapter.Output, error) {
	return adapter.Output{Writes: [][]byte{[]byte(p.prompt)}, CloseInput: true}, nil
}

// Decode maps one JSON line to events, e.g. {"type":"result"} to EventTurnCompleted.
func (p *protocol) Decode(line []byte) (adapter.Output, error) { /* ... */ }

// Send refuses mid-run input; an interrupt then falls back to a signal.
func (p *protocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}
```

A two-way CLI (JSON-RPC) instead writes its handshake in `Start`, answers
responses in `Decode`, and turns `Send` into requests such as starting,
steering, or interrupting a turn.

## How the platform drives it

```text
register   runner.NewFactory(a, host): Validate(a), then the descriptor and profile from the manifest
options    opts := manifest.Options.Resolve(chosen values); servers.Validate(manifest.MCP.Transports)
           message.Validate(manifest.Input)
           run := Run{Request: req, Message: message, Options: opts, MCPServers: servers}
prepare    login := chosen method, account, or keys; prepared := a.Prepare(ctx, run, login) when a Preparer
export     ExportContext(ctx, req, login) instead of a turn, for a context operation
launch     refuse a prompt over Compaction.MaxMessageBytes; run.Compaction = the rules;
           spec := a.Launch(run, at); spec.Validate(manifest, run); write TempFiles;
           set the method's key and fixed variables and the secret variables; start the binary
start      proto := a.NewProtocol(run); lc := NewLifecycle(manifest.Features.Turns)
           write proto.Start(); lc.Sent(Input{Kind: InputTurn})
each line  out := proto.Decode(line); write out.Writes; lc.Observe(each event);
           forward EventContent to the chat
input      in.Message.Validate(manifest.Input); lc.Allow(in) → proto.Send(in) → lc.Sent(in) → write
           and observe its events; the user's answers to interactions arrive as InputAnswer
           (ErrInputUnsupported for an interrupt → signal the process)
stop       the run's context ends: a protocol that sends interrupts gets InputInterrupt and
           10 s to end the turn and exit; then, or at once for any other, kill the process group
settle     two-way session: close stdin once lc.Settled()
exit       outcome := lc.Exited(waitErr); remove TempDir;
           on failure, a.ClassifyFailure(Failure{..., Started: outcome.Started}),
           then a.ReadFailure(ctx, failure, login) when a FailureReader
```

## Files

| File | Holds |
| --- | --- |
| `adapter.go` | `RemoteHarnessAdapter`, every optional interface, `ContextExport`, `AccountProfile`, `Failure`, `Validate` |
| `manifest.go` | `Manifest`, `Home`, `Skills` |
| `features.go` | `Features` and its four groups |
| `options.go` | `OptionSet`, `Option`, `OptionValues`, `Options` |
| `mcp.go` | `MCPServers`, `MCPServer`, `MCPSetting` |
| `extension.go` | `Extension`, `ExtensionKind` |
| `auth.go` | `Auth`, `SignInMethod`, `LoginCommand`, `KeyForm`, `KeyField`, `Credentials` |
| `input.go` | `Message`, `Part`, `InputSupport` |
| `machine.go` | `Machine`, `Login` |
| `launch.go` | `Run`, `LaunchSpec`, `LaunchContext`, `TempFile`, `Preparation` |
| `protocol.go` | `Protocol`, `Pusher`, `ProtocolEnvironment`, `Output`, `Input` |
| `event.go` | `Event`, `Interaction` |
| `lifecycle.go` | `Lifecycle`, `Outcome` |
