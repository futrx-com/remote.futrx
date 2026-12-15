# Complete feature reference

Use this page to find a control or check what it changes. Start with the [user guide](README.md) for a first project.

## Navigation and project list

| To do this | Use |
| --- | --- |
| Find a conversation | **Search projects and chats** in the sidebar. On a phone, open the menu first. |
| Put a project first | Clear the search and drag the project group. |
| Start separate work | Create a project for its own files and members. Start a new chat for another conversation in the same project. |
| Check progress | A spinner indicates active work. A green dot marks unread work. |
| Continue elsewhere | Sign in on another device and open the same project and chat. Your server can restrict accounts to one active session. |
| Manage people or apps | Open the gear beside the project name. |

Use [project chats](02-projects-and-sidebar.md) for everyday work. A loose chat under **Unassigned** runs directly on the server, usually with administrator privileges.

## Chat composer

| Control | What changes |
| --- | --- |
| **Provider → Account → Model** | The agent, account and model for this chat. **Refresh models** checks what the current project can use. |
| **Thinking** and **Speed** | Reasoning effort and service tier where supported. Availability and cost depend on the account and model. |
| **Default** or **Plan** | How the agent approaches the work. Planning alone cannot prevent edits. |
| **Approvals** and **Sandbox** | When Codex asks to act and what access it has. Check these before sending. |
| **Skill set** | Adds instructions to the next message. **Loaded** marks a skill already in context. |
| **Attach files** | Uploads project files. You can also drag files or paste an image. |
| Enter or Shift+Enter | Send a message or add a line break. |
| **Queue prompt** | Wait for the active run to finish. Keep the tab open. |
| **Cancel** or Escape | Ask the agent to stop. Actions already taken can still have effects. |

## Conversation and messages

Expand a tool card to review what the agent did. Use **Agent activity** to inspect work it delegated. Return to new output with **Jump to latest**.

| Action | Result |
| --- | --- |
| Answer a question | Continue a waiting task with your choice or a written answer. |
| Review a table | Sort by column, open **Expand table** or choose **Copy table** to paste the results into a spreadsheet. |
| **Allow once** | Approve the specific action shown. **Allow for session** can cover later matching requests. |
| **Fork from last message** | Continue in a new chat with the same project files. |
| **Rewind** | Remove the selected prompt and later messages. Edit the prompt and send it again. |
| **Delete chat** | Remove conversation history. Project files have their own lifecycle. |

See [Prompts and conversation](04-prompts-context-and-conversation.md) for handoffs, context limits and attachments.

## Providers and current differences

Admins connect accounts in [Settings → Harnesses](10-global-settings-users-providers.md#harnesses). Choose one of those accounts in a chat.

| Agent or model source | Connection | Details |
| --- | --- | --- |
| Claude Code | Authorization link and code | Supports Plan and thinking controls. Fast mode depends on the model and account. |
| Codex | Device sign-in | Supports approval and sandbox settings, reasoning effort and available speed tiers. |
| Kimi | Device sign-in | Uses its own reasoning configuration. Use Default mode in Remote. |
| Antigravity | Managed Google account or an existing project sign-in | Offers the models available to that account. A fork starts a fresh session with retained history. |
| Other models through Claude Code or Codex | Saved provider key, such as a MiniMax key | Available inside projects. The agent determines the tools and the model provider determines model access. |

Separate chats can work at the same time. Chats using the same Claude, Codex or Kimi subscription take turns. See [Chat controls](03-chat-and-agent-controls.md).

## Workspace tools

An administrator adds apps to the server through **Settings → Applications → Marketplace**. Install an available app in the project to use its tools. [File Manager and Terminal](05-files-terminal-and-application-editors.md) let you inspect files and run commands alongside the agent.

An app may also give an agent a skill, send a prompt to an existing chat or read its result. Check the [app’s permissions](../01-overview/03-using-apps.md) before giving it access to a shared project.

## Scheduled tasks

Ask the agent to schedule a prompt with an exact time and time zone. Open the clock in that chat to review, pause, resume, run or delete it. [Scheduled Tasks](09-scheduled-tasks.md) can start work while your browser is closed.

## App previews

Open a project’s running web app at `https://slug--port.dev.<host>`. A preview normally requires project access. **Sharing → Public preview links** can grant anyone with the link access to that one service until expiry or revocation. Check [preview settings](06-previews.md) first.

## Browser application

Open the globe icon to work on a website with your agent. Every chat in the project shares the [Browser](07-agent-browser.md) profile, including signed-in accounts.

## Git history

Use **History** in a project with the [Git History app](08-git-history-and-restore.md) to review earlier file versions. Restoring files changes the workspace for every chat in the project. Rewinding a conversation leaves files alone.

## Project settings

| Tab | What to manage |
| --- | --- |
| **Info** | Project health, resource use, storage, network and installed agent versions |
| **Settings** | Start, stop and restart. Administrators can change limits or delete the project. |
| **Secrets** | Values made available to project processes and written to the project’s managed `.env` file |
| **Applications** | Apps installed in this project |
| **Sharing** | Project members and links to individual previews |

See [Project settings](09-project-settings.md) before changing access or interrupting shared work.

## Global settings

Open [Settings](10-global-settings-users-providers.md) from the account menu. Your role determines which tabs you can use.

| Goal | Tabs |
| --- | --- |
| Set a theme or get alerts on this device | **Appearance**, **Notifications** |
| Connect agent accounts and review activity | **Harnesses**, **Usage** |
| Control access and investigate changes | **Users**, **Permissions**, **Security**, **Audit log** |
| Manage server apps and versions | **Applications**, **Updates** |
| Inspect the server or configure email | **Info**, **Email** |

## Persistence reference

| What | Where to find it later |
| --- | --- |
| Accepted prompts and recorded replies | Reopen the chat on any device with access. |
| Drafts and queued prompts | Reopen the chat in the same browser tab. Closing it can lose them. |
| Files, uploads and saved Browser profile | The project workspace survives routine container replacement. |
| Saved agent sessions | Persistent agent folders survive replacement. A running task may still be interrupted. |
| Software installed outside persistent folders | Use `/workspace/setup.sh` to reinstall it after replacement. |
| Scheduled prompts | The running Scheduled Tasks app manages them on the server. Uninstalling it removes its schedules. |

## Features Remote does not currently provide

- Offline access to the live workspace. Running agents need the server, and you need a connection to control them.
- Guaranteed recovery of an active run after the server restarts. Inspect results before repeating an action.
- A private set of project files for each chat. Use separate projects when access needs differ.

See [Known limitations](../known-limitations.md) and [Threat model](../threat-model.md) for the boundaries of project isolation.
