# Applications

Remote ships without applications. An administrator adds a signed, compiled
package from **Settings → Applications → Marketplace**. Remote verifies the
catalog and archive and stores the package under `$DATA_DIR/app-packages`.
See [Application packages](../docs/dev/installable-applications/16-uploaded-packages.md)
for verification and the one-time upgrade from source packages.

## Why this directory still exists

[`catalog.go`](../catalog.go) embeds this directory in the catalog module.
Keep this README so the embed works. A local development build can include
an author fixture under `applications/<id>/`. Keep fixtures out of commits
and release builds.

## Publish or update an application

1. Work in the private `remote-app-<id>` repository. Store the source and
   tests under `applications/<first letter>/<id>/`.
2. Give each release a new `version` in `application.json`. Run `tools/check`
   in the app repository and open a pull request there. See
   [Testing](../docs/dev/installable-applications/11-testing.md).
3. Maintainers select the reviewed commit for the private marketplace build.
   After validation, they publish the compiled archives and signed catalog
   through [the distribution repository](https://github.com/futrx-com/remote-applications).
   Keep source and build inputs private.
4. Administrators can add the package or apply an offered update. See
   [Versions and upgrades](../docs/dev/installable-applications/17-versions-and-upgrades.md).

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

`tools/check` runs them. They verify package loading and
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
