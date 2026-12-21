# Core

Shared mechanisms every module uses, such as who is calling and how a file is
replaced safely, and the event streams modules publish to each other. Core never holds a module's rules, and it imports only the
standard library, third-party modules, and other core packages.

| Area | Holds |
| --- | --- |
| [access](access/) | `Caller`: who is calling, as services see it; and the permission mechanism moved from `internal/rbac`: `Actor`, the permission `Registry`, the `Evaluator`, and the `Service` that manages roles, assignments, and bindings, with the vocabulary and persisted records in [policy](access/policy/) and the pure decision in [evaluator](access/evaluator/); its `FileStore` (`permissions.json` and the permission audit log); and the `/api/admin/permissions` routes in [handler](access/handler/). See [Permissions](../../../docs/dev/01-architecture.md#permissions) |
| [audit](audit/) | The audit log of who did what: the `Entry` services record through a `Recorder`, the request `Caller` and project ID carried on the context, the action and target-type names, the `Service` that records entries and queries, exports, and prunes the log, its `FileStore` (one JSONL file per month), the admin `Handler` for `/api/admin/audit` and its export, and `RequestCaller`, which reads the client IP and user agent off a request |
| [events](events/) | The in-process event streams services publish to and subscribe through: the generic `Dispatcher` and `Bus`, the application and self-update events, and the `ApplicationBus` of public application events. See [Lifecycle publishers and subscribers](../../../docs/dev/01-architecture.md#lifecycle-events) |
| [transport](transport/) | `RequireCaller` (the caller the auth middleware recorded, or 401), `DecodeJSON`, `SendJSON`, and `SendErr`; `NewServer`, the shared WebSocket `NewUpgrader`, the static frontend handler, the application-origin hostnames, and `IsSafeReturnTo`; and in [middleware](transport/middleware/) the auth middleware, which reads the session through the auth module's `Sessions` and records who is calling, and browser protection |
| [config](config/) | `Host` and `LoadHost`: the server's environment and the folders the agent CLIs keep their state in. `Server` and `LoadServer`: the variables that configure the server (where it listens and keeps its files, its public address, and the limits an operator may change), and `PublicHostname`. Both are read once at startup. Only `core/config` reads the environment; fixed policy is a constant of the module that applies it, which the wiring passes in |
| [storage](storage/) | `ReplaceFile` and `ReplaceFileWith`: write a temporary file, flush it to disk, then rename it over the old one; `SyncDir`, which flushes a folder so a rename survives a crash; the private `DirMode` and `FileMode` |
| [lxd](lxd/) | Running the `lxc` client: `Runner`, `New`, `ErrUnavailable`, `RunWithTimeout`, and `CaptureOutput` with `WithOutput` and `WithCaptureLimit`; `Publisher`, which pushes a file into a container behind a hash marker; and `SplitListenerAddr`, which parses an `ss` address. The container and applications modules both drive LXD through it |
| [output](output/) | `TruncateTail`: keeps the end of a command's output, where the error is, so a failure message shows the real cause |
| [version](version/) | `Release` and `ParseRelease`: parse release tags (an optional `v` prefix, legacy fourth components) and order them. The running binary's own version is stamped into `cmd/remote` as `main.buildVersion` and reaches the modules through the wiring |

Move something into core once two modules need it, not before. The rules are
in [Backend guardrails](../../../.development/guardrails/backend/README.md#core).
