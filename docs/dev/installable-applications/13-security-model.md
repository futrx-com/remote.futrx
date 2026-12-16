# Security model

Before approving an app for a shared server, review its browser code,
its host process and everything it can run inside a project. Check where
data goes, which people can trigger each action and what happens when
access changes. Pay special attention to scheduled work and stored results.

Use [app permissions](26-application-permissions.md) to limit actions.
Granting a small set of actions still requires you to trust the package’s
code.

## Review code before admitting a package

Extension code runs **on the main origin with the same privileges as the SPA**.
There is no sandbox, and none is implied. A `ui/` directory can:

- read and write the DOM of the whole application;
- call any Remote API endpoint as the signed-in user;
- read `localStorage`, and anything else same-origin JavaScript can reach.

What it cannot do is get there without trusted package admission. Remote
ships no applications; each one is a marketplace release, reviewed in a pull
request in the [private app repository](27-publishing.md), published in a signed index, and
added to a server only by an administrator, an account that is already allowed
to install server-wide infrastructure and admit application code. Assets
compiled into a local or QA build by `//go:embed` come from that build. Someone
who can add a `ui/` directory there can already ship arbitrary frontend code by
editing `frontend/src`; an administrator adding a release is making the same
trust decision at runtime.

**Therefore: review a `ui/` change in a marketplace pull request exactly as any
other frontend change, and add only releases you trust.** That is the
control. Reviewing an application's
`infra/install.sh` carefully while skimming its `ui/` gets the risk backwards — the
script runs in a disposable container, the extension runs in the user's
session.

## What is enforced, and where

| Property | Enforced by | Notes |
|---|---|---|
| Only validated catalog applications exist | embedded catalog or an admin-only marketplace release through `Registry` | No loose runtime source directory, unvalidated package path, or upload route |
| A malformed application cannot enter the catalog | `registry.go:validate`, `registry_ui.go:loadApplicationUI` | Fails the marketplace check, compiled-in startup/tests, or storing the release |
| Assets stay inside one application's `ui/` | `registry.go:cleanUIPath` | The only path out of the package |
| Only signed-in users fetch assets | `internal/modules/applications/transport/handler.go` | Same gate as the catalog |
| Responses are not sniffable | `Content-Type` from extension + `nosniff` | Types are pinned, never guessed |
| Uninstalled extensions do not load | `Service.UIExtensions` | Installation is the gate |
| Project extensions stay in their project | `ExtensionRegistry.isInScope` | Frontend, per contribution, per render |
| A project you cannot see never reaches you | `ListVisible(email, isAdmin)` | Backend; the frontend never sees those entries |
| Global app management is admin-only | `requireAdmin` | Server-wide infrastructure |
| A project member cannot touch another project's app | `ensureProject` | Ownership re-checked per request |
| Secrets are not echoed to the UI | `View` / `envPublic` | Secret env values are redacted outside the credentials route |
| Only validated catalog source becomes a backend | `registry_backend.go` for compiled-in applications and stored packages | the `backend/` root must be `package main`; child host packages share Remote's generated module; host `go.mod`, `go.sum`, `go.work`, and `go.work.sum` files are refused; `backend/container/` is excluded |
| A backend cannot act as its caller | `internal/modules/applications/transport/backend.go:forwardableHeaders` | `Cookie` and `Authorization` are withheld; the caller is supplied separately |
| A backend's caller cannot be forged | `internal/modules/applications/service/service.go:CallBackend` | `Request.Caller` is overwritten with the session's identity |
| A stopped app's backend is unreachable | `Service.backendSpec` | `409` rather than a silent start |
| An admin-only backend stays admin-only | `ApplicationBackend.Audience` + the service | Enforced before the process is reached |
| A backend cannot write the session | `writeBackendResponse` | `Set-Cookie` is dropped; every response is `nosniff` |

## Application backends

