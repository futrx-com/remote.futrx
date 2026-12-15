# Adding an agent

Add a native harness when Remote needs to start an agent, manage its
login and translate its conversation protocol. If the goal is to give an
existing agent a new tool or the team a new panel, follow the
[app guide](../installable-applications/README.md) instead.

Implement the adapter in `backend/internal/modules/harness/integration/`,
register its factory in [`builtin.CLIs`](../../../backend/internal/modules/harness/integration/builtin/builtin.go)
and exercise a complete turn in every supported scope. Keep the agent’s
native protocol and commands in its own package.

## Decide the contract first

Before writing code, answer these questions:

| Decision | Choices and consequence |
| --- | --- |
| Execution scope | `host` enables loose chats; `project` enables project chats and requires a profile |
| Runtime | Local CLI providers need command execution and usually a profile; a host-only remote API may omit the profile |
| Authentication | Reuse `managed-code`, `managed-device`, `managed-api-key`, `external`, or `none`; a new flow requires a deliberate shared-contract and UI change |
| Access gate | Only observable managed or no-auth modules can satisfy onboarding |
| Sessions | Declare resume only when the adapter can reliably resume; fork also requires resume |
| Skills | Choose `none`, `slash-command`, `dollar-mention`, or `instructions` to match what the runtime actually accepts |
| Modes | The shared saved-mode contract currently supports `default` and `plan`; a different native mode needs a coordinated backend/settings/frontend contract change |
| Extra tools | Declare Browser or scheduled tools only when shared preparation installs their assets and the adapter supplies required native wiring/runtime environment |
| Response streaming | Declare `StreamingBlocks` to reveal completed formatted Markdown blocks; leave the feature unset or choose `StreamingTokens` for the plain-text token fallback |
| Persistence | Identify the smallest provider-owned directories that must survive container replacement |

Choose one stable ID matching `[a-z][a-z0-9-]*`. Provider IDs appear in chats,
sessions, skills, settings, routes, and capability results, so changing one is
a data migration, not a cosmetic rename. A built-in may add a named
`harness.ProviderID` constant in
[`provider.go`](../../../backend/internal/modules/harness/provider.go), but the catalog—not the
constant—registers it.

## Prefer the adapter contract

A new harness should implement the harness adapter
([`service/adapter`](../../../backend/internal/modules/harness/service/adapter/README.md))
and register `runner.NewFactory(Adapter{}, host)` as its `NewFactory`, as
every built-in harness does. The bridge in
[`integration/runner`](../../../backend/internal/modules/harness/integration/runner/bridge.go)
then derives the descriptor and profile from the manifest and supplies the
provider, its `Run`, and the sign-in binding. It runs external, pasted-code,
device-code, and api-key sign-in, or none, with a file-based login in files
or a folder, copied into projects before each run and, when runs refresh it,
back after each one; an api-key method's keys, one or several named, reach
each run in their variables. A pasted-code or device-code login kept in files
may keep saved accounts: the adapter implements `AccountKeeper`, and the bridge runs each account in its
own isolated home, checks permissions before and after preparation, leases
the login, and offers a refreshed login back to its account. With
`Platform.Quota`, the adapter's `QuotaReader` reads each login's plan
limits. The manifest's `Compaction` section declares the harness's
compaction rules (start from `compaction.DefaultRules`), the most its CLI
takes in one message, and what the CLI lets Remote set about its own
compaction; `Launch` passes `Run.Compaction`'s auto rules to the CLI. Its
`Skills` section lists the folders the CLI reads skills from, as the CLI's
documentation gives them, and the adapter writes the selected skills
(`Run.Message.Skills`) into the message the way the CLI invokes them. Saved
accounts of a login kept in a folder, and a key form other than one secret
field, are not run yet. The rest of this page covers the decisions every
harness makes.

[`kimi/`](../../../backend/internal/modules/harness/integration/kimi/) shows
the adapter's harder parts: a device-code login kept in a folder that runs
refresh, a prompt too large for one argument (`LaunchSpec.Program`), failures
classified from stderr, and a context export that holds a JSON-RPC
conversation with its CLI (`adapter.Pusher`) and reads a local server the CLI
starts (`Machine.Fetch`).
[`claude/`](../../../backend/internal/modules/harness/integration/claude/)
shows saved accounts (`AccountKeeper`), a login file kept beside the CLI
home (`Home.Beside`), plan limits read over a two-way exchange, forks at a
completed turn (`ForkAtCheckpoint`, with `Failure.Run` telling the
checkpoint the run named from another), and a compaction run through the
`Machine` with instructions in a private file (`Machine.WriteFile`).

