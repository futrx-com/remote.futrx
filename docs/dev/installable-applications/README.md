# Create apps for Remote

Remote by FutrX is an operating system for AI agents. An app adds a tool
to the workspace your team and its agents share. You can add a panel to
review reports, a command to search a collection, or a recurring check
that sends the results back to a chat.

Try an existing app in the [directory](https://remote.futrx.com/apps/).
To build your own, [create a private repository](https://remote.futrx.com/apps/create/)
and follow [Publish and update a Remote app](27-publishing.md) from the
first branch through review and future versions.

## Start here

| Your goal | What to add | Next step |
| --- | --- | --- |
| Show a button, panel or popup | A browser extension in `ui/` | [Make a chat action](07-tutorial-build-an-application.md) |
| Teach an agent how to use your tool | A skill under `skills/` | [Skills in the manifest guide](02-application-json.md#skills) |
| Run a program inside the project | A container program or an install script | [Install scripts](04-install-scripts.md) |
| Keep state or handle requests on the server | A Go program in `backend/` | [Application backends](15-application-backends.md) |
| Start work in a chat or let agents call your app | Opt into the relevant backend capabilities | [Agent runtime](25-application-agent-runtime.md) |
| Integrate a new native agent or protocol | A module in Remote itself | [Agent integrations](../agents/README.md) |

A weekly report app, for example, might use a panel to choose the schedule
and a backend to remember the next run. At the scheduled time the app
requests a turn in an existing chat. The selected agent works with the
project’s files and the team sees its answer in that chat. The app owns
the schedule and retries. Remote checks the owner’s current access.

## Try a working example

[Hello Remote](https://github.com/futrx-com/remote-applications/tree/main/applications/h/hello-remote)
shows how the browser, host backend, container and project skill work
together. Use a test project for your first run.

1. An administrator opens **Settings → Applications → Marketplace** and
   chooses **Add to server** for Hello Remote.
2. In your project, open **Applications → Available**, choose **Install in
   project** and confirm the settings.
3. Open Hello Remote from a chat and inspect the example. Follow
   [the manual checks](11-testing.md#manual-verification) to exercise
   its capabilities.

## All documents

### Design the app

- [Overview](01-overview.md) follows the package through installation.
- [Manifest reference](02-application-json.md) covers fields, defaults and validation.
- [Capabilities](03-application-capabilities.md) explains how files and options fit together.
- [Scope and visibility](08-scoping-and-visibility.md) determines where the app appears.
- [Security model](13-security-model.md) explains what reviewers and administrators trust.
- [Permissions](26-application-permissions.md) covers the actions your app can declare.

### Add a user interface

- [Tutorial](07-tutorial-build-an-application.md) walks through a complete extension.
- [Slots](05-slots.md) lists places to add a control or panel.
- [Extension API](06-extension-api.md) documents the browser’s `remote` object.
- [Styling and icons](09-styling-and-icons.md) covers both themes.
- [File openers](23-application-file-openers.md) connects a workspace file to an editor.

### Run services and work with agents

- [Install scripts](04-install-scripts.md) covers project setup and custom provisioning.
- [JSON settings](22-application-json-settings.md) explains structured installation input.
- [Host backends](15-application-backends.md) covers Go packages and requests.
- [HTTP API](12-http-api.md) describes routes, responses and authorization.
- [Event lifecycle](18-application-events.md) connects app backends.
- [Project web routes](19-project-application-web-routes.md) gives a service its own address.
- [Agent runtime](25-application-agent-runtime.md) covers turns, tools and recovery.

### Test, publish and maintain

- [Fixtures](10-fixtures.md) and [tests](11-testing.md) help verify the package.
- [Packages](16-uploaded-packages.md) follows an app from the marketplace to a server.
- [Versions and upgrades](17-versions-and-upgrades.md) explains what changes on update.
- [Container recovery](24-application-container-recovery.md) explains what Remote restores.
- [Uninstall scripts](21-application-uninstall-scripts.md) covers safe cleanup.
- [Troubleshooting](14-troubleshooting.md) starts from the symptom.

## Conventions in these documents

Submit changes in your private app repository under
`applications/<first character>/<id>/`. For a local test, use
`applications/<id>/` inside a Remote checkout. The
[embedded catalog](../../../catalog.go) includes that directory when
you compile the test server. Keep app source out of the core repository
when you submit your changes.

Other source paths are relative to the Remote repository root unless a
guide specifies a different working directory.