A backend is Go source from the catalog, compiled by the server and run as a
**child of the server process**. That is a bigger capability than a `ui/`
directory, and it is worth being explicit about it.

### What a backend can do

- Everything the server process can: the filesystem, the network, `exec`.
  On a normal installation the server runs as root, so a backend does too.
- Read the instance's resolved environment, **including the secrets its own
  install script generated** — a database backend needs the password.
- Keep state, in memory and in the per-instance `DataDir` the host gives it.

There is no sandbox around it, and none is implied. A backend is not
less-trusted code running under supervision; it is server code with a process
boundary, and the boundary exists for *robustness* — a panicking or hanging
backend costs one call — not for containment.

### What admits it

The same authority boundary as a `ui/`: **marketplace review plus an
administrator adding the release**, or the build. A release's backend source
passes the same validator before it joins the live catalog; compiled-in backend
source arrives through a commit and `//go:embed`. There is no loose runtime backend directory.

**Therefore: review a new or edited `backend/` exactly as you would review
`internal/`.** It is not "an app's config", it is server code that will run
with the server's privileges. Reviewing an application's `infra/install.sh` carefully while
skimming its `backend/` gets the risk backwards twice over: the script runs in a
disposable container, the extension runs in the user's session, and the backend
runs on the host.

### What the platform does enforce

Between a browser and a backend, the platform guarantees three things:

| Guarantee | Why it matters |
|---|---|
| `Request.Caller` is the session's identity, overwritten server-side | A backend can authorize callers, because the browser cannot lie about who it is |
| `Cookie` and `Authorization` are never forwarded | A backend is told who is asking without being handed the means to become them |
| `access: "admin"` is checked before the process is reached | An application can keep its backend off non-admin sessions without writing the check itself |

Everything finer — which caller may do which thing — is the backend's own job.
A backend that ignores `Request.Caller` is as open as its `access` level, which
for the default `registered` means every signed-in user.

### Reviewing a backend

- **Does it authorize?** If any route does something not every signed-in user
  should be able to do, it must check `request.Caller` itself.
- **Does it start agent work?** Capture the owner from `Request.Caller` when
  accepting work, and persist that attribution with the request ID. Do not
  accept a browser-supplied owner or administrator role as authority.
- **Does it expose agent commands?** Check Remote-stamped `Request.Agent` and
  `Request.Caller` before interpreting the application's own context or
  allowing a mutation. Background turns should receive only the actions their
  workflow needs.
- **What does it do with `Instance.Env`?** Those are real secrets. Using them
  is the point; returning them to a browser is a decision, and
  `backend-playground` shows the pattern — redact by caller.
- **Does it `exec` anything built from a request?** Command injection here is
  command injection as root.
- **Does it write outside `DataDir`?** `DataDir` is the storage the platform
  manages and cleans up. Anything else is unmanaged state on the host.
- **Does it reach the network?** Same exfiltration surface as a `ui/`, with
  more to exfiltrate and no browser between it and the internet.

### What a backend does not get

- **An OS sandbox.** Event declarations and agent opt-ins constrain the
  supported runtime APIs, alongside package admission and `access`. They do
  not sandbox a backend's filesystem, network, or process access.
- **A resource limit.** No cgroup, no memory cap, no CPU share. A backend that
  allocates without bound affects the host.
- **A supply chain.** Backends may import only the standard library and this
  SDK, pinned to the versions the server itself was built with. That is a
  deliberate limitation rather than a solved problem: adding third-party
  modules to backend builds would need an answer to provenance first.

If package admission is ever widened beyond administrators, none of this is
adequate — see below. Admitting a backend is strictly harder than admitting a
UI because it runs with the server's privileges.

## Backend event security

Manifest event declarations constrain routing; they do not make an application
backend untrusted code safe. The backend still has all server-process authority
described above.

