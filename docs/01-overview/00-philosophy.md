# How projects work

A project is where your team, agents and apps work on the same files. Use a new chat for another conversation. Use a new project when the work needs different people, files or credentials.

## When to create a project

Imagine a team that sends a weekly newsletter. You can ask Claude Code to turn interview notes into a draft, ask Codex in another chat to check the dates against a spreadsheet, and open the result on your phone. The draft and spreadsheet stay in the project.

Tell the second agent which files to open and what to check. A new chat can read shared files, but you shouldn’t assume it knows what you discussed elsewhere.

| When you want to… | Choose… | What changes |
| --- | --- | --- |
| Clarify a request | Another message in the same chat | You keep the conversation together. |
| Ask for a second opinion | A new chat in the same project | It has its own conversation and uses the same workspace. |
| Explore a different direction | [Fork a chat](../02-user-guide/04-prompts-context-and-conversation.md) | The conversation branches. Both branches can still change the same project files. |
| Separate two clients | A new project | It gets its own workspace, processes, membership and secrets. |
| Show a running site to a reviewer | An [expiring preview link](../02-user-guide/06-previews.md) | The reviewer can use that site without joining the project. |

A **loose chat** sits outside any project. Registered users can see loose chats, and their runs can use the host environment. Keep private work in a project.

## What runs on your server

Remote is an operating system for AI agents that runs on Ubuntu or Debian. You install Remote on your server and connect through a browser. The server runs the agent programs, project tools and background work. Your chosen AI provider processes requests under your account.

You can keep Remote running 24/7 on a cloud server. Closing a tab leaves a submitted task running. A task may still wait for an answer, a sign-in or a free account. If the server stops, the work stops too. For a job that should start later, [schedule it](../02-user-guide/09-scheduled-tasks.md).

Your laptop, tablet and phone can connect to the same server. If signing in on your phone signs you out on your laptop, check **Settings → Security → Single active session**. Each teammate should have their own Remote account.

## How agents and apps work together

A **harness** is the program that runs an agent. You choose the harness, model and any supported options for a conversation. Claude Code and Codex are two choices you can use inside Remote. Other supported options include Kimi and Antigravity. [Connect an account](../02-user-guide/10-global-settings-users-providers.md) to see the choices available to you.

An **app** adds something your project can do. Browser lets you take over a page to sign in. Scheduled Tasks can bring an agent back to a chat every week. A custom app might connect your team’s order system or display a report beside the chat.

[Choose apps for your project](03-using-apps.md) or [create an app](../dev/installable-applications/README.md). Adding an agent integration involves a separate [developer process](../dev/agents/README.md).

## Work with a teammate

1. Ask an administrator to add the person in **Settings → Users** if they don’t already have access to the server.
2. Open **Sharing** in the project settings. Enter the email address they use for Remote and select **Add**.
3. Give them the project name, file name and a clear next step. For example, “Please check the dates in draft.md against events.csv and leave your comments in review.md.”

Two people or agents can edit the same file at once. Agree on who will write each file. A new chat, fork or second device does not give you a private copy. If you both open Browser, you also share its tabs and signed-in accounts.

## Keep projects separate

Each project uses its own unprivileged Linux container. A project can have its own tools, ports, working files and secrets. Project membership controls access through Remote. A server administrator can manage all projects.

**Treat a project as a shared space.** Agents can read its files and receive project secrets. Remote also writes a copy of managed secrets to `/workspace/.env`. Use credentials limited to that project’s needs. Avoid including private files in exported folders, previews or source control. If a credential was exposed, revoke it with the provider.

Other boundaries matter too.

- Projects share the server’s kernel, capacity and network infrastructure. Use separate servers for groups that should never have access to each other’s work.
- A connected agent account can be available across projects. Check account access and provider limits separately from project membership.
- A public preview exposes the running app to anyone with the link until the link expires or you revoke it. Check what that app displays and what its users can change.
- An agent instruction to ask before an action helps guide behavior. Limit the permissions on the underlying account as well.

Review [access controls](../02-workspaces/02-auth-users-and-access.md), [known limitations](../known-limitations.md) and the [threat model](../threat-model.md) before inviting a wider team.

## What survives a restart

A project’s working folder and a running process have different lifetimes. Save important results in `/workspace`.

| What you do | What to expect |
| --- | --- |
| Close your browser | Submitted work can continue. Reopen the project to read the result. |
| Stop a project | Processes in its container stop. Files saved in the workspace remain. |
| Replace the container | Remote mounts the durable workspace and agent homes again. Other changes to the container can disappear. |
| Restore a file version | Everyone working on that project sees the changed file. Conversation history and external actions are separate. |
| Lose the server disk | Recovering files and chats depends on your backups. |

Record repeatable project setup in [project settings and setup scripts](../02-user-guide/09-project-settings.md). Protect the workspace, agent state and the conversation database using the [backup guide](../dev/conversation-storage.md#backup-recovery-and-rollback).

## How Remote enforces these boundaries

Remote checks access on the server and starts project work inside the project’s container. The host manages accounts, routing and the lifecycle of that container. See the [system overview](01-system-overview.md) for the request path and storage model.
