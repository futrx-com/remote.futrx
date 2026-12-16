# Application uninstall scripts

## Removing a project installation

Declare `uninstall` explicitly to enable a custom cleanup script. The catalog validates the path and loads its bytes. During
project teardown Remote removes any host proxy, requests service shutdown,
runs the declared script, removes generated service files, commands and skills, then
removes backend state and the instance record through the service layer.

The script runs as root through `bash -s` with the same resolved application
environment as installation, an eight-minute execution timeout, and captured
output. It runs in the existing project container. Leave other applications'
files and shared project data intact. Retrying a failed installation can
also run the hook. Remote checks managed files for conflicts before invoking
the hook on retry.

If the container exists but is stopped, cleanup returns an error asking the
operator to start the project container. If it is missing, the script is
skipped. If the instance records project skills, Remote keeps the record
and requests restoration of the container to clean its persistent workspace. A script failure prevents later teardown steps and deletion
of the instance record, but earlier stop/proxy operations are not rolled back.
The record's previous status is not automatically changed by uninstall failure.
At global scope, Remote deletes the dedicated container and does not run this
script. Without an uninstall script, package/data cleanup remains the app
author/operator's responsibility. See [04 — Install scripts](04-install-scripts.md).

## Managed commands and project skills

Remote records each installed command's device, inode and SHA-256 under
`/usr/local/lib/remote/<id>.commands/`. For a project skill it records the
SHA-256 in `/workspace/.agents/.remote-<id>.skills/<name>` and in
`.skill.sha256` next to `SKILL.md`.

Before the first install hook, Remote checks the new release's destinations
and the files recorded for that copy. A local edit, a symlink or an
unverified destination stops provisioning and reports the path. Review the
conflicting file, move it aside if appropriate and retry. A failed hook
can leave new files in place. Remote keeps their receipts for the retry.

After successful provisioning, Remote removes unchanged commands and skills
that the release dropped or renamed. This works even when a stopped copy
skips releases or the new version has no managed files. Remote only removes
an empty skill directory. Other files in that directory survive.

**Explicit uninstall deletes local changes.** This includes uninstalling
copies when removing a server package. After the optional hook succeeds,
Remote removes each recorded command, `SKILL.md`, skill marker, receipt and
build marker even if the contents or file identity changed. A replacement
symlink is unlinked without following its target. A directory in place of
a file causes an error so the operator can resolve it and retry.

Remote leaves untracked files and paths claimed by another application
alone. It never recursively deletes a skill directory. Start a stopped
project before uninstalling. A failed hook or file removal keeps the
instance record available for retry.
Removing one project copy keeps the shared host executable. Removing a stored
package evicts its host cache unless a built-in application still owns that ID.

Scripts own additional provisioned resources. Record what you created before
removing users, groups, packages or configuration. Leave shared dependencies
alone and make cleanup safe to retry after partial installation. Do not remove
commands that Remote installs for you.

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