| Guarantee | Boundary |
|---|---|
| A backend may publish only a manifest-declared local publisher, event, and version | Host validates every `Publication` before dispatch |
| A backend cannot forge its event identity | Host stamps application ID, instance ID, scope, project ID, and canonical publisher |
| One package cannot claim another package's namespace | Application publishers are canonicalized as `applications.<application-id>.<local-publisher>`; `remote` and `applications` are reserved local prefixes |
| A project-origin event cannot escape its project | Only project-scoped subscribers in the same project are eligible; global subscriber instances do not receive it |
| A malformed or oversized payload is rejected | Payload must be a non-null JSON object of at most 64 KiB |

There are three important non-guarantees:

- **`OnEvent` is machine-to-machine.** It has no signed-in user and no
  `Request.Caller`. The manifest backend `access` setting authorizes browser
  and agent tool calls; it does not restrict event delivery. A handler must
  base its decision on the declared publisher, host-stamped source, scope, and
  validated payload rather than inventing a user identity.
- **Custom payloads are not redacted.** Remote validates their shape and size
  but does not understand their fields, remove passwords, or filter values for
  individual recipients. A publisher must never include a secret it does not
  intend every scope-eligible subscriber to receive. Subscribers must treat
  payload data as untrusted even though source identity is trusted.
- **Delivery is not an authorization acknowledgement.** Publish acceptance
  does not wait for consumers. Handler failures and timeouts cannot fail the
  publication or prevent later recipients; a timeout does terminate that
  subscriber process and may interrupt its concurrent calls. Events are not
  persisted or replayed.

Review an event-capable backend for both sides: what data it publishes and
whether every possible scope-eligible recipient may see it; then how it
validates publisher, name, version, and payload before acting. Event behavior
belongs in the importable `backend/lifecycle/` owner, but it runs with the
`backend/` executable in the same unsandboxed process and has the same authority. The
full routing contract is
[18 — Backend event lifecycle](18-application-events.md).

## Path traversal

`Registry.UIAsset` is the only way `ui/` bytes leave the integration package,
and it is where traversal stops:

```go
func (r *Registry) UIAsset(applicationID, assetPath string) ([]byte, bool)
```

It rejects an unknown application, an application with no `ui/`, an empty or absolute path,
anything containing a backslash, and any path that resolves outside the application's
own `ui/` after cleaning. Both `..` and percent-encoded `%2e%2e` are covered,
because the check runs on the decoded, cleaned path.

Verified requests, all `404`:

```
/api/applications/catalog/mysql/ui/../infra/install.sh
/api/applications/catalog/mysql/ui/../../redis/infra/install.sh
/api/applications/catalog/mysql/ui/%2e%2e/infra/install.sh
/api/applications/catalog/mysql/ui/..%2finfra/install.sh
/api/applications/catalog/redis/ui/scripts/main.js      (redis ships no ui/)
```

Pinned by `registry_test.go:TestCleanUIPath` and `TestRegistryUIAsset`, and
re-checked at runtime by the `ui-playground` self-test.

## Serving HTML same-origin

Views are served as `text/html` on the application's own origin, so a view is
in principle a same-origin page. This is acceptable only because admission is
trusted: those bytes were either compiled into the binary by its builder or
added by an administrator as a reviewed marketplace release. It would not be a
safe model for packages from untrusted authors.

## Two flavours of "safe"

The extension system is carefully **robust**: a throwing entry module, render,
predicate, or click handler is caught, and costs one extension its own UI.

That is not a security boundary. A malicious extension does not need to throw —
it can simply do the harmful thing correctly. Robustness protects against bugs;
the builder/administrator admission boundary protects against malice.

## Runtime-installable applications: marketplace releases

Applications are installable at runtime only as marketplace releases — see
[16 — Application packages](16-uploaded-packages.md). That does not weaken the
model above, because it does not widen who may add code. It moves the boundary
from *the build* to *marketplace review and the administrator*, and nowhere
further:

