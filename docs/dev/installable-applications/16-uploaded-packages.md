# 16 — Application packages

Remote ships no applications. Administrators add signed precompiled releases
through **Settings → Applications → Marketplace**. The runtime accepts only
packages containing verified host or container executables. UI assets,
skills and reviewed provisioning scripts can accompany them. Source-only
packages, including old uploads, cannot run or be installed.

## Private compiled applications

1. Run `./tools/build` in your SDK-equipped app repository. Use a numeric
   MAJOR.MINOR.PATCH version and keep the app ID stable.
2. As a server administrator, open **Settings → Applications → Installed**.
   Enable **Developer Mode** and select **Upload private application**.
3. Choose the ZIP under `dist/` for the displayed Linux architecture. Review
   its source before confirming. The ZIP can contain privileged server code.
4. Install the app globally or in a project according to its declared scopes.
   Private describes distribution. Normal access and permission rules apply.
5. Increase the version and upload again to update installed copies. Disabling
   Developer Mode blocks further uploads while existing apps remain available.
   Use the usual removal action to uninstall and remove a private package.

Developer Mode defaults to off. Private packages have no marketplace signature.
Remote checks the signed catalog for reserved IDs before accepting an upload.
An unavailable catalog blocks uploads. The app ID comes from the manifest.
The server derives the executable layout and writes its own private marker
and hashes. A ZIP cannot declare its own trust level or replace a marketplace
package. The size limits are 64 MiB compressed, 192 MiB expanded and 8192 entries.

## One-time upgrade from source packages

The infrastructure updater runs the 0.50.0 host migration in maintenance
mode. The updater and service use the same built-in catalog and key. Back up
`$DATA_DIR/app-packages` before switching. The former runtime cannot use
the new store. Allow enough space for a second copy and staged downloads.

To retry manually with the backend stopped, run from the release's
`backend/` directory with the correct `DATA_DIR` environment variable.

```sh
go run ./cmd/migrate --host --offline --target-version 0.50.0
```

This applies all pending offline host migrations through that version.
The application step reads the IDs and versions of stored source packages.
A matching signed predecessor enables automatic replacement. Otherwise
the migration preserves the package and its metadata under
`$DATA_DIR/app-packages/legacy-source/`, outside the runtime catalog.
Settings lists inactive IDs. Workspace restore skips those entries until a
compiled package is added. Rebuild custom apps with the SDK before uploading.
For a reserved marketplace ID, use the reviewed marketplace release.
The migration leaves existing instance records and container files intact.
It never executes source. An unavailable catalog or invalid download still
stops conversion before any live changes. Fresh or converted stores skip downloads.

After verification, Linux exchanges the staged and live directories
atomically. The command removes obsolete host build caches and leaves
instance records, settings and backend data in place. The host runner
writes `$DATA_DIR/host-migrations/precompiled-applications.done` on success.
The receipt covers package conversion. Normal instance reconciliation runs
after startup for running containers and on next start for stopped copies.

