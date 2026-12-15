# Troubleshooting

Find the closest symptom. Check which server, project, chat and agent account you're using. After each change, refresh the affected view. Before repeating an interrupted action, check whether it already took effect.

## Sign-in and first setup

### The server asks me to create an admin

Only the server owner should claim a fresh installation. Use the private setup link from the terminal. It expires after 30 minutes. Run `sudo remote setup-token` on the host if you need a replacement. A new token invalidates the previous one. See [First run](01-first-run-and-sign-in.md).

### A member sees “waiting for administrator”

Ask the administrator to complete initial setup and connect Claude, Codex or Kimi. Connecting a different model provider alone won’t open the workspace.

### Google sign-in returns access denied

Check the invited Google email, the callback address under **Settings → Users** and whether the Google client allows that account. The local administrator uses a password.

### I lost the local-admin password

If still signed in and you know the current password, use **Settings → Security**. A recovery code only replaces the second factor. You still need your password. Ask the server operator for help if locked out. Avoid deleting account data or repeating first setup.

If a new device signs you out on another, check **Single active session** under [Security](10-global-settings-users-providers.md#security).

## Projects and containers

### Project creation stays on provisioning

Check the project error and refresh **Info**. Look for an automatic setup repair chat. If creation still stalls, ask the administrator to check host capacity, the project image and container service.

### Project creation says there is not enough disk space

Compare available and required space in the error. The storage pool needs room for the project image plus a safety margin. Free space on the affected server volume before retrying.

### Project is stopped, missing, or in error

Open the project gear, then **Settings → Start project**. A missing container can be recreated with its persistent folders. If the entire project has vanished from the sidebar, clear the search and ask a teammate to check your membership.

### Project is running but has no network

Choose **Info → Repair network**. Refresh and check for a usable IPv4 address. Persistent failures across projects need a server network check.

### Project repeatedly runs out of memory or CPU

Check current and peak usage. Stop unnecessary processes or ask an administrator to adjust limits. **Force restart** interrupts everyone working there. Warn the team first.

### Disk is full even though root-disk usage looks acceptable

The workspace and mounted agent folders use separate storage from the container root quota. Ask the administrator to inspect **Settings → Info**. Back up files before clearing space.

### A package disappeared after an update

Container replacement preserves the workspace and persistent agent folders. Reinstall dependencies from the project’s setup instructions. Record repeatable installation steps in the project’s setup script.

## Agents and chats

### The provider is unavailable

Check the account and its sign-in under **Settings → Harnesses**. Ask an administrator to reconnect expired credentials. A login saved for agent runs might be unavailable to a fresh terminal.

### Models or controls are missing or stale

Start the project, select the intended account and choose **Refresh models**. Check model eligibility with your provider. Controls depend on the selected agent and model.

### A run does not start

Look for an active turn, a pending question or approval, or a busy shared subscription. Check project status and provider limits. A chat handles one run at a time.

### The agent is taking the wrong kind of action

Select **Cancel**. Check for changes already made. Clarify the desired result, file boundaries and approval requirements. Review [agent controls](03-chat-and-agent-controls.md) before resuming.

### My queued prompt disappeared

Return to the original browser tab and reopen the same chat. Drafts and queues do not sync across devices. A closed tab can lose them. For unattended work use [Scheduled Tasks](09-scheduled-tasks.md).

### The conversation lost earlier context

Long history can be condensed or trimmed during a handoff. Restate decisions, name the source files and ask the agent to verify its assumptions.

### A running agent vanished during a deploy or restart

A server restart can interrupt Remote's control of an agent while its work continues. Check files, services and the last recorded output before retrying. Ask the operator to investigate if activity is unclear.

### Kimi behaves differently from Claude or Codex

Use **Default** for Kimi. Interactive Plan mode is unavailable in Remote’s Kimi runs. Kimi can use its own configured effort.

### MiniMax (Claude) or MiniMax (Codex) is missing from the agent list

Open a project chat. Check that the administrator added a key for the right combination under [Model providers](10-global-settings-users-providers.md#use-an-api-key-with-claude-code-or-codex).

### Antigravity says it is not signed in

Check the selected Google account under [Harnesses](10-global-settings-users-providers.md#use-antigravity). If you used a project-local login, verify you opened that project and refresh the models.

## Attachments, files, terminal, and IDE

### An attachment fails or stalls

Keep the tab open. Check connectivity, available disk space and the file size. Retry one smaller file. Wait for the upload to finish before sending.

### File search finds nothing

Check the project and app status. Search using at least two characters from the filename. Refresh after an agent saves changes.

### The chat header has no terminal button

Check **Applications → Installed** in the project. Install or start Terminal. Loose chats do not have a project terminal.

### An application file opener opens the wrong place

Confirm the file is under `/workspace`, the editor is running and the link points to the correct project and line. Try opening the file from **Files**.

### A user can open an application web route for another project

Confirm the account, administrator status, membership and exact URL. A public preview link applies only to its preview port. Report unexpected access privately to the operator. Share the time and affected project without sending login details or private links.

## Preview and browser

### The preview URL does not load

Check the project, process, port and host binding using [Previews](06-previews.md). For a public link, check expiry and revocation.

### The preview URL still does not load

Ask the operator to check wildcard DNS, HTTPS and the proxy. For an external website use the [Browser app](07-agent-browser.md), then complete any login yourself.

## Git history

### There is no History button

Install and start Git History in the project. Reopen the chat after a repository is created.

### History says “No git repos”

Check that the repository is under `/workspace`. Discovery skips symbolic links, generated folders and repositories deeper than six levels.

### The diff is incomplete

The patch view caps output at 768 KiB. Inspect a large change file by file with an editor or Terminal.

## Scheduled tasks

Open the clock in the original chat. Check the time zone, next run, remaining runs and owner access. Check that the app is running and the chat is free. Missed intervals combine into one run. See [Scheduled Tasks](09-scheduled-tasks.md).

## Secrets and sharing

### A new secret is not visible to an app

Restart the affected process. Check the variable name without printing its value. Multiline secrets are available through the managed environment file or the agent environment.

### A deleted secret still appears

Existing processes can retain old values. Rotate the key at its source if necessary. Ask the operator to check for stale copies after a failed sync.

### I cannot add someone to a project

Confirm their exact email in **Settings → Users**. Check your [project permissions](09-project-settings.md#project-settings-permissions) and add them under **Sharing**.

## Last-resort operator checks

Record the failure time, project, visible error and what you tried. Omit private links, credentials and sensitive files. An operator can then check service logs, container health, disk, network and the proxy using [Deployment and operations](../04-operations/09-deployment-and-operations.md).
