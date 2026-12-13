# Backend features

Each folder here owns one feature end to end: its business logic, storage, routes, and tests. A backend feature usually pairs with a frontend module in `frontend/src/modules/`, as `usersettings` does with `settings`.

The layout and import rules are in [Backend guardrails](../../../.development/guardrails/backend/README.md). Run `go -C ../.development/guardrails/backend/architecture run .` from `backend/` before handing off.

```
features/<name>/
  README.md
  constants.go         every constant of the feature (package <name>)
  errors.go            every sentinel error of the feature (package <name>)
  service/             business logic
    service.go         Service, the interfaces it needs, and its operations
    <noun>.go          one per noun: its struct, defaults, and rules as methods
  storage/             files, databases, and in-memory stores
  transport/           handlers and their RegisterRoutes
  integration/<x>/     one package per outside system
  tests/               every test for the feature (package tests)
```

## Moving a feature here

Features are moving here from `service/`, `stores/`, and `transport/http/handlers/` one at a time.

1. Move the files with `git mv` so they keep their history: the service into `service/`, its store into `storage/`, its handler into `transport/`, and its tests into `tests/`.
2. Move every constant into `constants.go` and every sentinel error into `errors.go` at the top of the feature folder. Rename generic files such as `model.go` or `ports.go` after their topic, and leave other declarations next to the code that uses them. Group by noun, not one file per type: `usersettings/service` is `service.go`, `settings.go`, and `chat.go`. Keep each method in its type's file, declare every type at the top of its file, and give every function and type a doc comment.
3. Use core instead of local copies: the handler gets the caller with `coretransport.RequireCaller` instead of looking up the session and passes it to the service, which takes a `coreaccess.Caller` and decides; the handler decodes and answers JSON with `coretransport`; the store replaces files with `corestorage.ReplaceFile` and `corestorage.FileMode`. See [Core](../../../.development/guardrails/backend/README.md#core).
4. Move the data types storage reads and writes to the feature root, so `storage/` imports nothing of `service/`, and give the service an `Open(dataDir, ...)` that opens its stores. Call `Open` from `service/services.go`, and build the feature's routes in `app/<feature>.go`.
5. Write the README. Import the feature root as `<name>` and `service/` as `service` inside the feature, `<name>service` outside it.
6. Run `go -C ../.development/guardrails/backend/architecture run . --prune` from `backend/` to drop the moved files from the legacy baseline, then `go test ./...`.

[usersettings](usersettings/) was the first feature moved and is the reference example.
