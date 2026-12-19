# Backend guardrails

## Run the architecture check

1. Before editing backend code, find the module that owns the change and read its README in `internal/modules/<name>/`.
2. After editing, run the architecture check from `backend/`.

   ```sh
   go -C ../.development/guardrails/backend/architecture run .
   ```

3. Fix any new violations before handing off, and report whether the check passed. Add `--all` to list known violations, `--all --module <name>` to narrow to one module, and `--prune` to remove baseline entries for violations you fixed.

The baseline lists the violations that predate each rule, and the check fails on a new violation or on a baseline entry that is already fixed. `--prune` only removes entries; never add one by hand.

CI runs the same check on every pull request, next to the frontend check, and reports problems the same way: a comment on the line of each problem saying what is wrong, how to fix it, and the guideline on this page that it breaks, and the `architecture violation`, `rejected` and review status labels. The [frontend guardrails](../frontend/README.md#run-the-architecture-check) describe how those comments and labels behave. Some sentences on this page are quoted in those comments. If you reword one, the check fails and names the quote to update.

## Where code goes

```
cmd/remote/     server startup and module wiring (package main)
internal/
  core/         shared mechanisms such as access, audit, storage and transport
  integration/  legacy host integrations (frozen)
  modules/
    <name>/     one directory per module, such as chat/ or project/
```

The checker treats each directory directly under `internal/modules/` as a module. No registration is needed. The legacy `internal/integration/` directory is frozen. Do not add Go files there. The `legacy-freeze` baseline tracks the remaining files.

The server's composition root is `cmd/remote` (package `main`). Keep the wiring in separate files in that package.

- `main.go` opens the database and foundational services, starts workers and runs the HTTP server. `permissions.go` assembles the permission registry and membership adapter.
- `composition.go` connects the services. `http.go` and `router.go` assemble routes, sockets and middleware. Each module's integrations and transport belong in its matching file, such as `chat.go` or `harness.go`.
- Pass configuration into the wiring. In this command only `main.go` and `chat_migration.go` read the environment directly, and only `main.go` and `cli.go` may exit the process.
- Put business workflows in the owning service. For example, the user service revokes access during removal and the project service cancels runs before deleting chats.

Other commands build the services they need. The server and workspace upgrader share `cmd/internal/applicationstack` for the installer and port allocator. They share `cmd/internal/containerstack` with `cmd/build-base-image` for container services and LXD adapters. For catalog tests, `pkg/applicationtest/catalog.go` can construct the application backend host and `pkg/harnesstest/catalog.go` can construct the built-in harness catalog.

## Core

`internal/core/` holds the mechanisms modules share and the event streams they publish to each other, never a module's rules. It grows from repetition: something moves into core once two modules need it, not before. Each area is one package:

| Core area        | What it holds today                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Still in the legacy stand-in                                                                                                                                   |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `core/transport` | `RequireCaller` (the signed-in caller the auth middleware recorded, or 401), `DecodeJSON` with a size limit, `SendJSON`, and `SendErr`; the server (`NewServer`), the shared WebSocket `NewUpgrader`, the static frontend (`NewStaticHandler`), the application-origin hostnames (`ApplicationHost`, `IsApplicationHost`, `ApplicationProject`), and `IsSafeReturnTo`. In `middleware/`, the auth middleware, which reads the session through the auth module's `Sessions` and records the caller, and browser protection; a subpackage because `core/audit` depends on `core/transport`                                                                                                                            | (none; `internal/transport` is gone)                                                                                                                           |
| `core/storage`   | `ReplaceFile` and `ReplaceFileWith`, which replace a file through a temporary copy flushed to disk, `SyncDir`, and the private `DirMode` and `FileMode`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | (none)                                                                                                                                                         |
| `core/access`    | `Caller`: who is calling (email, session subject, administrator flag). The permission mechanism moved from `internal/rbac`: the `Actor` a check is made for, the permission `Registry`, the `Evaluator`, and the `Service` that manages roles, assignments, and bindings under the delegation rules and audits every change, with the vocabulary and persisted records in `policy/` and the pure decision in `evaluator/`; its `FileStore` (`permissions.json` and the permission audit log), which `OpenService` opens; and in `handler/` the `/api/admin/permissions` routes, a subpackage because `core/transport` depends on `core/access`. See [Permissions](../../../docs/dev/01-architecture.md#permissions) | (none; `internal/rbac`, `internal/stores/filepermissions`, and `internal/transport` are gone, and the harness module serves `/api/admin/permissions/accounts`) |
| `core/audit`     | The audit log of who did what: the `Entry` services record through a `Recorder` (or `Nop`), the request `Caller` and project ID carried on the context, the action and target-type names, the `Service` that records entries and queries, exports, and prunes the log, its `FileStore` (one JSONL file per month), which `Open` opens, the admin `Handler` for `/api/admin/audit` and its export, and `RequestCaller`, which reads the client IP and user agent off a request                                                                                                                                                                                                                                       | (none; `internal/service/audit` and `internal/stores/fileaudit` are gone)                                                                                      |
| `core/events`    | The in-process event streams services publish to and subscribe through: the generic `Dispatcher` (synchronous) and `Bus` (asynchronous, bounded, ordered, panic-safe), and the streams built on them (application catalog and installed-copy events, self-update events, and the `ApplicationBus` of public application events with its bridge). See [Lifecycle publishers and subscribers](../../../docs/dev/01-architecture.md#lifecycle-events)                                                                                                                                                                                                                                                                  | (none; `internal/lifecycle` is gone)                                                                                                                           |
| `core/config`    | `Host` and `LoadHost`: the server's environment and the folders the agent CLIs keep their state in. `Server` and `LoadServer`: the variables that configure the server (where it listens and keeps its files, its public address, and the limits an operator may change), and `PublicHostname`. Both are read once at startup; fixed policy is a constant of the module that applies it                                                                                                                                                                                                                                                                                                                             | (none; `internal/config` is gone: fixed policy moved to the modules that apply it, and the container wiring to `cmd/internal/containerstack`)                  |
| `core/lxd`       | `Runner`, the seam every LXD caller runs `lxc` through, `New` (the `Client` that runs the real binary), `ErrUnavailable`, `RunWithTimeout`, `CaptureOutput` with the `WithOutput` and `WithCaptureLimit` options; `Publisher`, which pushes a file into a container behind a hash marker; and `SplitListenerAddr`, which parses an `ss` address. Used by the container and applications modules                                                                                                                                                                                                                                                                                                                     | (none; `internal/integration/lxc` and `internal/integration/containers/command` and `assets` are gone)                                                         |
| `core/output`    | `TruncateTail`: keeps the end of a command's output, where the error is, for failure messages. Used by the container and harness install and setup code                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | (none; `internal/shared/output` is gone)                                                                                                                       |
| `core/version`   | `Release` and `ParseRelease`: release tags (`MAJOR.MINOR.PATCH`, an optional `v` prefix, legacy fourth components) parsed and ordered for self-update, project creation, and the data migrations                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | (none; `internal/version` is gone, and the build stamps `main.buildVersion` in `cmd/remote`)                                                                   |

A module's handler gets who is calling with `coretransport.RequireCaller(w, r)`, which answers 401 when nobody is signed in; it never looks the session up itself. It passes the caller to its service unchanged, and the service decides what that caller may do. The caller's type lives in `core/access`, so a service can name it (`coreaccess.Caller`) while the handler, which may not import `core/access`, only passes it along. A store writes files with `corestorage.ReplaceFile` and `corestorage.FileMode`, creates folders with `corestorage.DirMode`, and calls `corestorage.SyncDir` on the folder when a new file must survive a power cut. A module that publishes events declares the event type and its subscriber interface in `service/`, holds a `coreevents.Dispatcher[E]` or `coreevents.Bus[E]`, and wraps it in typed `Publish...` and `Subscribe` methods; the wiring connects publishers to subscribers. Inside a module, import core packages as `coreaccess`, `coreaudit`, `coreevents`, `coretransport`, `corestorage`, and `coreversion`, because the module's own layers share their names. When a legacy helper moves into core, keep the legacy function as a one-line call to core until nothing uses it, then delete it.

## Modules

`internal/modules/<name>/` owns one module end to end. Each layer is its own folder, and requests flow `transport/ → service/ → storage/ or integration/`. The module folder itself holds only these folders, the README, `constants.go`, `errors.go`, and the files declaring the data types its layers share.

| Part                    | What belongs there                                                                                                                         |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `constants.go`          | Every constant of the module, from any layer, such as its route and theme names. Nothing else.                                             |
| `errors.go`             | Every sentinel error of the module (`Err...`), from any layer. Nothing else.                                                               |
| `<noun>.go`             | The data types the service and its storage share, such as `chat.go` with `Meta` and `Event`, and pure functions on them. No I/O.           |
| `service/`              | Business logic: the rules and the operations. Opens its own storage (`Open`), checks permissions, publishes events, and uses its `Config`. |
| `storage/`              | State the module keeps: files and databases, and in-memory stores and caches. Only its own `service/` (and tests) imports it.              |
| `transport/`            | HTTP and WebSocket handlers. The handler's `RegisterRoutes` method mounts the module's routes.                                             |
| `integration/<system>/` | One package per outside system, such as `smtp/` or `lxd/`.                                                                                 |
| `internal/`             | Helpers shared by this module's packages and nobody else.                                                                                  |
| `tests/`                | Every test for the module, as package `tests`. Only `_test.go` files.                                                                      |
| `README.md`             | What the module owns, where it keeps data, its routes, and what it depends on. Leave out what doesn't apply.                               |

- Every module has `service/`; create the other folders only when the module uses them. Don't add code, files, options, or branches that nothing uses yet. Modules do not nest; make a sub-module a sibling module.
- A large module may split `service/` into subpackages, one level deep, such as `harness/service/auth/`, when its parts depend on each other in one direction and would form an import cycle as one package. Every subpackage is part of the service layer and follows its rules. In a split module, each `service/` and `integration/<system>/` package keeps its own `constants.go` and `errors.go`, and the README names each package's entry point instead of `service/service.go`.
- `constants.go` and `errors.go` are package `<name>`, and every layer imports it under that name. Inside the module, `service/` keeps its
  own name; outside the module it is imported as `<name>service`. A `service/` subpackage keeps its folder name inside the module and
  is imported as `<name><folder>` outside it, such as `harnessauth`:

  ```go
  import (
      "github.com/futrx-com/remote.futrx.com/internal/modules/usersettings"
      "github.com/futrx-com/remote.futrx.com/internal/modules/usersettings/service"
  )

  settings, err := h.settings.Get(ctx, key) // h.settings is a *service.Service
  if errors.Is(err, usersettings.ErrInvalidIdentity) { ... }
  ```

- Constants in `constants.go` are untyped, as in `net/http`, because their types live in other files. They still assign to and compare
  with those types: `Appearance{Theme: usersettings.ThemeSystem}`.
- Name a module folder with lowercase letters, singular. Name Go files in lowercase snake_case, after what they do; `util`, `helper`, `common`, `misc`, `shared`, `base`, `model(s)`, `port(s)`, and `services` are not allowed. A package is named after its folder; a module's `tests/` folder is package `tests`.
- Every file reads like `handler.go`, in this order:
  1. Every type, before the first function: the main struct first, then the interfaces and small types it uses.
  2. Constructors, such as `New` and `DefaultSettings`.
  3. The main type's methods, public before private, helpers after the methods that call them.
  4. The small types' methods, such as `ChatMode.valid`.

  The check enforces step 1 (`types-first`); review keeps the rest. Test files are exempt.

- Every function, method, and type has a doc comment directly above it that says what it is or does, starting with its name, as Go
  does: `// Get returns the user's settings.` This includes private helpers and one-line methods such as `ChatMode.valid`
  (`doc-comment`). In a `type ( ... )` group, each type needs its own. Test files are exempt.
- Each layer starts from one file named after its main type: `Store` in `store.go`, `Handler` in `handler.go`. Every module has
  `service/service.go` with the `Service` struct, the interfaces it needs, and `New` (`service-entry`); open it first to see what a
  module depends on and what it does. In a split `service/`, any `service.go` still declares `Service` and `New`.
- The module's data gets one file per noun, with the rules as methods of that data: `settings.go` holds `Settings`, and `chat.go`
  holds `Chat` with `Repaired` and `Applied` and the values it uses, such as `ChatMode` and its `valid` method. `service.go` then only
  orchestrates: load, repair or apply, save. Add a file for a new noun, never one per small type. A type storage reads or writes lives in
  the module root, so storage never imports the service; a type only the service uses stays in `service/`.
- Every method is in the same file as its type. Split a large type into smaller types, not across files. Test files are exempt.
- Everything other than constants and sentinel errors goes next to the code that uses it, as Go does. Types, the `Config` struct,
  permission keys, and event types go in the file for their topic, such as `settings.go`. An interface goes beside its consumer: the
  service declares the `Repository` it needs, and `storage/` implements it. The service checks that with
  `var _ Repository = (*storage.Store)(nil)` and opens the store itself in `Open(dataDir, ...)`; the wiring calls `Open`, and tests
  call `New` with fakes. A store the wiring must share, such as the project files the permission service reads, is shared through
  the service (`With`), not handed around.
- Keep modules free of mutable package-level variables, `init()`, environment reads, and `os.Exit` or `log.Fatal`. Sentinel errors, `var _` checks, `regexp.MustCompile`, and `//go:embed` are allowed.
- Keep disk access out of `service/`; it goes in `storage/`.
- Hand a handler its module's `*Service`, never storage. The import rules stop `transport/` from importing storage, but a handler could
  still accept an interface that storage satisfies, so reviewers check this.
- The baseline never grows, so new code cannot add exceptions. If a migration needs one, close the gap first, usually by adding the missing
  mechanism to core; that is how handlers got the signed-in caller from `core/transport` instead of the auth service. Exceptions that predate
  a rule are listed under "Known exceptions" in the module README.

### Imports

Imports point inward, toward `service/` and the module root. Every layer of a module may import its own root (its constants, errors, and data types). Only the module's own `service/` imports its `storage/`, and only the wiring imports its `transport/` or `integration/`; everyone else calls its `service/`. Tests may build a store directly.

| From            | May import                                                                                                                                                                       | Never                                                                            |
| --------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| module root     | Other modules' roots, shared packages                                                                                                                                            | Its own layers, other modules' subfolders, `net/http`, `database/sql`, `os/exec` |
| `service/`      | Its own `storage/` and other `service/` packages, other modules' root and `service/`, `core/access`, `core/audit`, `core/events`, `core/output`, `core/version`, shared packages | Its own `transport/`, `integration/`; `net/http`, `database/sql`, `os/exec`      |
| `storage/`      | Its own root, `core/storage`, shared packages                                                                                                                                    | Its own `service/`, other modules, legacy integrations, `net/http`, `os/exec`    |
| `transport/`    | Its own `service/`, `core/transport`, shared packages                                                                                                                            | Other modules, `core/access`, `database/sql`, `os/exec`                          |
| `integration/x` | Its own `service/` and other `integration/` packages, core, legacy integrations, shared packages                                                                                 | Other modules, its own `storage/` or `transport/`                                |
| `tests/`        | Anything of its own module, other modules' root and `service/`, core, shared packages                                                                                            | Other modules' subfolders, legacy integrations                                   |
| `core/`         | Core, shared packages                                                                                                                                                            | Modules, server wiring and legacy integrations                                   |
| `cmd/remote/`   | Everything but `storage/`; `cmd/remote/<module>.go` imports only that module's subfolders. Its tests, which test the wiring end to end, may import any module's                  | A module's `storage/`, outside tests                                             |

"Shared packages" are the standard library, third-party modules, and `pkg/`.

## Tests and coverage

A module's tests live in `tests/` and test it through its exported API. They use fakes for the interfaces the service declares, such as an in-memory `Repository`, and temporary directories for storage. Run them with `go test ./internal/modules/<name>/...`.

Because `tests/` is its own package, measure a module's coverage with `go test -coverpkg=./internal/modules/<name>/... ./internal/modules/<name>/tests`, so the module's code is credited.

## Rules

Each violation names its rule and says how to fix it.

| Rule                                                                              | Checks                                                                                                                                                        |
| --------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `imports`, `wiring`, `app-wiring`, `import-name`                                  | The import table and import naming above                                                                                                                      |
| `module-layout`, `module-name`, `module-readme`, `module-tests`, `test-placement` | Module folder shape, README, and `tests/`                                                                                                                     |
| `service-io`, `env-access`, `process-exit`, `init-func`, `package-state`          | Pure business logic                                                                                                                                           |
| `const-placement`, `error-placement`                                              | The module's constants and errors are in its root files, or in each package's own in a split module                                                           |
| `type-file`, `types-first`, `service-entry`, `doc-comment`                        | Every method is in its type's file; types come before functions; `service/service.go` declares `Service` and `New`; every function and type has a doc comment |
| `file-name`, `banned-name`, `package-name`, `core-layout`                         | Naming and the core areas                                                                                                                                     |
| `legacy-freeze`                                                                   | No new Go files in legacy folders                                                                                                                             |
