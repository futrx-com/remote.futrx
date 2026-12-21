# Build apps for Remote

This guide shows you how to build an app that adds buttons, panels, server code, container software or agent tools to Remote.

To use apps rather than build them, see [Using apps](../../01-overview/03-using-apps.md).

## What an app is

An app is one directory with an `application.json` manifest. It can:

- add buttons, popups and panes to the Remote interface (`ui/`);
- run a Go backend on the Remote server (`backend/main.go`);
- install a command, a service or other software in a container (`backend/container/`, `infra/`, `service`);
- give agents skills and tools (`skills/`, backend options).

Use any mix. Remote infers what an app does from its files.

Each app lives in its own private `remote-app-<id>` repository. Create one at [Create an application](https://remote.futrx.com/apps/create/), then follow the [tutorial](01-tutorial.md).

## Layout

```text
applications/<first letter>/<id>/
  application.json        manifest
  README.md               install, use and removal notes
  ui/                     browser extension
    scripts/main.js       entry module
    style/*.css           stylesheets, loaded automatically
    views/*.html          HTML fragments
    assets/               icons and images
  backend/
    main.go               host backend, runs on the Remote server
    internal/<domain>/    its packages
    container/cmd/<name>/main.go   command installed in the container
  infra/
    install.sh            custom provisioning, run as root in the container
    uninstall.sh          removes what install.sh created
  skills/<name>/SKILL.md  agent skills published into the project
  tests/                  Go and UI tests
```

Leave out the folders you don't use. Only `application.json` and `README.md` may sit as files at the root.

## Where an app runs

`scopes` says where an app can be installed: `project`, `global` or both. A project install runs in that project's container, and its UI shows only while someone works in that project. Only administrators install globally. By default this adds a project copy to every existing project. With `"globallyInstalledInsideContainers": false`, it creates one server-wide copy in a dedicated container whose UI shows everywhere. UI loads only while the installed copy is running.

## Trust model

- FutrX checks and approves each release, builds it and signs the marketplace catalog. Remote ships without apps. An administrator adds signed packages from **Settings → Applications → Marketplace**, and Remote checks each program's hash before running it.
- FutrX can [block a release](07-publishing.md#blocked-releases) later. Servers then stop it and refuse to start it.
- With Developer Mode on, an administrator can also upload [private apps](07-publishing.md#private-apps). They are unsigned, and nobody but that administrator reviews them.
- UI code runs in the Remote page as the signed-in user. It can call any Remote API that user can. There is no sandbox.
- A host backend runs on the server with the server's privileges. It receives the installed copy's settings, including secrets, and a private data directory. It never sees the user's cookies. Remote names the caller in `Request.Caller`.
- Install scripts and container commands run inside the target container.

## Pages

1. **Overview** (this page): what an app is, its layout and the trust model.
2. [Tutorial](01-tutorial.md): build an app with a button, a popup and a backend.
3. [application.json](02-application-json.md): manifest fields and validation rules.
4. [UI extensions](03-ui-extensions.md): the `remote` object, slots, popups, drawers, styling and icons.
5. [Backends](04-backends.md): host backend, container programs, install scripts, web routes and recovery.
6. [Agents and events](05-agents-and-events.md): agent turns and tools, events, permissions and skills.
7. [Testing](06-testing.md): `tools/check`, tests, previews and troubleshooting.
8. [Publishing](07-publishing.md): your repository, releases, versions, blocked releases and private apps.
