# Capabilities, cache, and refresh

Remote does not keep a compiled frontend list of provider models. The backend
asks each registered provider adapter for its current catalog, whether that is
discovered from an installed CLI/account or declared by the provider adapter,
normalizes those answers, and exposes one catalog to every client.

The main contracts are:

- [`harness.CapabilityProvider`](../../../backend/internal/modules/harness/service/provider.go) and the
  normalized models in
  [`capability_model.go`](../../../backend/internal/modules/harness/service/capability_model.go);
- the host/container command boundary in
  [`internal/modules/harness/integration/runtime/capability_command.go`](../../../backend/internal/modules/harness/integration/runtime/capability_command.go);
- aggregation, authorization, deadlines, and descriptor decoration in
  [`harness/service/capability/service.go`](../../../backend/internal/modules/harness/service/capability/service.go);
- completed-result caching in
  [`cache.go`](../../../backend/internal/modules/harness/service/capability/cache.go) and
  in-flight request coalescing in
  [`flight.go`](../../../backend/internal/modules/harness/service/capability/flight.go).

## Request and discovery flow

```mermaid
sequenceDiagram
    participant UI as Composer
    participant API as GET /api/agent-capabilities
    participant Catalog as capability.Service
    participant Cache as Process-local cache / flights
    participant Provider as Registered provider adapters
    participant CLI as Host or project CLIs

    UI->>API: projectId? and refresh=1?
    API->>Catalog: List(scope, session, refresh)
    Catalog->>Catalog: Resolve and authorize project scope
    Catalog->>Cache: Read host/project entry unless refresh
    alt Fresh entry without pending providers
        Cache-->>Catalog: Defensive copy
    else Miss, expiry, refresh, or pending providers
        Catalog->>Cache: Start or join one scope flight
        par One goroutine per provider needing discovery
            Catalog->>Provider: Capabilities(ctx, containerName)
            Provider->>CLI: Provider-specific probes
            CLI-->>Provider: CLI output
            Provider-->>Catalog: Normalized capabilities or fallback
        end
        Catalog->>Catalog: Attach module metadata
        Catalog->>Cache: Store defensive copy
    end
    Catalog-->>UI: providers[] in registration order
```

The endpoint is `GET /api/agent-capabilities`:

- no `projectId` means host discovery for a loose chat;
- `projectId=<id>` loads that project, verifies the caller is an administrator
  or project member, and probes its current container;
- `refresh=1` bypasses a completed backend cache entry.

A project capability request does **not** start a stopped or missing container.
The adapters still run their `lxc exec` probes, which normally produce
fallback/degraded results. Those results are kept for only 30 seconds (see
below), so the catalog reads the CLIs again once the container runs.

Capability discovery deliberately bypasses `harness.ProjectPreparer` and
`runtime.BuildContainerCommand`: it does not reconcile lifecycle, provision
CLIs or credentials, publish workspace assets, or load project secrets.
Provider probes use
[`runtime.NewCapabilityCommand`](../../../backend/internal/modules/harness/integration/runtime/capability_command.go)
to run directly on the host or in the already-running selected container.

The cache key is `host` or
`project:<project-id>:<container-name>`. Providers that do not declare the
selected `host` or `project` execution scope are filtered before discovery.
The remaining providers are probed concurrently, while their results retain
the catalog's explicit registration order.

Provider probe failures do not fail the whole HTTP request. An adapter returns
the best conservative catalog it can, normally with `source: "fallback"` or a
short `warning`. The aggregator makes the registered provider ID and module
label authoritative, attaches descriptor metadata, changes missing sources to
`fallback`, and turns nil model/mode slices into JSON arrays. Top-level errors
are reserved for request failures such as a missing project or denied access.

A project normally reads its catalog in the container. Harnesses that use the
host login for discovery probe the host directly. Claude Code, Codex and Kimi
reserve the active managed login during discovery because the CLI can rotate
its credentials. The same reservation protects chats and quota checks.

