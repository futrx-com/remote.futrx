# Harness adapter

`RemoteHarnessAdapter` is the one contract a harness CLI implements to run in
Remote. The adapter **describes** the CLI and **translates** between it and
Remote. The platform **runs** it: processes, the run lifecycle, accounts,
credentials, containers, and timeouts are written once for every CLI.

Nothing here performs I/O. When an adapter needs its CLI or the CLI's files
outside a run, the platform hands it a `Machine`.

Status: Antigravity and Kimi run on it (`integration/antigravity/`,
`integration/kimi/`). The other three harnesses still have hand-written
providers;
[`tests/adapter_builtin_manifest_test.go`](../../tests/adapter_builtin_manifest_test.go)
writes each shipped harness as a manifest to prove they fit. The process
runner and the `Machine` implementation are in `integration/runner/`, because
they start processes; the platform packages for options, MCP servers,
extensions, and input are `service/options/`, `service/mcp/`,
`service/extensions/`, and `service/input/`. `runner.NewFactory` is the bridge that turns an adapter
into the `module.Factory` the platform registers; it runs harnesses that sign
in externally, with a pasted code, with a device code, or not at all, with
the login in files or in a folder, refreshed by runs or not. It refuses
API-key methods, saved accounts, and a login kept in both files and a
folder (`ErrUnsupportedSignIn`) until the harnesses that use them move
over.

## Required

| Method | Returns | Holds |
| --- | --- | --- |
| `Manifest()` | `Manifest` | Plain data, see below |
| `Launch(run, at)` | `LaunchSpec` | Arguments, extra environment, files kept across runs (`Assets`), files for this run only (`TempFiles`, in `at.TempDir`), and a helper `Program` that starts in place of the binary when needed, such as `sh` handing a CLI a prompt too large for one argument. `run` is the request plus its resolved `Options` and its `MCPServers` |
| `NewProtocol(run)` | `Protocol` | Per-process state that turns stdout lines into `Event`s and Remote's input into stdin bytes |
| `ClassifyFailure(f)` | `error` | Native errors mapped to typed ones: `service.ErrSessionNotFound`, `service.ErrContextLimit`, `ErrNotSignedIn`, `ErrRateLimited`. `f.Started` says whether a turn began |
| `Capabilities(ctx, login)` | `service.Capabilities` | Models, efforts, and modes, through `login.Machine` or the vendor with `login.Keys`; the fallback catalog with an error when that fails |

## Optional

| Interface | Implement when | Used for |
| --- | --- | --- |
| `Preparer` | Work is needed before launch, such as resolving the model with the run's key | Returns the run `Launch` receives, and extra assets |
| `ContextExporter` | `Handoff.NativeCompaction` is set (required) | Reading or compacting the CLI's own session for a handoff |
| `QuotaReader` | `Platform.Quota` is set (required) | One login's plan limits; the platform picks which logins and when |
| `CredentialChecker` | A file-based login needs more than "the files exist" | Sign-in status, the end of a login, and before and after copying a login into a container |
| `KeyValidator` | A sign-in method is an API key (required) | The keys' format offline, and the keys with the vendor before saving them |
| `ExtensionManager` | `Extensions.Kinds` lists kinds (required) | Listing, installing, removing, and turning on or off what is installed in a login's CLI home |
| `HistoryImporter` | Another harness's history needs a custom format | Otherwise `service.PromptWithHistory` |
| `TokenizerSource` | The CLI's tokens can be counted | Measuring what fits in a handoff |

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
| `Converse(protocol, args...)` | Two-way commands driven by a `Protocol`, such as a JSON-RPC model list, a usage request, or an export through ACP. A `Pusher` protocol also writes between lines, so its caller can send the next request after work of its own; a `ProtocolEnvironment` adds variables the platform does not own, such as a token a local server checks. Ending the context asks the CLI to stop with SIGTERM before it is killed |
| `Fetch(url, headers)` | A GET from inside the machine, on its loopback, for a CLI that serves what an adapter needs from a local server it started with `Converse`; headers, such as a token, never reach a command line |
| `ReadFile(path, offset)`, `Glob(pattern)`, `Remove(path)` | The CLI's own files, such as session transcripts; `ReadFile` reads only what follows `offset`, so a journal can be followed |
| `PrivateDir()` | A folder for a receipt or a hook's output, removed afterwards |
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
| `Skills` | How the CLI invokes skills, and which folders it reads them from |
| `MCP` | Which kinds of MCP server the CLI can load (`Transports`: stdio, HTTP) |
| `Extensions` | Which kinds of extension the adapter can install and manage in the CLI's home (`Kinds`: plugins, CLI-managed MCP servers) |
| `Options` | Every control users can set over the CLI, see below |
| `PersistentState` | Folders that survive container replacement |

