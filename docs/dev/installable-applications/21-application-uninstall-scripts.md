# Application uninstall scripts

Declare an uninstall script when your installer creates resources that
Remote cannot identify from the manifest. Remove only what belongs to this
installation. Keep the script safe to run again after an interrupted cleanup
or a failed installation.

Review the [install script](04-install-scripts.md) alongside the cleanup
script so that both agree about which files the app owns.

## Removing a project installation

`uninstall` is optional and explicit; merely including `infra/uninstall.sh`
does not enable it. The catalog validates the path and loads its bytes. During
project teardown Remote removes any host proxy, requests service shutdown,
runs the declared script, removes generated service files and skills, then
removes backend state and the instance record through the service layer.

The script runs as root through `bash -s` with the same resolved application
environment as installation, an eight-minute execution timeout, and captured
output. It runs in the existing project container; it must never delete other
applications' files or shared project data. Retry of a failed install uses the
same teardown and can therefore run this cleanup too.

If the container exists but is stopped, cleanup returns an error asking the
operator to start the project container. If it is missing, the script is
skipped; that does not remove files that may still exist in persistent
workspace storage. A script failure prevents later teardown steps and deletion
of the instance record, but earlier stop/proxy operations are not rolled back.
The record's previous status is not automatically changed by uninstall failure.
At global scope, Remote deletes the dedicated container and does not run this
script. Without an uninstall script, package/data cleanup remains the app
author/operator's responsibility. See [04 — Install scripts](04-install-scripts.md).

## Source and verification

- [backend/internal/modules/applications/integration/containerinstall/installer.go](../../../backend/internal/modules/applications/integration/containerinstall/installer.go)
- [backend/internal/modules/applications/tests/containerinstall_test.go](../../../backend/internal/modules/applications/tests/containerinstall_test.go)
- [backend/internal/modules/applications/service/catalog.go](../../../backend/internal/modules/applications/service/catalog.go)
- [backend/internal/modules/applications/service/infrastructure.go](../../../backend/internal/modules/applications/service/infrastructure.go)
- [backend/internal/modules/applications/service/manifest.go](../../../backend/internal/modules/applications/service/manifest.go)
- [backend/internal/modules/applications/tests/catalog_test.go](../../../backend/internal/modules/applications/tests/catalog_test.go)
- [backend/internal/modules/applications/service/application_validation.go](../../../backend/internal/modules/applications/service/application_validation.go)
- [backend/internal/modules/applications/service/application.go](../../../backend/internal/modules/applications/service/application.go)
- [frontend/src/modules/applications/models/application.ts](../../../frontend/src/modules/applications/models/application.ts)
- [frontend/src/modules/applications/tests/services/applicationPresentation.test.ts](../../../frontend/src/modules/applications/tests/services/applicationPresentation.test.ts)
- [frontend/src/modules/applications/services/applicationPresentation.ts](../../../frontend/src/modules/applications/services/applicationPresentation.ts)

The included unit tests verify decisions and generated requests/commands.
No live container installation, authenticated browser flow, or QA deployment
was performed for this split.

## What to verify

Tests check invalid or missing cleanup scripts, catalog availability, cleanup
order, script errors and missing containers. The frontend confirmation test
checks the cleanup explanation. Verify real files/packages, a failing script,
a stopped container and Retry after partial installation.

### Responsibility boundaries

- [containerinstall/installer.go](../../../backend/internal/modules/applications/integration/containerinstall/installer.go) — Owns uninstall ordering and execution of the application cleanup script, including missing/stopped-container handling.
