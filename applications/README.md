# Applications

Remote ships without applications. An administrator adds signed, compiled
packages from **Settings → Applications → Marketplace**. Remote verifies the
catalog and the archive and stores the package under `$DATA_DIR/app-packages`.

## Why this directory exists

[`catalog.go`](../catalog.go) embeds this directory in the catalog module. Keep
this README so the embed works. Application source does not live here: each
application has its own private `remote-app-<id>` repository.

## Build an application

| I want to… | Read |
|---|---|
| Understand what an application is | [Overview](../docs/dev/installable-applications/README.md) |
| Build a first application | [Tutorial](../docs/dev/installable-applications/01-tutorial.md) |
| Look up an `application.json` field | [application.json](../docs/dev/installable-applications/02-application-json.md) |
| Add a button, panel or file opener | [UI extensions](../docs/dev/installable-applications/03-ui-extensions.md) |
| Run Go on the host or software in the container | [Backends](../docs/dev/installable-applications/04-backends.md) |
| Start agent work, give agents tools, or use events | [Agents and events](../docs/dev/installable-applications/05-agents-and-events.md) |
| Test it | [Testing](../docs/dev/installable-applications/06-testing.md) |
| Publish it or ship a new version | [Publishing](../docs/dev/installable-applications/07-publishing.md) |
