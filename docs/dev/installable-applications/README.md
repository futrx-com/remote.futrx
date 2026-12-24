# Build an app for Remote

Add a button to a chat, run a command in a project or give an agent a tool.
Every app needs a Go backend on the server or a Go command in a container.
You can add a UI, skills and install scripts to either.

## Start here

Use Linux or WSL2 with Bash, Git, jq, tar, Go 1.25.13, Node.js 22 and npm.
Choose a permanent ID using lowercase letters, digits and dashes. This guide uses `greeter`.

| Distribution | Get your repository | How to ship |
| --- | --- | --- |
| Private | Select **Use this template** in the [public SDK](https://github.com/remote-futrx-apps/remote-app-sdk). Name the repository `remote-app-<id>`, for example `remote-app-greeter`. | [Upload a ZIP](07-publishing.md#install-a-private-build) to a server you administer. |
| Marketplace | Sign in at [Create an application](https://remote.futrx.com/apps/create/). Enter the name, ID and description. Accept the GitHub invitation. | [Publish a GitHub release](07-publishing.md#submit-to-the-marketplace) for FutrX review. |

If the portal shows **Check approval**, ask FutrX to approve your GitHub
username once, then select that button.

Clone the repository and start a feature branch from `main`.

```sh
git switch -c add-greeting
```

**Private template only.** Run this once with your app's ID, name and description.
Skip it if the Marketplace portal created your repository.

```sh
tools/start greeter "Greeter" "Greet the current user"
```

## Build your first app

1. Follow the [Greeter tutorial](01-tutorial.md) to add a chat button and a backend in `applications/g/greeter/`.
2. Run `tools/check` and `tools/dev check` from the repository root. [Both run locally](06-testing.md).
3. [Install privately or submit to the Marketplace](07-publishing.md).

Each app lives in `applications/<first character>/<id>/`. See the
[package layout](../../../backend/internal/modules/harness/service/provisioning/assets/skills/remote-application/references/capability-selection.md#package-boundaries) for where each file belongs.

## Work with an agent

Clone the app in a Remote project and try the built-in
[remote-application skill](../../../backend/internal/modules/harness/service/provisioning/assets/skills/remote-application/SKILL.md).

> Use the remote-application skill to add a greeting button to my app. Write tests and run the local checks. Stop before deploying or publishing.

## Where an app runs

A project install belongs to one project. A global install adds a copy to
each existing project by default. Set `globallyInstalledInsideContainers`
to `false` for one server-wide copy in a dedicated container.

A host backend runs with the server's privileges. UI code acts as the signed-in
user. Install scripts and container commands run inside the target container.

## Reference

- [Manifest and settings](02-application-json.md)
- [Buttons, panels and other UI extensions](03-ui-extensions.md)
- [Backends, commands and services](04-backends.md)
- [Agent tools, skills, events and permissions](05-agents-and-events.md)
- [Install and manage existing apps](../../01-overview/03-using-apps.md)