The host migration does not establish ownership of legacy files inside
projects. When an existing command or skill lacks a receipt, Remote leaves
it in place and reports a conflict if the new release needs that path.
Review the file and move it aside before retrying the affected copy. For a
legacy skill, keep the adjacent `.skill.sha256` marker with the old file.
See [upgrade and cleanup rules](21-application-uninstall-scripts.md#managed-commands-and-project-skills).

## Using a compiled release feed

The server and the one-time migration use two fixed HTTPS endpoints.
No GitHub credentials or local key files are required.

- `https://remote.futrx.com/api/marketplace/v1/catalog.json` contains the
  payload and its Ed25519 signature. Remote checks the signature with the
  embedded marketplace public key before using the release metadata.
- `https://remote.futrx.com/api/marketplace/v1/<sha256>.zip` serves the
  archive for the selected Linux amd64 or arm64 target. Remote derives the
  filename from the signed digest and verifies the downloaded bytes.

Remote accepts direct responses or a redirect to the matching release asset
in `futrx-com/remote-applications` on GitHub, followed by at most one hop to
`release-assets.githubusercontent.com`. The catalog cache lasts one minute.
If the feed is unavailable, previously verified packages remain usable.
Servers with source packages need access to the published catalog and ZIPs
before upgrading. Unrecognized sources are archived.

In **Settings → Applications → Marketplace**, add an app or select an
offered update. A signed list of predecessor labels must include the
locally stored version for an upgrade. Review the privileges described in
the [security model](13-security-model.md) before installing an app.

## Verifying and running a package

The store verifies marketplace archive length and SHA-256 before extraction.
The catalog checks the declared executable set, static ELF format and CPU,
and rejects a mixed source and binary package. A server-written
`._remote-binaries` receipt records executable hashes for reload. Protect
the state directory as trusted server data. Anyone able to rewrite both
the receipt and the binaries can change the installed code.

The host copies `bin/host` into its executable cache and performs the usual
RPC handshake and API version check at launch. Container provisioning checks
the architecture before running preinstall, installs `bin/container/<command>`
under `/usr/local/bin`, records the build version, then runs the app installer.
Precompiled backends run with the server's privileges. The
[security model](13-security-model.md) still applies.

## Where a package lives, and why it survives an update

Packages are written to the server's **state directory** (`DATA_DIR`,
`/opt/remote.futrx/data` by default), never into the checkout and never into
the binary:

```
$DATA_DIR/app-packages/
  applications/<id>/  the extracted release — exactly an applications/<id>/ directory
  meta/<id>.json      who added it, when, from which archive
  staging/            temporary extraction area
  legacy-source/      inactive source packages and metadata
  developer-mode      administrator upload policy
```

After conversion, ordinary Remote upgrades preserve the package store and
instance records. Each runtime reload checks the strict manifest, server
receipt, target platform and hashes of the extracted executables.

## Marketplace releases

Remote authenticates the distribution catalog with the embedded Ed25519
public key before reading release metadata.

**Settings → Applications → Marketplace** lists the latest release of
each application, admin-only. **Add to server** and **Update** download that
release to a temporary file while computing its SHA-256. After the digest
matches the signed index, Remote extracts one file at a time into staging,
validates the package and publishes it. **Update** is offered only
when the stored version is an earlier release in the index. When
re-provisioning an installed copy to the current release failed, the same
action retries it without downloading again.

The **Installed** list shows the version on the server and any available update.
Expand an app to see its project names, installed versions and statuses. The trash icon opens a confirmation before removing the package.

## What a release archive holds

The signed release describes the exact set of executables for the server.
At least one executable is required. The archive may contain these files.

```
application.json         required manifest with id and version
bin/host                 static Linux backend
bin/container/<command>  static Linux project commands
infra/                   optional provisioning and cleanup
ui/                      optional browser extension
skills/                  optional project-agent skills
```

The loader rejects a `backend/` source tree in a binary release.

`application.json` must set both `"id"` and `"version"`, and they must match
the release being applied.

`"id"` has to be explicit here. An application compiled into the binary may
omit it and inherit its directory name; a package has no directory to inherit
from until the id is known.

`"version"` is required of every application, because it is what decides
whether a later release re-runs the install script on copies people already
have. See [17 — Versions and upgrades](17-versions-and-upgrades.md).

The id must match `^[a-z0-9][a-z0-9-]{0,63}$`. It becomes a directory name, a
URL path segment and a build directory, so anything that would need escaping
anywhere is refused once, when the package is stored.

## What is refused

| Refused | Why |
|---|---|
| A marketplace archive whose SHA-256 does not match the signed index | Only the reviewed, published bytes are stored |
| A release whose `application.json` names another id or version | The index entry and the files must describe the same release |
| An archive with no `application.json` | There is nothing to add |
| An `application.json` with no `version` | Without one, no later release could ever upgrade it |
| A member path that escapes the application directory | The extractor never writes outside `applications/<id>/` |
| A symlink or special file | A package is regular files; a link is a way out of the directory |
| Insufficient space on the package-store filesystem | Staging needs room for the downloaded ZIP and its extracted files alongside the installed version |
| Anything `loadApplication` rejects | A package that would not have worked is refused when it is stored, not at install |

