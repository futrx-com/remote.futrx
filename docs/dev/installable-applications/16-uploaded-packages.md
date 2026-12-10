# 16 — Uploaded packages

Everything else in this documentation describes applications that ship **inside the
server binary**: a directory under `applications/`, embedded at build time, released
when Remote is released.

An **uploaded package** is the same thing, delivered at runtime. An
administrator uploads a `.zip` from **Settings → Applications**; from that
moment it is an ordinary catalog entry. It appears under *Available
applications*, it installs at the scopes it declares, its `ui/` loads in the
browser, its `backend/` is compiled and run. Nothing downstream of the registry
can tell the difference, because nothing downstream is told.

The one thing that differs is where it lives, and that is the point.

## Where a package lives, and why it survives an update

Uploaded packages are written to the server's **state directory**
(`DATA_DIR`, `/opt/remote.futrx/data` by default), never into the checkout and
never into the binary:

```
$DATA_DIR/app-packages/
  applications/<id>/        the extracted package — exactly an applications/<id>/ directory
  meta/<id>.json      who uploaded it, when, from which archive
  staging/            half-written uploads; never read
```

Updating Remote replaces `/opt/remote.futrx` and the binary in it. It does not
touch `$DATA_DIR`. So an update replaces the program and its built-in catalog
and leaves every uploaded application in place — along with the instances
installed from it and their settings, which were already stored beside it under
`$DATA_DIR`.

Persisted packages first use the current strict schema and then, when needed,
a frozen pre-events `encoding/json` schema for ignored, case-aliased, and
response-only manifest fields. That fallback deliberately cannot activate
publishers or subscriptions that did not exist when the package was accepted.
Current semantic validation still runs, and Remote always recomputes derived
fields. Every new or replacement upload must satisfy the current strict
manifest decoder.

The layout is chosen so the directory **is** a catalog filesystem: `os.DirFS`
over `app-packages/` has the same `applications/<id>/` shape the embedded catalog
has, and loads through the same `loadApplication` the built-in one does. There is no
second loader to keep in step, and no validation a package can pass that a
built-in application would not.

## Marketplace releases

