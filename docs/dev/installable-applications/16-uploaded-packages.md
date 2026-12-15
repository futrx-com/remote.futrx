# 16 — Application packages

Remote ships no applications. By default, reviewed applications are published from
[futrx-com/remote-applications](https://github.com/futrx-com/remote-applications),
and the only way one reaches a server is an administrator adding its release
from **Settings → Applications → Marketplace**. From that moment it is
an ordinary catalog entry. It appears under *Available applications*, it
installs at the scopes it declares, its `ui/` loads in the browser, its
Go backend is compiled when needed, and its container commands are installed.

> Packages an administrator uploaded as a `.zip` before uploads were removed stay
> on disk, keep loading, and stay installable until they are removed. Nothing
> new can be uploaded.

## Using a compiled release feed

An operator can select a signed HTTPS feed without giving Remote access to
source repositories. Use a trusted distribution service that can serve the
catalog and ZIPs directly. The server requires no GitHub credentials.

1. Obtain the distributor's Ed25519 public key through a trusted channel.
   Save it as a PEM public key at `$DATA_DIR/marketplace-signing.pub` with
   write access restricted to the operator.
2. Set `REMOTE_APP_MARKETPLACE_URL` to the HTTPS directory containing
   `catalog.json`. Keep credentials and query strings out of the URL.
   Unset `REMOTE_APP_SNAPSHOT_SHA256` because an explicit QA pin takes priority.
   Restart Remote.
3. In **Settings → Applications → Marketplace**, add an app or select an
   offered update. A signed list of predecessor labels must include the
   locally stored version for an upgrade. Unknown versions stay installed.
4. To return to the original feed, remove the URL setting and restart.
   This changes future offers and leaves stored packages in place.

Core verifies the Ed25519 signature over the decoded payload of
`catalog.json` before using its `remote-binaries/v1` entries. The client
selects a Linux amd64 or arm64 archive and downloads `<sha256>.zip` under
the same directory. It rejects redirects. Signature, key and download
failures leave the configured feed selected. A verified catalog is cached
for one minute. Backends have the privileges described in the
[security model](13-security-model.md). Verify the publisher before enabling
the feed. This interface has no per-customer authentication or billing.

## Testing a precompiled snapshot

Use an isolated QA server with a clean application store. The staging index
contains exactly one version per app. It has no signed release history, so
Remote cannot infer an upgrade from an existing version. Reapplying the same
version retries stale instances using the already stored package. A different
archive needs a new version and an authorized upgrade path.

1. Copy the approved staging export into `$DATA_DIR/marketplace-staging/`
   outside the web root. Keep the directory writable only by the operator.
   Place `index.json`, `index.json.sig` and the ZIP files directly inside it.
2. Set `REMOTE_APP_SNAPSHOT_SHA256` in the server environment to the approved
   lowercase SHA-256 digest of the index from the release review. Restart
   Remote. A bad pin or signature fails the marketplace request. There is no
   fallback to the public feed while the setting is present.
3. As an administrator, add a release from **Settings → Applications →
   Marketplace**. Install an instance, exercise its UI and backend, restart
   Remote and verify the same instance works. Uninstall the instance and
   remove the package before resetting the QA environment.
4. Unset the variable and restart to browse the public feed again. Changing
   the feed alone leaves stored packages and installed instances in place.

The staging client checks the separate Ed25519 key embedded in
`cmd/remote/staging-signing.pub` and selects Linux amd64 or arm64.
The store verifies the archive length and SHA-256 before extraction.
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

To exercise an approved export without a live server, run the following
from `backend/`. This test starts the native host executables with temporary
data directories. It checks generated install scripts without provisioning
a project container.

```sh
REMOTE_TEST_APP_SNAPSHOT=/absolute/path/to/export \
REMOTE_APP_SNAPSHOT_SHA256="$approved_digest" \
go test ./internal/modules/applications/tests -run '^TestStagedMarketplace$' -count=1 -v
```

## Where a package lives, and why it survives an update

Packages are written to the server's **state directory** (`DATA_DIR`,
`/opt/remote.futrx/data` by default), never into the checkout and never into
the binary:

```
$DATA_DIR/app-packages/
  applications/<id>/  the extracted release — exactly an applications/<id>/ directory
  meta/<id>.json      who added it, when, from which archive
  staging/            half-written packages; never read
```