If the login is busy, the provider returns `refreshPending: true` with a short
warning. Each managed provider keeps its most recent live catalog in memory
across projects. It reuses a copy only for the same saved account after an
access check. Otherwise it returns the adapter defaults. Both responses use
`source: "fallback"` so the composer preserves saved preferences.

## Provider-specific parsing

All command output is parsed inside the provider package. The shared catalog
never parses a provider protocol.

| Provider | Primary discovery | Fallback and partial behavior |
| --- | --- | --- |
| Claude | Runs local `/model` through the adapter's `Machine`, parses its available selection aliases, and resolves each alias to a versioned display label with up to four workers. It runs `/effort` in parallel. | `--help` can supply effort choices. Failure to read `/model` uses the conservative built-in selection catalog; unresolved aliases keep fallback labels and a warning. Fast mode is exposed only on eligible Auto/Opus choices. |
| Codex | Starts `codex app-server`, initializes the experimental API, reads every paginated `model/list` page, and requests `collaborationMode/list`. Model records retain per-model efforts, service tiers, and defaults. | `codex debug models` is the structured model fallback when app-server discovery fails. It cannot supply collaboration modes, so the result carries a warning. Total failure returns an Auto-only fallback. Capability probes explicitly clear `OPENAI_API_KEY`. |
| Claude Code or Codex with another vendor's models (`withclaude-*`, `withcodex-*`) | Returns the vendor's fixed model list from the catalog in [`vendors/`](../../../backend/internal/modules/harness/integration/vendors/) (for MiniMax: `MiniMax-M4`, `MiniMax-M3.1-Flash`, `MiniMax-M3`), the first as default, with Default/Plan modes and no efforts. It is project-scoped and performs no discovery probe. | Without a saved key the same list is returned as a fallback with a warning to add a key in Settings → Harnesses; chats do not list the harness until it has one. |
| Kimi | Reads `kimi provider list --json` through the adapter's `Machine`; the plain `provider list` supplies the configured default. Aliases and their overrides are normalized into model records. Only Default mode is offered: kimi refuses `--plan` with `--prompt`. | Failure of the JSON catalog returns an Auto-only fallback. Failure of only the plain command preserves models and adds a warning. |
| Antigravity | Parses `agy models` (1.5.29 prints `id<TAB>label` per model on stdout, and "Fetching available models..." on stderr: the ID is what `--model` takes, the label is shown; a line without a tab is both) and effort/mode choices from `agy --help`. | When the model command fails, the adapter returns fallback controls plus an `unavailableReason` pointing to sign-in in Remote's harness settings. |