Nothing reaches the live catalog until the archive has been unpacked into a
staging directory *and* loaded by the validator. A refused release leaves the
previous version of that package exactly as it was.

## Replacing and removing

Applying a newer release of an application **replaces** its package. What that
refreshes every time, because none of it lives in a container:

- the catalog entry — name, version, env fields, scopes;
- the `ui/` the browser loads;
- the verified host executable. Remote stops old processes and uses the
  replacement on the next call, event or background recovery.

The container side is governed by **`version`**: if the package's version
differs from the one an installed copy recorded, its `install.sh` is run again
against that copy — immediately for copies that are running, and on next start
for copies that are stopped. Keep the version and no container is touched.
Per-copy results come back in the response's `upgraded[]`. This is the whole of
[17 — Versions and upgrades](17-versions-and-upgrades.md); read it before
publishing a second version of anything.

Removing a package that is still installed would leave those copies pointing at
a catalog entry that no longer exists, so a plain `DELETE` refuses — and names
every scope and project the app is installed in, rather than saying only that
it is in use.

Asking to **uninstall first** does the whole job in one request: every copy is
uninstalled, in every scope, and then the package is deleted. That is the
button the UI offers, after listing the copies it is about to take down —
because uninstalling a `service` deletes its container along with its data. A
removed application comes back by adding its release again.

A copy whose application can no longer be loaded — a package broken by a server
update — is dropped from the store rather than blocking the removal. There is
nothing left to describe how to tear it down, and refusing would leave an
operator with a package they can neither repair nor remove; whatever its
container still holds is theirs to clean up in LXD.

If a copy genuinely cannot be uninstalled — the container runtime is down — the
removal stops there, names that copy, and leaves the package in place, so a
retry does the whole job rather than half of it.

## When a stored package no longer loads

A package written against a different version of Remote may stop loading. It is
**skipped, not fatal**: the server starts, the rest of the catalog is
unaffected, the package's files stay on disk, and the reason is reported next to
it in Settings → Applications so it can be updated to a newer release or
removed.

When removing a broken package, Remote uses each instance record and its
receipts to remove managed commands, project skills, dedicated containers
and backend data. It cannot run an unavailable package’s cleanup hook or
infer its service definition. Review any custom resources separately.

**Superseded packages** are the one case that is not a breakage. When the
binary compiles in an application under the same id — a development build with
that application in `applications/<id>/` — the stored package is shadowed unless
it is a marketplace release that names the compiled-in version as one it
replaces. The compiled-in application is what the catalog serves, what the
installed copies run, and what a new install gets, while the stored files sit
inert with that reason beside them.

Removing them is then ordinary tidying: it is allowed even though the id is
compiled in, and it does **not** ask to uninstall the copies listed under that
id, because those belong to the compiled-in application and go on working once
the files are gone.

## Trust

**A package is server code.** Its `install.sh` runs as root inside a
container; its `ui/` runs on the main origin with the SPA's privileges; its
`bin/host` runs as a child of the server process with the
server's privileges and the install's secrets.

That is why every route below is **admin-only** and why the archive is not a
sandbox. A private upload delegates all code review to the administrator. See [13 — Security model](13-security-model.md).

## HTTP

All admin-only. See [12 — HTTP API](12-http-api.md) for the rest of the surface.

