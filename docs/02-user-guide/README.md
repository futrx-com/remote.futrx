# User guide

Remote is an operating system for AI agents that runs on your server. Open it in your browser to give an agent a task, inspect its work and bring in a teammate. You can start a report on a laptop and check the same chat on a phone while the server keeps working.

## Start here

If you still need a server, follow the [quick start](../01-overview/02-quick-start.md). If a teammate invited you, [sign in with the address they registered](01-first-run-and-sign-in.md#invited-user).

1. [Create a project](02-projects-and-sidebar.md) called **Weekly report**. This gives the report its own files, apps and access list.
2. Open **New chat** inside the project. [Choose a connected agent](03-chat-and-agent-controls.md), such as Claude Code or Codex.
3. [Attach a spreadsheet](04-prompts-context-and-conversation.md#attachments) and send “Compare this week with last week. Save a short report and a chart. Flag any missing values.”
4. Open [File Manager](05-files-terminal-and-application-editors.md) to review the result. If it’s missing, [add the app](../01-overview/03-using-apps.md).
5. Ask a second agent to verify the totals against the same file, or [invite a teammate](09-project-settings.md#sharing) to review them.

![A Remote chat beside a live project preview](../assets/screenshots/live-preview.webp "Review a result alongside the conversation that produced it.")

## Find a task

| What you want to do | Where to start |
| --- | --- |
| Repeat the report every Monday | [Scheduled Tasks](09-scheduled-tasks.md) |
| Sign in to a website and let the agent continue | [Share a browser](07-agent-browser.md) |
| Pick another model or use a saved account | [Chat controls](03-chat-and-agent-controls.md) |
| Answer a question or try a different approach | [Conversation controls](04-prompts-context-and-conversation.md) |
| Share one running web app with a client | [Previews](06-previews.md) |
| Edit files or run commands | [Project tools](05-files-terminal-and-application-editors.md) |
| Review or restore older files | [Git History](08-git-history-and-restore.md) |
| Manage access, secrets or resources | [Project settings](09-project-settings.md) |
| Connect an agent, enable alerts or manage users | [Server and account settings](10-global-settings-users-providers.md) |
| Follow a complete example | [Everyday workflows](11-everyday-workflows.md) |
| Resolve a problem or check a limit | [Troubleshooting](12-troubleshooting.md) · [Feature reference](13-feature-reference.md) |

## Find your way around

Use the sidebar to choose a project. Inside it, use a separate chat for each conversation. Apps give you and your agents additional ways to work, from using a shared browser to running a weekly check. The project gear changes that project. **Settings** in the account menu applies to your account or the server.

## Roles at a glance

Administrators can access every project. Members normally see the projects they create or join. Server permissions can change which controls are available.

Sharing a project gives people access to its work. Assume they and the agents they run can use its files, secrets and signed-in websites. Keep unrelated clients in separate projects. For someone who only needs to see one result, send the finished file or a time-limited preview link.

## What persists

| Where | What stays there |
| --- | --- |
| Project | Files in `/workspace`, uploads and durable agent folders survive normal restarts and container replacement. Files installed elsewhere may disappear during replacement. |
| Server | Submitted chats and their recorded history are available when you sign back in. An interruption to the server can interrupt work. |
| Browser tab | Drafts and queued prompts can survive reloading that tab. They do not follow you to a different device. |

Use [Scheduled Tasks](09-scheduled-tasks.md) for work that should start after you close your browser. The server and relevant apps need to be running.

## Screenshot notes

The examples use demo projects. Controls vary with your permissions, installed apps and Remote version.