Reviewed applications are published from
[futrx-com/remote-applications](https://github.com/futrx-com/remote-applications).
Its release workflow signs an index of every published version, and Remote
verifies that index with the Ed25519 key compiled into the binary
([`marketplace/catalog.go`](../../../backend/internal/integration/marketplace/catalog.go)).

**Settings → Applications → Marketplace releases** lists the latest release of
each application, admin-only. **Add to catalog** and **Update** download that
release, check its SHA-256 against the signed index, and store it through the
same path and validation as an upload, so everything on this page applies to it.
**Update** is offered only when the stored version is an earlier release in the
index. When re-provisioning an installed copy to the current release failed, the
same action retries it without downloading again.

| Request | Does |
|---|---|
| `GET /api/applications/marketplace` | Lists each application's latest release, its local version, and whether it can be added or updated |
| `POST /api/applications/marketplace/{id}/{version}` | Adds or updates to `version`, which must be the latest release; the response is a package view with `upgraded[]` |

## What a package archive holds

A `.zip` of exactly what an `applications/<id>/` directory holds:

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
```

Both shapes are accepted: the files at the archive root, or inside a single
folder — which is what "compress this folder" produces on a desktop. macOS
bookkeeping (`__MACOSX/`, `.DS_Store`, `._*`) is ignored.

So any zip tool will do. For the host backend, Remote generates one module from
the `backend/` root and its child host packages, then builds `.` as the single
process; `backend/container/` is excluded from those source bytes and the host
build fingerprint. Module-control files (`go.mod`, `go.sum`, `go.work`, and
`go.work.sum`) are therefore refused in the host tree. Container-side Go ships
as ordinary source under `backend/container/`; Remote packs and builds it in
the target container. A root main package produces one binary named after the
application ID, while `cmd/<binary>/` produces one or more explicitly named
binaries. See
[Container-side Go programs](04-install-scripts.md#container-side-go-programs).
Legacy packages may still
carry `infra/payload.tar.gz`, which is extracted as it arrives.

`application.json` must set both `"id"` and `"version"`.

`"id"` has to be explicit here. A built-in application may omit it and inherit its
directory name; an uploaded one has no directory to inherit from until the id
is known, and deriving it from the uploaded filename would let the same package
install under two ids depending on what the browser called the file.

`"version"` is required of every application, built-in or uploaded, because it is
what decides whether a later upload re-runs the install script on copies people
already have. See
[17 — Versions and upgrades](17-versions-and-upgrades.md).

The id must match `^[a-z0-9][a-z0-9-]{0,63}$`. It becomes a directory name, a
URL path segment and a build directory, so anything that would need escaping
anywhere is refused once, at upload.

## What is refused

| Refused | Why |
|---|---|
| An id that a built-in application already uses | An upload may add an application, not redefine what `mysql` installs |
| An archive with no `application.json` | There is nothing to add |
| An `application.json` with no `version` | Without one, no later upload could ever upgrade it |
| A member path that escapes the application directory | The extractor never writes outside `applications/<id>/` |
| A symlink or special file | A package is regular files; a link is a way out of the directory |
| An archive over 64 MiB, unpacking over 192 MiB, or over 8192 files | Bounds what one request can make the server write |
| Anything `loadApplication` rejects | A package that would not have worked is refused at upload, not at install |

Nothing reaches the live catalog until the archive has been unpacked into a
staging directory *and* loaded by the validator. A refused upload leaves the
previous version of that package exactly as it was.

## Replacing and removing

Uploading again with the same id **replaces** the package. What that refreshes
on every upload, because none of it lives in a container:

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
Per-copy results come back on the upload response. This is the whole of
[17 — Versions and upgrades](17-versions-and-upgrades.md); read it before
publishing a second version of anything.

Removing a package that is still installed would leave those copies pointing at
a catalog entry that no longer exists, so a plain `DELETE` refuses — and names
every scope and project the app is installed in, rather than saying only that
it is in use.

Asking to **uninstall first** does the whole job in one request: every copy is
uninstalled, in every scope, and then the package is deleted. That is the
button the UI offers, after listing the copies it is about to take down —
because uninstalling a `service` deletes its container along with its data.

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
**skipped, not fatal**: the server starts, the built-in catalog is unaffected,
the package's files stay on disk, and the reason is reported next to it in
Settings → Applications so it can be re-uploaded or removed.

Refusing to boot over one administrator's file would turn a bad upload into an
outage. Deleting it silently would destroy the only copy.

**Superseded packages** are the one case that is not a breakage. A release may
build in an application people had been uploading — s3disk was uploaded before
it shipped in the binary. The upload is not refused, because it is already on
disk; it is shadowed. The built-in application is what the catalog serves, what the
installed copies run, and what a new install gets, while the stored files sit
inert with that reason beside them.

Removing them is then ordinary tidying: it is allowed even though the id is a
built-in one, and it does **not** ask to uninstall the copies listed under that
id, because those belong to the built-in application now and go on working once the
files are gone. Whether they are re-provisioned from the built-in source is the
usual `version` question — which is a reason for a release that builds an
application in to give it a version above the one it was distributing.

## Trust

**An uploaded package is server code.** Its `install.sh` runs as root inside a
container; its `ui/` runs on the main origin with the SPA's privileges; its
`backend/` is compiled and run as a child of the server process with the
server's privileges and the install's secrets.

That is why every route below is **admin-only** and why the ZIP is not a
sandbox. Uploading a package is the same act of trust as merging a directory
into `applications/` — see [13 — Security model](13-security-model.md). Upload
packages you wrote or audited.

## HTTP

All admin-only. See [12 — HTTP API](12-http-api.md) for the rest of the surface.

### `GET /api/applications/packages`

Every stored package, newest upload first. A package that failed to load is
listed with the reason in `error`; `installs[]` says where each one is
currently installed, which is what a caller needs before deciding to remove it.

```json
[
  {
    "id": "s3disk",
    "name": "s3disk",
    "version": "0.1.0",
    "filename": "s3disk.zip",
    "size": 150691,
    "sha256": "ad43ba10…",
    "uploadedAt": 1788630824,
    "uploadedBy": "admin@example.com",
    "installs": [
      { "instanceId": "a1b2", "name": "s3disk", "scope": "project",
        "projectId": "proj-7", "status": "running" }
    ]
  }
]
```

### `POST /api/applications/packages`

The archive, as `multipart/form-data` under the field **`package`**, or as a
raw request body. Returns `201` with the stored package, including `upgraded[]`
— the installed copies this upload re-provisioned because its `version` moved.

```bash
curl -X POST https://remote.example.com/api/applications/packages \
  -H 'Content-Type: application/zip' --data-binary @s3disk.zip
```

```json
{
  "id": "s3disk", "name": "s3disk", "version": "0.2.0",
  "upgraded": [
    { "instanceId": "a1b2", "name": "s3disk", "scope": "project",
      "projectId": "proj-7", "fromVersion": "0.1.0", "toVersion": "0.2.0" }
  ]
}
```

| Status | Meaning |
|---|---|
| `201` | Added or replaced |
| `400` | No archive in the request, or it exceeded the transport cap |
| `409` | The id belongs to a built-in application |
| `422` | The archive is not a usable package; the body says why |
| `503` | This server stores no packages |

### `DELETE /api/applications/packages/{id}[?uninstall=true]`

Removes a stored package. `uninstall=true` uninstalls every installed copy
first; without it a package that is still installed is refused, so a plain
delete can never destroy a database's container as a side effect of tidying the
catalog.

```json
{ "ok": true, "uninstalled": [ { "instanceId": "a1b2", "name": "s3disk",
  "scope": "project", "projectId": "proj-7", "status": "running" } ] }
```

| Status | Meaning |
|---|---|
| `200` | Removed; `uninstalled[]` lists the copies it took down |
| `404` | No package with that id |
| `409` | Still installed (the body names where), a copy could not be uninstalled, or the id is a built-in application |

## Catalog entries say where they came from

`GET /api/applications/catalog` stamps every entry with `source`:

```json
{ "id": "s3disk", "name": "s3disk", "source": "uploaded", … }
```

`builtin` or `uploaded`. It is decided by the registry; declaring `source` in
`application.json` is rejected, so a package cannot describe itself as built
in. The UI uses it to badge uploaded applications and to offer removing them.

## Web behavior

Uploaded packages follow the same project web-route validation as built-ins.
See [the focused guide](19-project-application-web-routes.md).

## Uninstall behavior

Uploaded packages must explicitly declare cleanup under `infra/` and include
the referenced file; adding a file alone does not enable cleanup.
See [the focused guide](21-application-uninstall-scripts.md).

## Json behavior

Uploaded packages use the same JSON/default-file validation as built-ins.
Include the UTF-8 default file under `infra/`; invalid defaults reject admission.
See [the focused guide](22-application-json-settings.md).

## Recovery behavior

Workspace upgrade recovery loads uploaded packages from the host package
store as well as the embedded catalog. Missing packages cannot be restored.
See [the focused guide](24-application-container-recovery.md).