| Request | Does |
|---|---|
| `GET /api/applications/developer` | Read Developer Mode, platform target and inactive source IDs |
| `PUT /api/applications/developer` | Change the upload policy with `{"enabled":true}` or `{"enabled":false}` |
| `POST /api/applications/developer/upload` | Send a compiled ZIP as `application/zip` |
| `GET /api/applications/marketplace` | Lists each application's latest release, its local version, and whether it can be added or updated |
| `POST /api/applications/marketplace/{id}/{version}` | Adds or updates to `version`, which must be the latest release; the response is a package view with `upgraded[]` |
| `GET /api/applications/packages` | Lists stored packages |
| `DELETE /api/applications/packages/{id}[?uninstall=true]` | Removes a stored package |

### `POST /api/applications/marketplace/{id}/{version}`

Downloads, verifies and stores the release, then re-provisions installed copies
whose recorded version differs:

```json
{
  "id": "terminal", "name": "Terminal", "version": "5",
  "upgraded": [
    { "instanceId": "a1b2", "name": "Terminal", "scope": "project",
      "projectId": "proj-7", "fromVersion": "4", "toVersion": "5" }
  ]
}
```

| Status | Meaning |
|---|---|
| `200` | Added, updated, or a failed re-provisioning retried |
| `400` | The id is not in the marketplace index |
| `409` | `version` is no longer the latest release, or the stored version is not an earlier release of it |
| `422` | The release is not a usable package; the body says why |
| `500` | The index or archive could not be downloaded, or failed signature or checksum verification |
| `503` | This server stores no packages |

### `GET /api/applications/packages`

Every stored package, most recently added first. A package that failed to load
is listed with the reason in `error`; `installs[]` says where each one is
currently installed, which is what a caller needs before deciding to remove it.
`uploadedAt` and `uploadedBy` record when and by whom it was stored; the names
are kept for compatibility with existing metadata.

```json
[
  {
    "id": "terminal",
    "name": "Terminal",
    "version": "4",
    "filename": "terminal-4.zip",
    "size": 161077,
    "sha256": "d6575391…",
    "uploadedAt": 1788630824,
    "uploadedBy": "admin@example.com",
    "installs": [
      { "instanceId": "a1b2", "name": "Terminal", "scope": "project",
        "projectId": "proj-7", "status": "running" }
    ]
  }
]
```

### `DELETE /api/applications/packages/{id}[?uninstall=true]`

Removes a stored package. `uninstall=true` uninstalls every installed copy
first; without it a package that is still installed is refused, so a plain
delete can never destroy a database's container as a side effect of tidying the
catalog.

```json
{ "ok": true, "uninstalled": [ { "instanceId": "a1b2", "name": "Terminal",
  "scope": "project", "projectId": "proj-7", "status": "running" } ] }
```

| Status | Meaning |
|---|---|
| `200` | Removed; `uninstalled[]` lists the copies it took down |
| `404` | No package with that id |
| `409` | Still installed (the body names where), a copy could not be uninstalled, or the id is compiled into the binary and nothing is stored under it |

## Catalog entries say where they came from

`GET /api/applications/catalog` stamps every entry with `source`:

```json
{ "id": "terminal", "name": "Terminal", "source": "uploaded", … }
```

`uploaded` means the entry comes from the package store. Private packages also carry
`"private": true`. The value is kept
for API compatibility. `builtin` means it is compiled into the binary, which
only a development build with something in `applications/` produces. It is
decided by the registry; declaring `source` in `application.json` is rejected,
so a package cannot describe itself as compiled in. The UI uses it to offer
removing packages.

## Web behavior

Packages follow the same project web-route validation as compiled-in
applications. See [the focused guide](19-project-application-web-routes.md).

## Uninstall behavior

Packages must explicitly declare cleanup under `infra/` and include the
referenced file; adding a file alone does not enable cleanup.
See [the focused guide](21-application-uninstall-scripts.md).

## Json behavior

Packages use the same JSON/default-file validation as compiled-in
applications. Include the UTF-8 default file under `infra/`; invalid defaults
reject admission. See [the focused guide](22-application-json-settings.md).

## Recovery behavior

Workspace upgrade recovery loads packages from the host package store as well
as the embedded catalog. Missing packages cannot be restored.
See [the focused guide](24-application-container-recovery.md).
