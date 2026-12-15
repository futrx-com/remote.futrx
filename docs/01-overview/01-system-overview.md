# System overview

Remote runs on a Linux server you control. People work in a browser. The server checks access, runs agents, stores conversations and connects each project to its own workspace.

Start with [How projects work](00-philosophy.md) for the practical differences between projects, chats, apps and agents.

## Runtime architecture

```mermaid
flowchart TD
    Devices["Team on laptops and phones"] -->|HTTPS| Caddy["Caddy"]
    Caddy --> Server["Remote server"]
    Server --> Storage["Conversations and server settings"]
    Server --> LXD["LXD"]
    LXD --> A["Project A"]
    LXD --> B["Project B"]
    A --> Files["Workspace and agent homes"]
    A --> Agent["Agent program"]
    A --> Tools["Apps and running sites"]
    Agent --> Provider["AI provider"]
```

| Component | Responsibility |
| --- | --- |
| Browser | Shows chats, files, tools and settings. It reconnects to receive new work. |
| Caddy | Handles HTTPS, routes requests to Remote and forwards authorized requests to project sites. |
| Remote server | A Go process serves the web interface, checks identity and permissions, coordinates runs and exposes the API. |
| LXD | Starts and manages a separate unprivileged Linux container for each project. |
| Agent integration | Prepares the selected program and account, starts or resumes work and translates the program’s output for Remote. |
| Apps | Add panels, services, skills or tools. An installed app can have a server component as well as a project component. |

## Follow a request

Suppose you ask an agent to turn a spreadsheet into a chart.

1. In a project chat, the browser sends the request to Remote. The server checks your session and access to the project.
2. Remote records the request and coordinates work for that chat. A message can wait for an earlier run or for a shared account.
3. The selected [agent integration](../dev/agents/README.md) prepares the project, working directory, account and supported tools. The agent runs inside the project and can read the spreadsheet.
4. The integration sends progress back as events. The server stores the conversation and streams changes to connected browsers.
5. The agent writes the chart to the project workspace. A teammate can open the same file in File Manager or use it from another chat.

A project can have several chats. One active run per chat protects the order of its conversation. Separate chats can still change the same files. Runs that share a subscription account can wait even when they belong to different projects.

[Scheduled Tasks](../02-workspaces/06-scheduled-tasks.md) is an optional app. It tracks when work is due and uses the [application agent runtime](../dev/installable-applications/25-application-agent-runtime.md) to request a turn in the original chat. The app’s schedule and the chat’s conversation have separate lifetimes.

## Where the data lives

| Data | Location and lifetime |
| --- | --- |
| Chat messages, events and branches | Remote stores conversations in SQLite on the server. Use the [conversation backup procedure](../dev/conversation-storage.md#backup-recovery-and-rollback) to include recent writes. |
| Files created for a project | The host mounts the project workspace at `/workspace` inside the container. It survives routine replacement. |
| Agent state | Remote mounts durable, project-specific homes. The selected agent determines where sessions and preferences live. |
| Accounts and secrets | The server manages account access and project secrets. Runs receive applicable credentials. Managed project secrets can also appear in `/workspace/.env`. |
| Apps | Each app defines its own persistent data and services. Check its guide before removing it. |
| Running processes | These use server resources and can stop when a container or server restarts. Keep setup instructions and important files in the workspace. |

A complete recovery plan covers the conversation database, server configuration, project data, agent homes and application state. See [Deployment and operations](../04-operations/09-deployment-and-operations.md).

## What connects to what

- **Workspace updates.** The sidebar gets a snapshot and live changes at `/ws/workspace`. Remote checks which project and chat updates a user can see. A chat has its own stream of events. See [API and realtime](../03-platform/08-api-and-realtime.md).
- **Project previews.** A site running on a project port can open at an address such as `weekly-brief--3000.dev.remote.example.com`. A temporary public link can give someone access to one preview. See [Previews and Browser](../03-platform/06-previews-and-browser.md).
- **Installed apps.** Some add a drawer inside the chat. Others open at a dedicated address such as `<label>--<project>.remote.example.com`. [Application web routes](../dev/installable-applications/19-project-application-web-routes.md) explains the checks for those requests.
- **External services.** An agent can send requests to its AI provider and use tools or accounts available to the project. Self-hosting gives you control over the server. Review your providers’ data policies before sending sensitive work.

## Important boundaries

Projects share a host kernel and can use shared network infrastructure. Server administrators are trusted. A loose chat runs outside the project boundary. Before accepting work from unrelated groups, review [the threat model](../threat-model.md) and [known limitations](../known-limitations.md).

For implementation details, see [permissions](../dev/permissions.md), [project lifecycle](../02-workspaces/03-projects-and-containers.md), [agent authentication](../dev/agents/04-authentication-and-access.md) and [frontend state](../03-platform/07-data-and-frontend-state.md).

## Code map

- [Web application](https://github.com/futrx-com/remote.futrx/blob/main/frontend/src/App.tsx)
- [Server composition](https://github.com/futrx-com/remote.futrx/blob/main/backend/cmd/remote/composition.go)
- [Backend modules](https://github.com/futrx-com/remote.futrx/tree/main/backend/internal/modules)
- [Container services](https://github.com/futrx-com/remote.futrx/blob/main/backend/cmd/internal/containerstack/stack.go)
- [HTTPS routing](https://github.com/futrx-com/remote.futrx/blob/main/backend/cmd/infra/templates/Caddyfile.tmpl)
