# Adding an agent

This page is a checklist for adding a new agent CLI to Remote, based on how DeepSeek Harness is wired today.

[`deepseek/`](../../../backend/internal/modules/harness/integration/deepseek/) is the smallest complete integration: three files, project chats only, and an API key. Copy its shape. For harder cases, read [`kimi/`](../../../backend/internal/modules/harness/integration/kimi/) (device-code sign-in, a login kept in a folder), [`claude/`](../../../backend/internal/modules/harness/integration/claude/) (saved accounts, plan limits), or [`codex/`](../../../backend/internal/modules/harness/integration/codex/) (a two-way JSON-RPC protocol).

**Only adding a model vendor?** If the vendor has an Anthropic-compatible or OpenAI Responses endpoint, you may not need a new package. Add a `Vendor` to the catalog in [`vendors/`](../../../backend/internal/modules/harness/integration/vendors/), and Remote builds the matching "(Claude)" or "(Codex)" harness.

The paths below are relative to [`backend/internal/modules/harness/`](../../../backend/internal/modules/harness/), and the example agent is `acme`.

## 1. Decide the contract

- **ID**: lowercase letters, digits, and dashes. Chats and settings store it, so changing it later needs a data migration. Add it as a `ProviderID` constant in [`service/constants.go`](../../../backend/internal/modules/harness/service/constants.go), like `ProviderDeepSeek`.
- **Scopes**: `adapter.ScopeHost` runs the CLI on the server for chats outside a project. `adapter.ScopeProject` runs it in the project's container. DeepSeek is project-only.
- **Sign-in**: one of `AuthPastedCode`, `AuthDeviceCode`, `AuthAPIKey`, `AuthImported`, or `AuthExternal`.
- **Features**: declare only what the CLI really does, such as session resume or plan mode. Validation fails when the declared features and the implemented interfaces disagree.

## 2. Pin the CLI

Add a line such as `ACME_CLI_VERSION=1.2.3` to [`service/provisioning/versions.env`](../../../backend/internal/modules/harness/service/provisioning/versions.env). Read it in the manifest with `provisioning.MustCLIVersion("ACME_CLI_VERSION")`. Do not repeat the version anywhere else.

Turn off the CLI's self-update for every command Remote launches, for example with an environment variable in `Credentials.Env` or a flag on the command. Otherwise a login, model discovery or a turn can move the CLI off its pinned version. The [OpenCode adapter](../../../backend/internal/modules/harness/integration/opencode/adapter.go) sets `OPENCODE_DISABLE_AUTOUPDATE=1`.

## 3. Write the adapter

Create `integration/acme/` with these files:

- `manifest.go`: `Manifest()` returns the ID, label, scopes, `Install` (binary, npm package, pinned version), `Features`, `Auth`, `Home` (the CLI's home folder and its variable), and `PersistentState` (folders that must survive container replacement, such as `/root/.dsh`). DeepSeek keeps this in `adapter.go`, but a separate file, as in `kimi/`, lets the release check see install changes.
- `adapter.go`: an empty `Adapter` struct and the other required methods:
  - `Launch()`: the arguments, extra variables, and temporary files for one turn.
  - `NewProtocol()`: a fresh protocol value for each run.
  - `ClassifyFailure()`: map CLI errors to shared ones, such as `service.ErrSessionNotFound` or `adapter.ErrNotSignedIn`.
  - `Capabilities()`: models, efforts, and modes. When discovery fails, return a fallback list together with the error.
  - For an API key, also `ValidateKeyFormat()` and `ValidateKey()`.
- `protocol.go`: `Start()` runs once after the process starts. DeepSeek writes the prompt to stdin there. `Decode()` turns each output line into events. `Send()` handles input during a turn, or returns `adapter.ErrInputUnsupported`. End each turn with an `EventTurnCompleted` or `EventFailed` event. A process that exits mid-turn fails the run.
- `factory.go`:

  ```go
  // NewFactory registers Acme through the shared CLI runner.
  func NewFactory(host service.HostEnvironment) (module.Factory, error) {
      return runner.NewFactory(Adapter{}, host)
  }
  ```

Keep everything CLI-specific here. Import only the harness's own packages and core, and read no environment variables. Values come in through `NewFactory(host)`.

## 4. Register it

Add the package to `CLIs()` in [`integration/builtin/builtin.go`](../../../backend/internal/modules/harness/integration/builtin/builtin.go), at the position you want in the agent picker:

```go
{Package: "acme", NewFactory: acme.NewFactory},
```

Nothing else registers it. The server, base image, host installer, and sign-in settings all read this catalog.

## 5. Add tests

Tests live in [`tests/`](../../../backend/internal/modules/harness/tests/), in package `tests`, and use only exported APIs. Name the file and tests after your package, such as `acme_test.go` with `TestAcme…` tests. Use [`deepseek_test.go`](../../../backend/internal/modules/harness/tests/deepseek_test.go) as the model:

- **Manifest and launch**: check the manifest, call `Launch`, check the arguments, and call `spec.Validate(manifest, run)`.
- **Protocol**: feed sample output lines to `Decode` and check the events. Call `Validate()` on each event. Cover a completed turn, a failure, and a sign-in error.
- **Failures**: call `ClassifyFailure` with the stderr of a missing session or a missing login.
- **Catalog order**: add your ID to the expected list in [`builtin_test.go`](../../../backend/internal/modules/harness/tests/builtin_test.go). If the agent supports host chats, add it to the host profile list there too.

The [conformance suite](../../../backend/internal/modules/harness/tests/conformance_test.go) then runs your agent automatically. It checks the manifest and profile, history, compaction, the fallback list, access refusal, a missing CLI, and cancellation. Fix the adapter rather than adding it to `knownDivergences`.

Capture fixtures from the pinned CLI with `HOME` set to an empty folder.

From `backend/`, run:

```sh
go test ./internal/modules/harness/...
go -C ../.development/guardrails/backend/architecture run .
go build ./... && go test ./...
```

## 6. Finish

- **Icon** (optional): add the logo to `frontend/src/core/ui/providers/` and map it in [`ProviderIcon.tsx`](../../../frontend/src/core/ui/ProviderIcon.tsx). Without one, the picker shows a generic icon.
- **Docs**: add a row to [Agent integrations](README.md#current-integrations), the [integration README](../../../backend/internal/modules/harness/integration/README.md), and the [harness README](../../../backend/internal/modules/harness/README.md). Mention the agent in [Agents and accounts](../../02-user-guide/03-agents-and-accounts.md).
- **Release**: a new CLI changes the host install and the base image. The [release check](../../../.github/scripts/classify-release.sh) protects `versions.env`, `factory*.go`, `manifest*.go`, and similar files, so the change ships in a minor or major release, not a patch. Test it with the full updater on a QA server. See [QA workflows](../../../.development/qa/README.md#test-a-new-update).