`Input`, `Skills`, `MCP`, and `Extensions` describe what the CLI supports,
never the items themselves. Which skills and MCP servers a run gets is
Remote's data: the project's shared skills, linked into the folders `Skills`
names, and the MCP servers in `Run.MCPServers`. Which extensions are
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
| `AuthExternal` | Shows the instructions; the user signs in inside the CLI | Wherever the CLI keeps it |

Each method also says which variables would override it (`StripEnv`), which
variables every command using it needs (`Credentials.Env`, such as one that
keeps the login in a file rather than the system keyring), and whether users
can keep several logins (`SavedAccounts`). The bridge runs a pasted-code or
device-code login on the server and copies its files (`Credentials.Files`)
or folder (`Credentials.Directory`) into each project container before
every run. A login no run refreshes replaces the container's own. One that
runs refresh (`Credentials.Refreshed`) is copied in only when the server's
copy is newer, and copied back to the server after each successful project
run, one run at a time. A project with no login on the server or in the
container fails before the CLI starts. On the server, the CLI home follows
the server's own value of `Home.EnvVar` when it sets one. A run uses one
method, named in `LaunchContext.Method` and `Login.Method`.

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
it reads, such as overriding the system prompt, auto-compaction, turn and
budget limits, or which tools it may use.

Each `Option` has an ID, a label, a type (`bool`, `number`, `string`, `text`,
`choice`, `list`, `secret`), choices or bounds, an optional default (none
leaves the CLI's own), and whether a change needs a new native session
(`SessionBound`).

- **Standard IDs** (`StandardSystemPrompt`, `StandardAppendSystemPrompt`,
  `StandardAutoCompaction`, `StandardCompactionThreshold`, `StandardMaxTurns`,
  `StandardMaxBudgetUSD`, `StandardWebSearch`, `StandardAllowedTools`,
  `StandardDeniedTools`) mean the same on every CLI, so one control in Remote
  works for each harness that declares it. Each has a fixed type.
- **Custom IDs** are `<harness ID>.<name>`, such as `claude.strict_mcp_config`,
  for anything only one CLI has.

The platform stores the values users choose as JSON (`OptionValues`), checks
them with `Manifest().Options.Resolve`, and passes the result in `Run.Options`.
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
| `EventSessionIdentified` | The native session ID, for resume and fork |
| `EventTurnStarted` / `EventTurnCompleted` | A turn's bounds, with usage, checkpoint, and whether it was interrupted. Reporting the start is optional: accepted input, text, reasoning, or tool content opens a turn |
| `EventJobStarted` / `EventJobFinished` | Background work that outlives its turn (needs `Turns.BackgroundJobs`) |
| `EventInteractionRequested` / `EventInteractionResolved` | An approval or question waiting for an answer (needs `Turns.Interactions`) |
| `EventFailed` | A failure, typed when recognized |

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
			Credentials:  adapter.Credentials{Files: []string{"auth.json"}, Refreshed: true},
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
launch     spec := a.Launch(run, at); spec.Validate(manifest, run); write TempFiles;
           set the method's key and fixed variables and the secret variables; start the binary
start      proto := a.NewProtocol(run); lc := NewLifecycle(manifest.Features.Turns)
           write proto.Start(); lc.Sent(Input{Kind: InputTurn})
each line  out := proto.Decode(line); write out.Writes; lc.Observe(each event);
           forward EventContent to the chat
input      in.Message.Validate(manifest.Input); lc.Allow(in) → proto.Send(in) → write → lc.Sent(in)
           (ErrInputUnsupported for an interrupt → signal the process)
settle     two-way session: close stdin once lc.Settled()
exit       outcome := lc.Exited(waitErr); remove TempDir;
           on failure, a.ClassifyFailure(Failure{..., Started: outcome.Started})
```

## Files

| File | Holds |
| --- | --- |
| `adapter.go` | `RemoteHarnessAdapter`, every optional interface, `Failure`, `Validate` |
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
