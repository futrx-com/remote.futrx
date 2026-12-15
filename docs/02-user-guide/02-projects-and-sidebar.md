# Projects and the sidebar

Create a **project** when the files, credentials or people should be separate. Start a **new chat** when you want a different conversation about the same work. A project can hold the research, draft and review conversations for one client.

## Create a project

1. Select **New project** in the sidebar or the empty workspace.
2. Enter a recognizable name. Check the proposed container name and path. Remote uses a URL-friendly name, called a slug, in project addresses.
3. Choose **Create project**. Wait while Remote prepares the workspace. The chat button stays disabled during setup.
4. Expand the project and choose **New chat**.

![Creating a project from the workspace](../assets/screenshots/create-project.webp)

Use a distinct project name. If creation fails, open the gear beside the project and check **Info** before trying again. [Troubleshoot project creation](12-troubleshooting.md#projects-and-containers).

## Understand the sidebar

- Expand a project to see its chats. Look for an activity indicator while work runs and an unread marker when there’s new output.
- Search for the project or chat title. Clear the search before dragging projects into a different order.
- Use the actions on a chat row to rename it, change its read status, fork it or delete it. On a desktop, hover over the row to reveal actions.
- Collapse the sidebar for more space. On a phone, open the sidebar to switch chats. In 0.48.0, your browser remembers which projects you left open. The first time it sees a project, it expands the project if a chat has unread activity.

![Projects and active conversations](../assets/screenshots/parallel-agents.webp)

## Start work in a project

Open a chat, [choose an agent](03-chat-and-agent-controls.md) and [send a request](04-prompts-context-and-conversation.md). You can leave the chat and return from another device. Send the message before you switch devices. Unsent drafts and queued messages belong to the current tab.

## Open project settings

Select the gear beside a project. [Project settings](09-project-settings.md) has five sections.

| Section | Use it to |
| --- | --- |
| **Info** | Check project health, resources and network access |
| **Settings** | Rename, start, stop or restart a project and manage limits |
| **Secrets** | Manage credentials for the project |
| **Applications** | Add tools or manage installed apps |
| **Sharing** | Invite registered users or create a public link to one preview |

### Lifecycle outcomes

Stopping a project stops processes. Its workspace survives. **Start project** can recreate a missing container. **Force restart** interrupts running work immediately. Ask teammates before using it. Administrators can permanently delete a project, including its workspace and secrets. Keep a separate backup.

## Work across projects in parallel

For example, start a pricing comparison in one project and edit a newsletter in another. Two chats in one project can work on the same files at the same time. Give each a different output file or agree on who edits first.

One chat handles one run at a time. Chats using the same Claude, Codex or Kimi subscription take turns. Different accounts can run in parallel within the limits of the server and provider.

## Loose chats are outside project isolation

If available, **Loose chat** starts a conversation outside any project. It appears under **Unassigned**. Its commands can run directly on the host as the Remote service user, normally root. Reserve it for trusted server administration. Use a project chat for everyday work, even for a quick question.

## Architecture references

See [how projects stay separate](../02-workspaces/03-projects-and-containers.md), [workspace tools](../02-workspaces/05-workspace-tools.md) and [current limits](../known-limitations.md).
