# Backend modules

Each module lives under `backend/internal/modules/` and owns its business logic, storage, routes and tests. The backend shares one Go module (`backend/go.mod`).

The architecture checker discovers each module here automatically. [cmd/remote/](../../cmd/remote/) connects modules, [core/](../core/) supplies shared mechanisms, and [integration/](../integration/) holds the remaining legacy host integrations.

A backend module usually pairs with a frontend module in `frontend/src/modules/`, as `usersettings` does with `settings`.

The layout and import rules are in [Backend guardrails](../../../.development/guardrails/backend/README.md). Run `go -C ../.development/guardrails/backend/architecture run .` from `backend/` before handing off.

```
internal/modules/<name>/
  README.md
  constants.go         every constant of the module (package <name>)
  errors.go            every sentinel error of the module (package <name>)
  service/             business logic
    service.go         Service, the interfaces it needs, and its operations
    <noun>.go          one per noun: its struct, defaults, and rules as methods
  storage/             files, databases, and in-memory stores
  transport/           handlers and their RegisterRoutes
  integration/<x>/     one package per outside system
  tests/               every test for the module (package tests)
```

## Adding a module

1. Create `internal/modules/<name>/` with `service/service.go`, `tests/` and a README. Add the other layers as needed.
2. Move every constant into `constants.go` and every sentinel error into `errors.go` at the top of the module folder. Rename generic files such as `model.go` or `ports.go` after their topic, and leave other declarations next to the code that uses them. Group by noun, not one file per type: `usersettings/service` is `service.go`, `settings.go`, and `chat.go`. Keep each method in its type's file, declare every type at the top of its file, and give every function and type a doc comment.
3. Use core instead of local copies: the handler gets the caller with `coretransport.RequireCaller` instead of looking up the session and passes it to the service, which takes a `coreaccess.Caller` and decides; the handler decodes and answers JSON with `coretransport`; the store replaces files with `corestorage.ReplaceFile` and `corestorage.FileMode`. See [Core](../../../.development/guardrails/backend/README.md#core).
4. Move the data types storage reads and writes to the module root, so `storage/` imports nothing of `service/`, and give the service an `Open(dataDir, ...)` that opens its stores. Call `Open` from `cmd/remote/composition.go`, and build the module's routes in `cmd/remote/<module>.go`.
5. Write the README. Import the module root as `<name>` and `service/` as `service` inside the module, `<name>service` outside it.
6. Run `go -C ../.development/guardrails/backend/architecture run .` from `backend/`, then `go test ./...`.

[usersettings](usersettings/) was the first module moved and is the reference example.