- **Admin-only.** Every marketplace and package route requires an
  administrator. The same account can already install a global application,
  change the base image, and run an install script as root in a container.
  Adding a release is inside that authority, not beyond it. There is no upload
  route.
- **Reviewed and signed.** A release is built from a merged pull request. Remote
  verifies the release index against the Ed25519 key compiled into the binary
  and refuses an archive whose SHA-256 differs from the index.
- **Same validator.** A release loads through the same `loadApplication` the
  embedded catalog does. There is no path a package can take that a
  compiled-in application cannot.
- **Same privileges, and no more.** The `ui/` runs on the main origin, the
  `backend/` runs as a child of the server, `infra/install.sh` runs as root in a
  container. Exactly as they do for a compiled-in application.
- **No reserved id may be taken.** A stored package cannot take over the id of
  an application compiled into the binary unless it is a marketplace release
  that names the compiled-in version as one it replaces.
- **Earlier uploads.** Packages an administrator uploaded before uploads were
  removed were admitted without review or signature. They stay until removed.
- **The extractor is the one new attack surface.** It refuses escaping paths,
  symlinks and special files. It checks available disk space before extraction
  and writes regular files with mode 0600. Everything lands under `$DATA_DIR/app-packages/applications/<id>/`.

**Adding a release is an act of trust identical to merging a directory into
`applications/`.** Review one the same way — the checklist below applies unchanged,
and `backend/` gets the [Application backends](#application-backends) checklist too.

What is still *not* there, and what it would take to let non-administrators
install extensions or to accept packages from an untrusted registry:

- **Isolation.** An iframe on a separate origin with a `postMessage` bridge,
  rather than direct DOM and `fetch` access. Slots would post render intents
  instead of receiving elements.
- **A complete capability model.** Part of it now exists. An application can
  declare permissions in `application.json`. Remote registers them as
  `app.<id>.*` keys that administrators grant or deny, gates opening the
  application with the reserved `project-use` and `platform-use` actions, and
  tells the backend which of its own actions the caller holds. See
  [26 — Application permissions](26-application-permissions.md). Still missing:
  - consent before a marketplace download, because the signed index does not
    carry `permissions` yet;
  - batched evaluation, because each backend call evaluates one key per
    declared action against freshly loaded policy;
  - a smaller audit volume, because every proxied request to a gated
    application writes an `application.open` entry;
  - any limit on what an extension's code can do once it is allowed to run.
    Permissions decide who may use an application, not what its code may
    reach.
- **CSP.** A policy that stops an extension reaching arbitrary third-party
  origins.
- **Authorship.** The signed index proves a release is what the marketplace
  published, not who wrote it; that rests on the marketplace's review.

Do not widen who may add applications, or accept releases from another
registry, without them.

## Reviewing an extension

A checklist for reviewing a `ui/` directory:

- **`innerHTML` with interpolated data.** Views are static markup, but anything
  built from API responses or user input needs escaping. `ui-playground` has an
  `escapeHtml` helper for exactly this.
- **Where does it send data?** `fetch` to anything not same-origin is
  exfiltration surface. There is no CSP stopping it.
- **What does it read?** Credentials endpoints return real passwords. An
  extension reading them is legitimate (MySQL's does) — but it should display
  them, not transmit them.
- **Does it touch the app's DOM outside its host elements?** Unsupported, will
  break, and may be doing something it should not.
- **Does the install scope match the intent?** A backend meant for one project
  should not be documented as a global install.
- **Does it ship a `backend/`?** Then review that too, against the checklist in
  [Application backends](#application-backends) above — it is server code, not frontend
  code.

## Related

- [12 — HTTP API](12-http-api.md) — the authorization of each endpoint.
- [08 — Scoping and visibility](08-scoping-and-visibility.md) — who sees what.
- The platform-wide [threat model](../../threat-model.md) — the
  boundaries this sits inside.

## Project application web content

`web.port` serves container HTTP content on a separate origin per application and project:
`https://<web.subdomain>--<project-slug>.<public-host>/`. The main-origin
`/apps/<project-slug>/<application-id>/` URL only redirects after authorizing
the caller. Each application-host request verifies a registered session,
project visibility, a running installation and the current catalog declaration.
The manifest selects the upstream port. The host backend's `backend.access`
policy does not apply here; requests do not start stopped apps.

Host dispatch occurs before the platform router. Even `/api`, `/auth`, and
`/internal` on an app hostname reach only that application's upstream. Unknown
or malformed app hostnames cannot fall through to Remote's UI or APIs. Applications
keep their manifest-label/project origin across reinstallation, including existing
browser storage and service workers.
Uninstalling the server application does not clear that browser state.

The existing `HttpOnly` platform session cookie is still domain-scoped for
Remote's subdomains. The gateway validates it but removes all cookies and
`Authorization` before the container, and strips upstream `Set-Cookie` and
`Clear-Site-Data`. JavaScript cannot read the HttpOnly cookie. Cookie filtering
alone does not stop the browser from attaching it to requests to Remote, so
Origin and Fetch Metadata checks also reject cross-origin API reads, writes,
forms and WebSockets. Safe login and launch navigation remains allowed. Remote's
main UI rejects cross-origin framing, separates opener windows, and requests
origin-keyed agent clusters. App responses request origin-keyed clusters too.

These checks use browser-controlled headers. Non-browser clients without
Origin/Fetch Metadata remain supported and still need authentication and
endpoint authorization. Browsers must support Fetch Metadata for the full
navigation/subresource protection; WebSocket Origin checks apply independently.
This is browser-origin isolation, not OS isolation. Admitted UI extensions
still execute inside Remote's UI, host backends remain privileged, and project
services retain the project's existing container permissions. Continue to
admit packages only from trusted, vetted sources.

The share service rejects ports declared by **any** catalog application's
`web.port`, irrespective of installation in the requested project. It checks
the current catalog during share creation and validation, so a newly reserved
port also invalidates existing anonymous grants. This adds to the existing
browser/IDE/DevTools reservations while the built-in IDE remains present.
It does not block authenticated previews. Direct container-to-container
connections are blocked separately: project containers' ports on the shared
LXD bridge are isolated from one another.

An uninstall script runs as root in the project container and may remove
persistent files; review its exact deletion scope and its use during failed
install Retry. `secret: true` hides stored env values in ordinary instance
views, but JSON install editors display values and `defaultFile` contents
become catalog defaults. Package defaults must not contain real credentials.

## Agent runtime capabilities

Backend `agentTurns` and `agentTools` flags are independent opt-ins and default
to `false`. `background` controls backend recovery and does not grant agent
authority by itself.

| Runtime guarantee | Boundary |
|---|---|
| Start/read require a running, opted-in installation and the captured owner's current registration and chat/project access | Authority is checked for each SDK call; a project installation is confined to its project |
| Receipts and reads belong to one installation | A request ID cannot read another installation's work or an arbitrary chat turn |
| Tool grants cover eligible running installations with the current backend audience | Interactive grants cover global/same-project copies; application-started turns can reach only their own installation |
| Agent context is stamped by Remote | `Request.Agent` is cleared on browser calls; its background request ID and context come from accepted execution input |
| Grants expire and are revocable | Four-hour expiry, revocation when the provider run ends, and current owner/installation checks on use |

Applications enforce their own route permissions using `Request.Caller` and
`Request.Agent`. Core treats the application's context as opaque JSON; it does
not recognize task IDs, completion commands, or workflow permission scopes.

These controls prevent caller/context forgery through the supported API. They
do not sandbox admitted host backend code, which supplies the owner it captured
when accepting work. Review that attribution and the application's tool routes.
See [25 — Application agent runtime](25-application-agent-runtime.md).