## Create the provider package

Use the existing packages under
[`backend/internal/modules/harness/integration`](../../../backend/internal/modules/harness/integration) as examples. A
typical integration looks like:

```text
backend/internal/modules/harness/integration/acme/
├── factory.go              complete module declaration and construction
├── provider.go             Provider implementation and dependencies
├── command.go              provider-native launch arguments and environment
├── parser.go               run output to normalized agent events
├── capabilities.go         live discovery plus conservative fallback
├── capability_parser.go    provider-native model/control parsing
├── auth.go                 optional managed auth adapter
├── profile.go              optional host/project provisioning policy
└── assets/                 optional instructions or MCP templates
```

Files are responsibilities, not a mandatory template. Keep a protocol split
into more files when useful, and omit auth/profile files when the declared
contract does not need them. Do not move provider-native JSON, flags, fallback
catalogs, credential formats, or session extraction into shared services.

## Implement runtime and discovery

Implement `harness.Provider`:

1. `ID` returns the exact stable ID declared by the factory.
2. `Capabilities` probes the selected host or project execution environment,
   parses provider-native output, and returns normalized models, per-model
   controls, modes, defaults, warnings, and availability. Warning and
   unavailability text is user-facing: keep it concise and do not copy raw CLI
   output or credentials into it.
3. `Run` translates `harness.RunRequest` into the native CLI/protocol, honors
   context cancellation, and emits normalized `harness.Event` values.

The bridge supplies `Run`: it grants access and reserves the account,
prepares the host or project target in the account's isolated home when the
run uses one, calls the adapter's `Preparer` and `Launch`, checks access
again (preparation can take long), verifies a resume that must stay in the
account's isolated home against the adapter's `SessionFiles`, runs the CLI
through a `Session` driven by the adapter's `Protocol`, and copies a
refreshed login back. The adapter supplies only what is native to the CLI:
its arguments, how its output becomes events, and how its failures map to
shared errors such as `ErrSessionNotFound` or `ErrContextLimit`. See the
Codex adapter for a two-way protocol, and Claude's for a one-way stream.

Use the injected `harness.ProjectPreparer` rather than importing project-service
models or copying the start/provision/secret sequence. The generic module
factory constructs it; declare only genuine differences with
`module.WithProjectPreparation`. Its callback dependencies do not expose the
project resolver or the full container-provisioning port set. Use
`runtime.BuildContainerCommand` for the common `lxc exec` envelope. Keep host
commands, provider-native arguments, prompt transport, run protocol, and both
command and capability parsers provider-local. See
[Runtime and event parsing](02-runtime-and-event-parsing.md) and
[Capabilities, cache, and refresh](03-capabilities-cache-and-refresh.md) for
the required normalization and failure behavior.

Add the compile-time assertion near the factory:

```go
var _ harness.Provider = (*Provider)(nil)
```

## Declare provisioning policy

A project-scoped module must expose a complete `Profile()`. A host-scoped local
CLI also needs one so the updater can converge the host binary. Declare:

- display name, binary, exact semver pin, and provider-specific version args;
- install mode and exact npm package or pinned installation script;
- positive install and concurrent-install wait timeouts plus verification policy;
- project image label when project scope is enabled;
- credentials to synchronize, durable state mounts, shared instructions,
  non-secret runtime assets, workspace skill links, and Browser MCP
  templates as needed.

Add the version to
[`provisioning/versions.env`](../../../backend/internal/modules/harness/service/provisioning/versions.env)
and read it through `provisioning.MustCLIVersion`; use `MustPin` for associated
checksums. Do not duplicate literal pins in provider code, tests, or docs.

Persistent-state device names, host directories, and container paths must be
unique; container paths must not overlap another provider's mount. Never put
mutable provider state in the replaceable container root when it must survive
an upgrade. See [Provisioning and updates](05-provisioning-and-updates.md).

## Put configuration in the owning layer

Only [`core/config`](../../../backend/internal/core/config) reads the
environment; the one agent setting it reads is the capability-probe deadline
(`AGENT_CAPABILITY_TIMEOUT`). Fixed cross-provider policy, such as the host CLI
version-probe deadline, the healthy, degraded, and transient capability-cache
TTLs, and the post-run credential-sync timeout, is constants in the harness
feature's [`constants.go`](../../../backend/internal/modules/harness/constants.go).
The wiring injects both as service-owned option values; provider packages never
read the environment.

Keep provider-specific policy in the provider package:

- binary, package, version arguments, install mechanism, install/wait limits,
  credentials, mounts, instructions, runtime assets, and Browser templates belong in
  `Profile()`;
