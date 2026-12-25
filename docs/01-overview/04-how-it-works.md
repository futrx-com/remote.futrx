# How Remote works

This page explains the parts of Remote, where your work is stored, and who can see it.

```mermaid
flowchart LR
    You["You, on your device"] --> Host["Remote host<br>sign-in, routing, lifecycle"]
    Host --> A["Project A container<br>files, agents, apps"]
    Host --> B["Project B container<br>files, agents, apps"]
```

## The host

Remote runs on one Linux server, the host. The host runs Remote, handles sign-in and permissions, and routes each request. It also starts, stops and replaces project containers. Chats, settings and secrets are stored on the host, not in the containers.

The admin signs in with an email and password. Other people sign in with Google after an admin adds them in **Settings → Users**.

## Projects

Each project gets its own unprivileged LXC container. It works like a full Linux computer: agents can install packages, run servers and use Git inside it. Containers are kept apart from each other, but they share the host's kernel.

The project's files are in `/workspace`. They are stored on the host and mounted into the container. Admins can set CPU, memory and disk limits for each project.

## Agents and accounts

An agent, which Remote calls a harness, is a coding tool such as Claude Code, Codex, Kimi, OpenCode or Antigravity. You can also run Claude Code or Codex with another provider's models and your own API key.

You connect agent accounts in **Settings → Harnesses**. When you send a prompt, Remote copies the login into the project's container and runs the agent there, in `/workspace`. The run happens on the server, so it keeps going when you close Remote on your device.

## Apps

Tools such as the browser, terminal and Git history are apps that you install in a project. See [Use apps](03-using-apps.md).

## Previews and URLs

When an app in a project listens on a port, you can open it at `https://<project>--<port>.dev.<your-host>`. Some installed apps open at `https://<app>--<project>.<your-host>`. Only signed-in users with access to the project can open these addresses. To show an app to someone else, create a public link that expires. See [Previews](../02-user-guide/04-previews.md).

## What is kept

You can restart a project's container from the project's settings. Remote replaces containers during some Remote updates.

| | After a restart | After a replacement |
| --- | --- | --- |
| Files in `/workspace` | Kept | Kept |
| Agent logins and agent state | Kept | Kept |
| Chats, settings and secrets | Kept | Kept |
| Installed apps | Kept | Installed again |
| Packages installed outside `/workspace` | Kept | Lost |
| Running programs, such as dev servers | Stopped | Stopped |

To get your tools back after a replacement, put the install commands in `/workspace/setup.sh`. Remote runs it in each new container.

Kept data is not a backup. See [Operations](../03-self-hosting/03-operations.md) for backups.

## Who can see what

- **Admins** see every project and chat. They manage users, apps and server settings, and only they can delete projects or change resource limits.
- **Members** see only the projects they belong to. In those projects they can use the chats, files, previews, secrets and apps, and add other members.
- **Secrets** reach the project's agents as environment variables and a `.env` file. Any agent or member in the project can read them. [Protected secrets](../02-user-guide/01-projects.md#protect-a-secret) stay on the server, and agents can only use them.
- **Loose chats**, which are chats outside any project, run directly on the host, not in a container. Every signed-in user can see them.
- Anyone with root access to the server can read all project data.

Admins can change what each role allows in **Settings → Permissions**. For the full picture, see [Security](../03-self-hosting/04-security.md).