Updating Remote replaces `/opt/remote.futrx` and the binary in it. It does not
touch `$DATA_DIR`. So an update replaces the program and leaves every package in
place — along with the instances installed from it and their settings, which
were already stored beside it under `$DATA_DIR`.

Persisted packages first use the current strict schema and then, when needed,
a frozen pre-events `encoding/json` schema for ignored, case-aliased, and
response-only manifest fields. That fallback deliberately cannot activate
publishers or subscriptions that did not exist when the package was accepted.
Current semantic validation still runs, and Remote always recomputes derived
fields. Every new or replacement release must satisfy the current strict
manifest decoder.

The layout is chosen so the directory **is** a catalog filesystem: `os.DirFS`
over `app-packages/` has the same `applications/<id>/` shape the embedded catalog
has, and loads through the same `loadApplication` an application compiled into
the binary does. There is no second loader to keep in step, and no validation a
package can pass that a compiled-in application would not.

## Marketplace releases

The marketplace's release workflow signs an index of every published version,
and Remote verifies that index with the Ed25519 key compiled into the binary
([`integration/marketplace/client.go`](../../../backend/internal/modules/applications/integration/marketplace/client.go)).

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

To try an application before it is released, put it in `applications/<id>/` of
a local Remote checkout, where it is compiled into that build, and run it
locally or deploy that working tree to QA with `npm run qa:deploy-local`. Never
commit it to Remote; publish it with a pull request to remote-applications. See
[11 — Testing](11-testing.md).

## What a release archive holds

A `.zip` of exactly what an `applications/<id>/` directory holds, inside one
folder named after the id — what `tools/marketplace package` produces:

```
README.md            application documentation
application.json     required — and it must set "id" and "version"
infra/install.sh     optional container provisioning
infra/payload.tar.gz optional infra payload (see 04 — Install scripts)
ui/…                  optional browser extension
backend/main.go       optional host Go executable and composition root
backend/api/…         optional request-handling package imported by main
backend/lifecycle/…   optional event package imported by main
backend/container/…   optional Go programs built inside the target container
skills/…              optional project-agent skills
tests/…               optional catalog checks
```

The extractor also accepts the files at the archive root, and ignores macOS
bookkeeping (`__MACOSX/`, `.DS_Store`, `._*`).

For the host backend, Remote generates one module from the `backend/` root and
its child host packages, then builds `.` as the single process;
`backend/container/` is excluded from those source bytes and the host build
fingerprint. Module-control files (`go.mod`, `go.sum`, `go.work`, and
`go.work.sum`) are therefore refused in the host tree. Container-side Go ships
as ordinary source under `backend/container/`; Remote packs and builds it in
the target container. A root main package produces one binary named after the
application ID, while `cmd/<binary>/` produces one or more explicitly named
binaries. See
[Container-side Go programs](04-install-scripts.md#container-side-go-programs).
Legacy packages may still carry `infra/payload.tar.gz`, which is extracted as
it arrives.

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
| An archive whose SHA-256 does not match the signed index | Only the reviewed, published bytes are stored |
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
- the source the `backend/` is compiled from. Backend processes for instances of
  that application are stopped, so the next call, event, or eligible background
  recovery rebuilds and relaunches against the new source. Background recovery
  requires `backend.background` and a running installation; see
  [Application agent runtime](25-application-agent-runtime.md).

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

Refusing to boot over one stored package would turn it into an outage. Deleting
it silently would destroy the only copy.

**Superseded packages** are the one case that is not a breakage. When the
binary compiles in an application under the same id — a local or QA build with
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
`backend/` is compiled and run as a child of the server process with the
server's privileges and the install's secrets.

That is why every route below is **admin-only** and why the archive is not a
sandbox. Admission is the marketplace's review of the pull request plus an
administrator choosing to add the release — the same act of trust as merging a
directory into `applications/`. See [13 — Security model](13-security-model.md).

## HTTP

All admin-only. See [12 — HTTP API](12-http-api.md) for the rest of the surface.

| Request | Does |
|---|---|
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

`uploaded` means the entry comes from the package store — a marketplace
release, or a package uploaded before uploads were removed; the value is kept
for API compatibility. `builtin` means it is compiled into the binary, which
only a local or QA build with something in `applications/` produces. It is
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
