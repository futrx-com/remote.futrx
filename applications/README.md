# Applications

Remote ships no applications. Terminal, File Manager, Browser, Code Server,
Scheduled Tasks, Hello Remote, and every other installable application are
published from
[futrx-com/remote-applications](https://github.com/futrx-com/remote-applications)
and reach a server one way: an administrator adds a signed release from
**Settings → Applications → Marketplace releases**. The release lands in the
server's package store under `$DATA_DIR`, loads through the same validator, and
survives Remote updates. See
[Application packages](../docs/dev/installable-applications/16-uploaded-packages.md).

## Why this directory still exists

It is intentionally empty apart from this file, and it has to stay:

- [`../catalog.go`](../catalog.go) embeds it (`//go:embed applications`) in the
  `futrx.local/catalog` module. The loader still supports entries compiled into
  the binary; there are just none.
- The marketplace validates an application inside a Remote checkout:
  `tools/marketplace check <id>` copies it to `applications/<id>/` here, loads
  it with Remote's own registry, and runs `go vet` and `go test` for it in this
  module against [`backend/pkg/applicationtest`](../backend/pkg/applicationtest/catalog.go).
- It is where you try an application before it is released: put it in
  `applications/<id>/` of a local checkout, and that build compiles it in. Run
  it locally, or deploy the working tree to QA with `npm run qa:deploy-local`.

Do not commit applications here. Submit them to the marketplace instead.

## Publish or update an application

Follow the
[remote-applications README](https://github.com/futrx-com/remote-applications#readme):

1. Add the application under `applications/<first letter>/<id>/`, for example
   `applications/h/hello-remote/`. Change one application per pull request.
2. To update an application, change its files and bump `version` in
   `application.json`. A published version is immutable, and a new version is
   what re-provisions copies people already installed. See
   [Versions and upgrades](../docs/dev/installable-applications/17-versions-and-upgrades.md).
3. After review and merge, the release workflow publishes the version and
   signs the index. Administrators then see it, or an update to it, under
   **Marketplace releases**.

To run the same checks as the marketplace pull-request job, clone this
repository into `.core` of a remote-applications checkout and run
`tools/marketplace check <id>`.

## The format

An application is one directory. It can install software into a container,
contribute to the Remote interface from the browser, add a Go backend that runs
on the server, start and read agent turns, expose commands to agents, or any
combination. Agent capabilities are independent opt-ins in `application.json`;
workflow rules and persistent job state belong to the application.

```
<id>/
  README.md          application documentation
  application.json   metadata: id, name, version, scopes, env, service, port …
  infra/
    install.sh       optional idempotent installer, run as root in the container
  ui/                optional browser extension
    views/*.html
    style/*.css
    scripts/main.js
  backend/
    main.go          required host entry point and composition root
    api/             importable request-handling package
    lifecycle/       importable host package for publisher/subscriber behavior
    container/       Go source, compiled inside the target container
      main.go        one binary named after the application, or:
      cmd/my-agent/main.go
  skills/            optional project-agent skills
  tests/             optional catalog checks
```

Keep regular files at the application root limited to `README.md` and
`application.json`; the marketplace refuses anything else there. Put custom
provisioning files in `infra/`, the required host executable at
`backend/main.go`, importable host packages such as request handling in
`backend/api/` and event ownership in `backend/lifecycle/`, container programs
in `backend/container/`, and browser assets in `ui/`. Remote generates one host
Go module from the `backend/` root and its child host packages, then builds
`.`; `backend/container/` is excluded from that module. For container Go,
`cmd/` itself is optional: a root main package in `backend/container/` builds
one binary named after the application ID. Use
`backend/container/cmd/<binary>/` when naming a binary explicitly or installing
more than one. If `cmd/*` exists, the root is not built as an executable.

Everything is documented in
[`docs/dev/installable-applications/`](../docs/dev/installable-applications/README.md).

| I want to… | Read |
|---|---|
| Understand the system | [Overview](../docs/dev/installable-applications/01-overview.md) |
| Look up an `application.json` field | [application.json reference](../docs/dev/installable-applications/02-application-json.md) |
| Add a database or service | [Application capabilities](../docs/dev/installable-applications/03-application-capabilities.md), [Install scripts](../docs/dev/installable-applications/04-install-scripts.md) |
| Add a button or panel to the UI | [Tutorial](../docs/dev/installable-applications/07-tutorial-build-an-application.md), [Extension API](../docs/dev/installable-applications/06-extension-api.md) |
| Add a server-side feature in Go | [Application backends](../docs/dev/installable-applications/15-application-backends.md) |
| Start/read agent work or let agents call my app | [Application agent runtime](../docs/dev/installable-applications/25-application-agent-runtime.md) |
| Test it | [Testing](../docs/dev/installable-applications/11-testing.md) |
| Understand the trust model | [Security model](../docs/dev/installable-applications/13-security-model.md) |
| Ship a new version to people who already installed it | [Versions and upgrades](../docs/dev/installable-applications/17-versions-and-upgrades.md) |

## Catalog checks

Keep package checks in the application's `tests/` package, using
[`backend/pkg/applicationtest`](../backend/pkg/applicationtest/catalog.go):

- `Registry` loads and validates the catalog through Remote's loader.
- `BackendRoutes` builds and starts the generated host module, then compares its
  advertised routes with the application's expected contract. Every application
  with a host backend should include this check.
- `BuildContainer` extracts the generated install payload and builds a container
  command with Remote's pinned container Go toolchain. Call it for every command
  supplied by `backend/container/`. It does not run provisioning scripts.

`tools/marketplace check <id>` runs them. They verify package loading and
builds; testing installation, services, and browser interactions requires the
corresponding integration checks.

## Three things that surprise people

**Being in the catalog grants nothing.** An extension loads only after a user
installs the application — globally, or in a project they belong to — and only
while that instance is running. Stopping an app turns its UI off. See
[Scoping and visibility](../docs/dev/installable-applications/08-scoping-and-visibility.md).

**Extension code is frontend code.** It runs on the main origin with the SPA's
privileges. Adding a release is the trust decision, so a
new `ui/` deserves the same review as any change under `frontend/src`. See
[Security model](../docs/dev/installable-applications/13-security-model.md).

**Backend code is server code.** A `backend/` directory is compiled and run as a
child of the server process, with the server's privileges, and is handed the
install's secrets. It deserves the same review as any change under
`backend/internal/`. See [Security model](../docs/dev/installable-applications/13-security-model.md#application-backends).