Host probes execute the provider binary directly and inherit the backend
environment plus provider overrides; an adapter's probe runs through the
`Machine` the bridge gives it, with the sign-in method's variables removed or
set, in the server's own home. Project probes use `lxc exec --cwd
/workspace`, passing only explicitly declared environment overrides to that
invocation. See each provider's `capabilities.go` and `capability_parser.go`;
Claude also uses `model_catalog.go` and `effort_catalog.go`, while Codex uses
`capability_app_server.go` and `capability_debug.go`.

The normalized response carries:

- provider identity, label, source, warning, and optional unavailable reason;
- models with their own reasoning-effort and service-tier choices and defaults;
- provider-native modes;
- module metadata: default flag, execution scopes, authentication policy,
  session support, skill strategy, Browser tools, and scheduled tools.

`version` exists as an optional response field, but the current provider
capability adapters do not populate it. Installed-version enforcement belongs
to provisioning, not model discovery.

## One global capability deadline

`AGENT_CAPABILITY_TIMEOUT` is the only capability-discovery timeout policy. It
uses Go duration syntax, defaults to `30s`, and accepts `0` to disable the
catalog-level deadline. Invalid or negative values fall back to `30s`.
[`config.LoadServer`](../../../backend/internal/core/config/server.go) parses it
into `Server.AgentCapabilityTimeout`; service composition passes that value to
the capability catalog once, rather than reading a timeout from each provider
package.

The deadline applies independently to each provider's **complete** discovery
operation, not to each subprocess. Primary commands, pagination, alias
resolution, and fallbacks all share that provider's one context. Since
providers run concurrently, a slow provider does not consume another
provider's budget.

The per-profile `InstallTimeout` and `WaitTimeout`, provider login timeouts,
and normal agent-run lifecycle are separate policies. They must not be used as
capability deadlines.

An in-flight discovery leader uses a context detached from the first browser's
cancellation. A navigating browser may stop waiting, but the shared work
continues for other callers and can populate the cache. The per-provider
deadline remains the backstop. Disabling it with `0` therefore also removes
that backstop.

## Backend cache semantics

The authoritative cache is memory inside the backend process. It is not stored
in the database, on disk, or in Redis.

| Result for one scope | TTL |
| --- | ---: |
| Every provider is `live` and warning-free | 24 hours |
| Any provider is fallback or has a warning | 2 hours |
| A project whose container was not running before or after the probes, or a probe that ran out of time | 30 seconds |

The last row keeps an update from leaving fallback catalogs: while an update
replaces project containers, a request for a project whose container is down
reads nothing from its CLIs, and without it that fallback would be served for
the 2-hour degraded TTL. The capability service asks the container lifecycle
(LXD) for the state, not the saved project status, which another process may
be changing. A probe that runs out of time, as on a host still busy after a
deploy, is just as likely to succeed on the next read.

These TTL defaults live in `config.HarnessOptions` and are injected into the
capability service at startup. The shorter TTL applies to the **whole scope
catalog**, not only the degraded provider. Expiry is lazy: the next read
deletes the expired entry and starts discovery. Values are cloned on both
store and return so a consumer cannot mutate shared cache state.

Concurrent requests for the same scope share one discovery flight. Flights
are removed as soon as they complete; the completed cache then owns
freshness. A refresh does not start a competing second probe when a flight for
that scope is already running—it joins the existing flight, whose result
replaces the completed entry.

There is no cache-delete API. Restarting or deploying the backend clears all
entries because the cache is process-local.

## When the model picker refreshes

The composer asks for models when it opens on the host or in a project.
[The browser store](../../../frontend/src/core/state/memory/harnessCapabilityCatalogStore.ts)
keeps the old list on screen while the request runs. If two parts of the app
ask for the same catalog at once, they share the request. Reloading the page
clears the browser's copy. Cache expiry is handled by the server.

While any provider has `refreshPending`, the browser schedules one ordinary
read every 15 seconds per observed scope. The backend retries only pending
providers while the scope entry is fresh. Reusing the other results keeps
their original expiry. Recovery or closing the last observer stops the timer.

**Refresh models** sends `refresh=1` to replace the backend's cached answer.
Remote also requests a fresh catalog for open scopes when a managed provider's
sign-in status changes or a new login completes. A new URL, code, error, or
warning during sign-in leaves the model list alone.

Starting a project from the sidebar refreshes its catalog after the start
succeeds. Deleting a project clears its entry from the open page. Restarting
the backend clears its cache and the next request runs discovery again.

The following changes do not emit a general backend invalidation event:

- installing or changing a CLI without restarting the backend;
- account entitlement or provider configuration changes;
- Project workspaces Start/Restart actions outside the sidebar path;
- credentials propagated into a container later during an agent run;
- a login completed manually in a project terminal, including Antigravity.

Use **Refresh models**, wait for the TTL, or restart the backend in those
cases. For terminal-based project login, refresh after the login completes so
the probe sees the container's new state.

## Tests to extend

When changing discovery or cache behavior, keep tests close to the owning
layer:

- provider probe/parser tests under `backend/internal/modules/harness/integration/<provider>/`;
- aggregation, timeout, fallback, cache, authorization, and flight tests under
  `backend/internal/modules/harness/service/capability/`;
- HTTP query/error mapping in
  `backend/internal/modules/harness/tests/transport_capabilities_test.go`;
- page-memory coalescing and invalidation in
  `frontend/src/core/state/memory/tests/harnessCapabilityCatalogStore.test.ts`;
- selector correction in `frontend/src/modules/chat/tests/services/agentCapabilityState.test.ts`.
