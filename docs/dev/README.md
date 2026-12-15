# Extend Remote

Start with what a person or agent needs to do in a project. An app can add a tool that works with agents you already run. An agent integration teaches Remote to start, authenticate and manage another agent program.

| What you want to add | Where to start |
| --- | --- |
| A tool that already exists, such as a browser or scheduler | [Add apps to a project](../01-overview/03-using-apps.md) |
| A button, panel, skill or background service for your team | [Create an app](installable-applications/README.md) |
| Another agent program in the chat picker | [Add an agent](agents/07-adding-an-agent.md) |
| A model from a supported provider using Claude Code or Codex | [Connect an API key in Settings](../02-user-guide/10-global-settings-users-providers.md#use-an-api-key-with-claude-code-or-codex) |

## Make your first app

Suppose a studio wants to check course availability before drafting a newsletter. Start with a button that shows the workshop list in the project. Let a teammate try it before giving the agent access to the booking system.

1. Look at [Hello Remote](https://github.com/futrx-com/remote-applications/tree/main/applications/h/hello-remote) and the [manifest reference](installable-applications/02-application-json.md).
2. Follow the [chat action tutorial](installable-applications/07-tutorial-build-an-application.md) to add a button and choose [where it appears](installable-applications/05-slots.md).
3. Add a [backend](installable-applications/15-application-backends.md) if the app needs to call another service. Keep that service’s credentials out of the browser. Review [which permissions to request](installable-applications/26-application-permissions.md).
4. [Test the app](installable-applications/11-testing.md) in a project with sample data. Check what the administrator, project member and agent can each see and do.

For a recurring check, see how [Scheduled Tasks](https://github.com/futrx-com/remote-applications/tree/main/applications/s/scheduled-tasks) uses the [agent runtime](installable-applications/25-application-agent-runtime.md) to send work to a chat.

## Work on Remote itself

Use the [system overview](../01-overview/01-system-overview.md) to follow a request from a browser to a project. Then pick the part of the server you need.

- [How agents start and return results](agents/README.md)
- [How Remote checks permissions](permissions.md)
- [Where conversations live](conversation-storage.md)
- [How a notification reaches a device](push-notifications/README.md)

Remote and its apps have separate public repositories. Use [Remote](https://github.com/futrx-com/remote.futrx) for the platform and [Remote Applications](https://github.com/futrx-com/remote-applications) for marketplace examples. Check the [release notes](https://github.com/futrx-com/remote.futrx/releases) when targeting an installed version.
