# JSON installation settings

Use an object setting for structured input such as a set of report
preferences. Add `format: "json"` to the environment entry. For a longer
default, put a JSON file in `infra/` and reference it with `defaultFile`.

The dialog edits an object, but the request still carries a string in
the environment map. Test both a valid empty object and invalid input.

## Editing an installation settings object

`defaultFile` is read once when the catalog loads from a UTF-8 file under the
application's `infra/` directory. It becomes `env[].default` in the catalog
response; `defaultFile` itself is cleared. A file may contain at most 128 KiB,
must exist, and cannot be combined with a nonempty inline `default`.

`format: "json"` makes the install dialog wider and renders a multiline
editor initialized from the default. The browser checks JSON syntax, object
shape, and the 128-KiB UTF-8 size limit before submitting. The server applies
defaults/generators to blank inputs and independently validates resolved JSON
values. Arrays, `null`, primitives, comments, and malformed JSON are rejected;
`{}` is a valid object. Invalid settings produce HTTP 400. A malformed default
also prevents catalog admission. These are strings containing JSON, not nested
objects in the install request's `env` map.

The resolution order is trimmed supplied value, then default, then password
generator, then required-field rejection. An optional value can stay absent.
`secret: true` redacts the saved value from ordinary instance views; it does
not mask the JSON editor, remove the package default from the catalog response,
or restrict the existing credentials endpoint beyond its authorization.
Do not put actual credentials into a package's default settings file.

The platform does not decide where settings are written inside the container
or how they are edited after installation. That work belongs to the package's
install script and, if needed, its application backend.

## Source and verification

- [backend/internal/modules/applications/service/catalog.go](../../../backend/internal/modules/applications/service/catalog.go)
- [backend/internal/modules/applications/tests/catalog_infra_test.go](../../../backend/internal/modules/applications/tests/catalog_infra_test.go)
- [backend/internal/modules/applications/service/application_validation.go](../../../backend/internal/modules/applications/service/application_validation.go)
- [backend/internal/modules/applications/tests/environment_test.go](../../../backend/internal/modules/applications/tests/environment_test.go)
- [backend/internal/modules/applications/service/install.go](../../../backend/internal/modules/applications/service/install.go)
- [backend/internal/modules/applications/service/application.go](../../../backend/internal/modules/applications/service/application.go)
- [backend/internal/modules/applications/service/service.go](../../../backend/internal/modules/applications/service/service.go)
- [backend/internal/modules/applications/transport/handler.go](../../../backend/internal/modules/applications/transport/handler.go)
- [frontend/src/modules/applications/models/application.ts](../../../frontend/src/modules/applications/models/application.ts)
- [frontend/src/modules/applications/tests/services/prepareInstallRequest.test.ts](../../../frontend/src/modules/applications/tests/services/prepareInstallRequest.test.ts)
- [frontend/src/modules/applications/services/prepareInstallRequest.ts](../../../frontend/src/modules/applications/services/prepareInstallRequest.ts)
- [frontend/src/modules/applications/ui/ApplicationCatalog.tsx](../../../frontend/src/modules/applications/ui/ApplicationCatalog.tsx)

The included unit tests verify decisions and generated requests/commands.
No live container installation, authenticated browser flow, or QA deployment
was performed for this split.

## What to verify

Tests check default-file loading/path rejection, malformed JSON, arrays, null,
primitives, default selection and browser request preparation. Oversized-value
rejection is implemented but not exhaustively tested by these existing tests.
Verify valid and invalid direct API requests and the multiline editor.

### Responsibility boundaries

- [application_load.go](../../../backend/internal/modules/applications/service/application_load.go) — Loads and validates default files before catalog validation.
- [environment.go](../../../backend/internal/modules/applications/service/environment.go) — Validates structured environment values without performing installation.
- [useApplicationInstallForm.ts](../../../frontend/src/modules/applications/hooks/useApplicationInstallForm.ts) — Owns form state and submission; the dialog renders fields and the request service validates the payload.