- login timing and API-key creation URLs belong in the provider's auth
  configuration because upstream protocols differ;
- CLI arguments, probe commands, parser limits, fallbacks, and protocol
  backstops stay beside the adapter that understands them.

Do not add a global config field merely because a value is a duration. Add one
only when the policy applies across providers and the application operator—not
the upstream CLI—owns it.

## Build the provider-owned factory

`factory.go` joins the declarations and constructors. This managed-device
example is illustrative:

```go
const providerID harness.ProviderID = "acme"

func NewFactory() (module.Factory, error) {
    profile := Profile()
    return module.NewFactory(module.Descriptor{
        ID:                  providerID,
        Label:               "Acme",
        ExecutionScopes:     []module.ExecutionScope{module.ScopeHost, module.ScopeProject},
        Auth:                module.AuthManagedDevice,
        AuthInstructions:    "Sign in with the displayed Acme device code.",
        SatisfiesAccessGate: true,
        Features: module.Features{
            Sessions:       module.SessionSupport{Resume: true},
            Skills:         module.SkillsInstructions,
            ApplicationTools: true,
        },
    }, &profile, func(
        deps module.Dependencies,
        validatedProfile *provisioning.Profile,
    ) (module.Components, error) {
        binding := harnessauth.NewDeviceBinding(providerID, NewAuth())
        return module.Components{
            Provider: newProvider(
                deps.ProjectPreparer,
                deps.CredentialCollector,
                *validatedProfile,
                deps.CredentialSyncTimeout,
            ),
            Auth: &binding,
        }, nil
    }, module.WithProjectPreparation(module.ProjectPreparationPolicy{
        SkillLinksRequired: true,
    }))
}

var _ module.FactoryBuilder = NewFactory
```

Declare only the preparation differences the adapter needs:

| `ProjectPreparationPolicy` field | Effect |
| --- | --- |
| `CLIErrorOperation` | Replaces the shared provider-derived prefix when CLI readiness fails. |
| `CredentialErrorOperation` | Replaces the shared prefix for credential precheck or seeding failures. |
| `BeforeCredentials` | Receives an isolated profile clone immediately before generic credential seeding; it runs only when the profile has credential policy. |
| `SkillLinksRequired` | Makes workspace compatibility-link failure fatal instead of best effort. |

With no option, a project-scoped module still receives the common default
preparer: project reconciliation, CLI readiness, profile credentials,
instructions, best-effort skill links, requested schedule tooling,
`boot.autostart`, and best-effort secret loading.

Construct provider and auth state inside the callback. Do not capture a mutable
auth service outside it or return an auth binding whose ID/flow differs from
the descriptor. `AuthNone` returns a nil binding; external auth uses an
external binding with instructions but cannot be an access-gate provider. See
[Authentication and access](04-authentication-and-access.md).

`Catalog.Build` receives application-facing `module.BuildDependencies` with the
project resolver, full container ports, and credential-sync timeout. The module
factory uses them to construct project preparation, then exposes only
`module.Dependencies{ProjectPreparer, CredentialCollector,
CredentialSyncTimeout}` to this callback. That projection withholds the
project resolver and full container ports. Adapters are expected to use the
shared preparer; direct project-service imports or copied preparation
orchestration violate the integration contract.

The callback receives a defensive copy of the exact profile already validated
by the factory and catalog. The factory-owned preparer retains a separate deep
clone of the same profile. Pass the callback snapshot only to provider-native
or post-run behavior that needs it; do not call `Profile()` again in
`newProvider`. A host-only integration that deliberately has no profile
receives `nil`, has no project preparer, and must not dereference the profile.

Retain `CredentialCollector`, the profile, and the sync timeout only when the
provider pulls refreshed credentials after a successful project run. Otherwise
the provider constructor should take only the preparer and its native execution
settings, such as the validated CLI binary. A provider callback never receives
the credential push port; pre-run seeding belongs to shared preparation.

Factory validation rejects project-preparation policy on a host-only module,
and credential hooks or credential-error overrides when the profile has no credential policy. A nil
factory option is also invalid.

If the new module should be the default, remove the current default declaration
before setting `Default: true`; the catalog rejects multiple defaults. Confirm
the module supports `host`, because defaults must be usable for loose chats.

## Register it

Add the package folder and its factory constructor to the ordered list in
[`builtin.CLIs`](../../../backend/internal/modules/harness/integration/builtin/builtin.go):

```go
return []CLI{
    {Package: "claude", NewFactory: claude.NewFactory},
    // ...
    {Package: "antigravity", NewFactory: antigravity.NewFactory},
    {Package: "acme", NewFactory: acme.NewFactory},
}
```

