# Agent integration developer guide

Use an **agent integration** to run a new agent inside Remote. A harness
is the software that manages a model's tools, sessions and turns. Claude
Code, Codex, Kimi and Antigravity are examples. A project can use more
than one of them against the same files.

Choose the smallest change that fits your task.

| I want to… | Start here |
| --- | --- |
| Give the team a panel, a service, or a new tool for agents | [Create an app](../installable-applications/README.md) |
| Use a different model with Claude Code or Codex | Check the [vendor catalog](../../../backend/internal/modules/harness/integration/vendors/) and [authentication flow](04-authentication-and-access.md) |
| Connect a new agent runtime | Follow [Adding an agent](07-adding-an-agent.md) |
| Diagnose an empty model picker | Check [capability discovery](03-capabilities-cache-and-refresh.md) in the affected project |
| Trace a prompt that stalled | Follow [run events](02-runtime-and-event-parsing.md) from the browser to the agent and back |

Remote compiles each native integration into the server. Register the factory
in [`builtin.CLIs`](../../../backend/internal/modules/harness/integration/builtin/builtin.go).
Adding a directory alone leaves the integration unavailable.

## Mental model

Follow a request from the catalog to one running process using these terms.

| Term | Meaning |
| --- | --- |
| Provider | The runtime adapter that translates a neutral run into one provider's CLI or protocol and emits neutral events |
| Module | The complete integration: descriptor, preparation policy, provider factory, authentication binding, features, and optional provisioning profile |
| Factory | A generic validated module that owns shared preparation construction and invokes a provider-owned callback with narrowed dependencies |
| Catalog | The validated, ordered collection of module factories used by every agent subsystem |
| Runtime | The live provider/auth registries plus catalog policy, exposed as one consistent object |
| Profile | Declarative CLI installation, persistent-state, credential, instruction, skill, and Browser MCP policy |
| Project preparer | Factory-owned shared service that starts a project and applies profile-driven run prerequisites under the provider's declared policy |

```mermaid
flowchart TD
    Factories["Provider-owned NewFactory constructors"] --> Config["Explicit CLI registration"]
    Config --> Validation["Factory and catalog validation"]
    Validation --> Build["Catalog.Build application dependencies"]
    Build -->|project-scoped modules| Preparation["Factory-owned project preparation"]
    Build --> Runtime["Single agent Runtime"]
    Validation --> ProjectProfiles["Project provisioning profiles"]
    Validation --> HostProfiles["Host CLI profiles"]
    Runtime --> Discovery["Capability discovery"]
    Runtime --> API["Authentication API, WebSocket, and UI"]
    Runtime --> Runs["Prompt execution and normalized events"]
    Runs --> Preparation
    Preparation --> NativeCommand["Provider-native launch and protocol"]
    ProjectProfiles --> Containers["Base image, launch, repair, and durable mounts"]
    HostProfiles --> Host["Host CLI convergence"]
```

The catalog holds the validated definitions. At startup, `module.Runtime`
exposes the provider and sign-in registries built from those definitions.

Start in [the harness module](../../../backend/internal/modules/harness/README.md).
The `service/` packages define the common contracts. The `integration/`
packages translate each CLI’s protocol and implement sign-in and model
discovery. The shared runner handles process and container access.
`internal/core/config` reads environment settings at startup and
[`constants.go`](../../../backend/internal/modules/harness/constants.go)
defines fixed limits.

## Registration and parsing are separate paths

Registration happens once when a process builds the explicit module catalog.
Parsing happens later inside the selected provider adapter, and there are two
independent parser families:

| Path | Provider-native input | Normalized output | Consumer |
| --- | --- | --- | --- |
| Agent run | JSONL, JSON-RPC notifications, or raw stdout | `harness.Event` | Prompt service, chat store, WebSocket clients |
| Capability discovery | Model/help/config output from the installed CLI | `harness.Capabilities` | Capability cache, API, composer controls |

A provider may use the shared line-process runner, own a JSON-RPC loop, or
stream raw chunks. It must still emit the same provider-neutral contracts.
Capability parsing never parses a live chat turn, and runtime event parsing
never owns the model catalog.

## Documents

| Document | Explains |
| --- | --- |
| [Module contract and registration](01-module-contract-and-registration.md) | Factory ownership, validation, catalog construction, startup wiring, and catalog consumers |
| [Runtime and event parsing](02-runtime-and-event-parsing.md) | Neutral run requests, CLI execution, provider-local parsers, normalized events, cancellation, and sessions |
| [Capabilities, cache, and refresh](03-capabilities-cache-and-refresh.md) | Host/project discovery, provider probes, normalization, timeout, fallback behavior, cache keys, and invalidation |
| [Authentication and access](04-authentication-and-access.md) | Auth modes and bindings, onboarding gate policy, credentials, API routes, WebSockets, and generic frontend rendering |
| [Provisioning and updates](05-provisioning-and-updates.md) | Profiles, host installation, base images, runtime repair, persistent state, and release paths |
| [Features and platform consumers](06-features-and-platform-consumers.md) | Current feature inventory, consumers, cross-layer extension workflow, and a worked general-command design |
| [Adding an agent](07-adding-an-agent.md) | End-to-end implementation checklist, example factory, required tests, documentation, and release validation |
| [Codex App Server architecture](08-codex-app-server-architecture.md) | Production JSON-RPC lifecycle, interaction round trips, native event persistence, cancellation, subagent reporting, and capability discovery |
| [Historical Codex compatibility audit](issues/codex-app-server-compatibility.md) | Original findings and regression checks, with links to the current implementation |

## Core invariants

- A provider ID is stable, lowercase, and unique across the catalog.
- Registration order is intentional and is preserved in runtime,
  authentication, provisioning, and capability views.
- A project-scoped module has a complete provisioning profile. A host-only
  remote integration may omit one.
- A factory builds fresh runtime and authentication state; it does not retain a
  mutable singleton between catalog builds.
- Authentication mode, binding flow, runtime identity, and profile identity
  agree with the descriptor.
- Feature declarations are promises to shared services and the frontend, not
  decorative metadata.
- Providers own policy and translation; generic services own orchestration and
  host/container mechanisms.
- Factory dependencies give project providers only the shared
  `ProjectPreparer`, optional post-run `CredentialCollector`, and global sync
  timeout; they do not expose the project resolver or full container ports.
  Provider adapters use that preparer rather than importing project services
  or copying lifecycle/provisioning sequences into command files.

Invalid modules fail during catalog construction or application startup rather
than appearing partially in the UI.

## Related architecture

This developer guide focuses on extension mechanics. For the surrounding
system behavior, read:

- [Chat and agents](../../02-workspaces/04-chat-and-agents.md) for the complete
  prompt and capability flow.
- [Authentication, users, and access](../../02-workspaces/02-auth-users-and-access.md)
  for application and provider access gates.
- [Projects and containers](../../02-workspaces/03-projects-and-containers.md)
  for workspace lifecycle and durable state.
- [API and realtime transport](../../03-platform/08-api-and-realtime.md) for
  agent HTTP and WebSocket surfaces.
- [Deployment and operations](../../04-operations/09-deployment-and-operations.md)
  for host convergence, base images, capability timeout, and update paths.
- [Threat model](../../threat-model.md) and
  [known limitations](../../known-limitations.md) before adding credentials,
  unattended powers, or new network behavior.
