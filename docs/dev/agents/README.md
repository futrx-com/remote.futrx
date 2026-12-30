# Agent integrations

See [Use a CLI subscription from a backend](cli-api.md) for installed applications and project dev servers.

This page explains how Remote installs, signs in to, and runs agent CLIs such as Claude Code and Codex, and where each part lives.

An agent integration, or harness, connects Remote to one agent CLI. All of them live in the [harness module](../../../backend/internal/modules/harness/README.md). The rest of Remote sees one shared contract: a run request goes in, and chat events come out.

## How one is registered

1. Each CLI has a package in [`harness/integration/<name>/`](../../../backend/internal/modules/harness/integration/) with an `Adapter` type.
2. Its `factory.go` returns `runner.NewFactory(Adapter{}, host)`. The [runner bridge](../../../backend/internal/modules/harness/integration/runner/bridge.go) turns the adapter into a registered factory.
3. `CLIs()` in [`builtin/builtin.go`](../../../backend/internal/modules/harness/integration/builtin/builtin.go) lists every factory. Its order is the agent picker's order.
4. `cmd/remote` and the CLI install tools call `builtin.NewCatalog` at startup.

Nothing loads at runtime. A package missing from `CLIs()` does nothing, and the tests fail until you add it.

## The main pieces

The adapter describes the CLI and translates between it and Remote. The platform does the rest. The [adapter README](../../../backend/internal/modules/harness/service/adapter/README.md) has the details.

| Piece | The adapter supplies | The platform runs it in |
| --- | --- | --- |
| Manifest | `Manifest()`: ID, label, scopes (host or project chats), install spec, features, sign-in methods, and folders | The runner bridge, which builds the provisioning profile from it |
| Capabilities | `Capabilities()`: models, efforts, and modes, with a fallback list | `service/capability`, which caches them |
| Runtime | `Launch()` for arguments, variables, and files; `NewProtocol()` to turn output lines into events; `ClassifyFailure()` to map CLI errors | `integration/runner` |
| Sign-in | Pasted code, device code, API key, imported login, or external; optional `AccountKeeper` for saved accounts | `service/auth` and `service/accountaccess` |
| Provisioning | `Install`, pinned in [`versions.env`](../../../backend/internal/modules/harness/service/provisioning/versions.env), plus `Home` and `PersistentState` | `service/provisioning`, `service/hostcli` on the host, and the [container module](../../../backend/internal/modules/container/README.md) in projects |
| Handoff | Compaction rules, and an optional `ContextExporter` | `service/compaction`, when a chat changes agent |

## How a turn runs

1. The [run module](../../../backend/internal/modules/run/README.md) looks up the chat's provider in the catalog.
2. The bridge checks that the caller may use the login and prepares its home. In a project, it starts the container, installs the CLI if needed, and copies in the credentials.
3. It calls `Launch` and starts the CLI, through `lxc exec` in a project.
4. The `Protocol` turns output lines into events, which the run module stores and streams.
5. The bridge copies a refreshed login back.

## Current integrations

| Package | Agent | Notes |
| --- | --- | --- |
| [`claude`](../../../backend/internal/modules/harness/integration/claude/) | Claude Code | stream-json; pasted-code sign-in, saved accounts, plan usage |
| [`codex`](../../../backend/internal/modules/harness/integration/codex/) | Codex | app-server JSON-RPC; device-code sign-in, saved accounts, plan usage; the default |
| [`kimi`](../../../backend/internal/modules/harness/integration/kimi/) | Kimi Code | print mode; device-code sign-in kept in a folder |
| [`opencode`](../../../backend/internal/modules/harness/integration/opencode/) | OpenCode | ACP; an imported provider login per account |
| [`deepseek`](../../../backend/internal/modules/harness/integration/deepseek/) | DeepSeek Harness (`dsh`) | headless JSON; project chats only; API key |
| [`pi`](../../../backend/internal/modules/harness/integration/pi/) | Pi | JSONL RPC; an imported provider login per account |
| [`antigravity`](../../../backend/internal/modules/harness/integration/antigravity/) | Antigravity (`agy`) | stream-json; Google sign-in, its own `HOME` per account |
| [`withclaude`](../../../backend/internal/modules/harness/integration/withclaude/) | Claude Code with another vendor's models, such as "MiniMax (Claude)" | One harness per vendor; API key; project chats only |
| [`withcodex`](../../../backend/internal/modules/harness/integration/withcodex/) | Codex with another vendor's models, such as "DeepSeek (Codex)" | One harness per vendor; API key; project chats only |

[`vendors/`](../../../backend/internal/modules/harness/integration/vendors/) lists the vendors for the last two. The [integration README](../../../backend/internal/modules/harness/integration/README.md) compares every harness in detail.

To add one, follow [Adding an agent](01-adding-an-agent.md).