The [conformance suite](../../../backend/internal/modules/harness/tests/conformance_test.go)
runs every CLI in that list, and fails while a CLI package with a `factory.go`
is missing from it.

The selected position controls presentation and fallback-default order. Do not
add a package `init`, a global mutable registry, a hard-coded auth card, a
separate host installer entry, or a separate base-image entry. Catalog
descriptors and profile projections drive those generic paths.

The frontend accepts provider IDs as strings and renders the existing auth
modes, models, controls, and feature metadata from shared contracts. Ordinary
provider registration uses these generic surfaces. Add provider-specific
frontend code when a new contract or product surface requires it. New
providers use the shared provider-keyed session map. Do not add another legacy
`...SessionID` field.

## Test the complete module

Every CLI first passes the conformance suite in
[`internal/modules/harness/tests/conformance_test.go`](../../../backend/internal/modules/harness/tests/conformance_test.go),
which runs all of them through the same contract: descriptor and profile
rules, host paths that follow the host environment, a provider built from its
factory, history input, compaction, a fallback catalog when the CLI is
missing, refusing a host or project run before anything starts when the caller
may not use the account, reporting a missing CLI, and stopping when the request
is cancelled. A check a CLI cannot meet yet goes in `knownDivergences` with the
reason; never weaken the check. The suite fails when a listed divergence no
longer applies, so remove the entry when you fix it.

Then add focused tests for every provider-owned boundary. They live in
`internal/modules/harness/tests/` with the suite, test the provider through
its exported API, and carry its name: `tests/<provider>_*_test.go`, with
`Test<Provider>…` tests and `<provider>…` helpers.


- command arguments, environment, cancellation, resume, and session behavior;
- factory wiring for the provider's project-preparation options;
- run and capability parser fixtures, including malformed and partial output;
- live, fallback, warning, and unavailable capability results;
- authentication status and lifecycle when auth is managed;
- exact profile pin, version arguments, install policy, persistent state, and
  assets;
- factory identity, scope, auth flow, features, and fresh component builds;
- configuration catalog order, default, project profiles, and host profiles.

Extend the `execution_*` tests for changes to common project lifecycle,
ordering, error, or best-effort semantics, and the `runtime_*` tests for
changes to common container-command and environment precedence. Keep native
arguments and protocol assertions in the provider's own test files.

Extend transport/frontend tests only when the shared contract changes. Add an
infrastructure or release-classifier regression whenever a new profile path,
install mechanism, asset location, or update-sensitive file convention is
introduced.

Run the repository checks from its root:

```bash
cd backend
go build ./...
go test ./...
go vet ./...

cd ../frontend
npm test
npm run build

cd ..
for test_script in infra/tests/*-test.sh; do
    bash "$test_script"
done
bash .github/scripts/classify-release-test.sh
git diff --check
```

Use targeted `go test -race` coverage for the new provider and any concurrent
catalog, auth, prompt, or provisioning service it changes.

## Document and release it

Update this guide when the shared contract changes. For a normal new provider,
also update the user-facing agent controls/auth instructions, relevant
workspace architecture pages, API documentation if the surface changed,
operations, known limitations, and the threat model when credentials or
network powers change.

When a local/project provider adds a preinstalled CLI or durable provider home,
also update the embedded
[`provisioning/assets/AGENTS.md`](../../../backend/internal/modules/harness/service/provisioning/assets/AGENTS.md)
workspace instructions. That template currently enumerates the installed CLIs,
provider-home paths, and durable-mount count; those human-facing details are not
generated from the module catalog.

A new module, provisioning profile, CLI pin, durable mount, host installation,
or base-image dependency requires a minor or major release and the full
infrastructure updater. An application-only deploy does not converge host CLIs,
rebuild the base image, or replace existing project containers. Validate that
full path in QA before publishing the release. See
[Deployment and operations](../../04-operations/09-deployment-and-operations.md#update-flow).

## Completion checklist

- The provider owns its factory, runtime translation, parsers, auth adapter,
  capability discovery, and provisioning policy.
- `builtin.CLIs` is the only registration edit, and the conformance suite
  passes without a new `knownDivergences` entry.
- Factory and catalog validation pass without weakening an invariant.
- Host/project scopes and all feature declarations match demonstrated behavior.
- Generic APIs and frontend surfaces show the provider without a special-case
  list.
- State survives the replacement boundary declared by the profile.
- Embedded workspace instructions reflect any new preinstalled CLI, provider
  home, or durable mount.
- Backend, frontend, race, infrastructure, and release tests pass.
- Documentation, security implications, release classification, and the full
  update path are covered.
