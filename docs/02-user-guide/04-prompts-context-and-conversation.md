# Prompts, context, and conversation

Tell the agent what you want to receive, which material to use and how to check the result. For example, “Read the attached survey. Count the responses by theme, flag ambiguous answers and save a one-page summary in the project. Leave the original data unchanged.”

## Send a prompt

1. Open the project and choose **New chat** or an existing conversation.
2. [Choose an agent](03-chat-and-agent-controls.md). Check the account and attach the material it needs.
3. Wait for uploads to finish. Select **Send** or press Enter. Shift+Enter adds a line break.

Once the server accepts the prompt, you can leave the page. Return to the same conversation to read the result or answer a question.

## Project instructions

Use `/workspace/AGENTS.md` for conventions that apply across project chats, such as “Keep original spreadsheets in the source folder. Write reports to reports/.” Edits take effect on the next prompt. Remote preserves this file when upgrading the workspace. Keep private credentials in [Secrets](09-project-settings.md#secrets).

## How context reaches the agent

Remote normally resumes the agent’s session. The transcript you see and the amount of history a model can use are different.

| When you… | What happens |
| --- | --- |
| Continue a chat | Remote sends the new prompt to the existing session where possible. |
| Switch agent or account | Remote passes retained history to the receiving agent. A long history can be condensed or lose its oldest turns to fit. |
| Fork or rewind | Remote uses a compatible checkpoint when available, otherwise starts a fresh session with retained history. |

A handoff can include instructions, attachments, messages and tool results. Check that the new provider is allowed to see them. The receiving agent uses its own tools and permissions. If a handoff fails, save a short summary and the important file paths, then start a new project chat.

## Attachments

Choose **Attach files**, drag files into the composer or paste an image. Project uploads go to `/workspace/.uploads` with unique filenames. Remote passes their paths to the agent.

Removing a chip can cancel a pending upload or leave a finished upload out of the prompt. A file already on disk can still be accessible in the project. Wait until you’ve sent the message before reloading.

## Queue the next prompt

While the agent is busy, type another request and choose **Queue prompt**. Remove an item to skip it. The next request waits for the current run to finish and stays queued until the server accepts it.

Drafts and queued prompts belong to **this browser tab**. They can survive a reload in that tab. If you switch chats, reopen the original chat in that tab to continue its queue. Closing the tab can discard the queue. Use [Scheduled Tasks](09-scheduled-tasks.md) when you need work to start while you’re away.

## Follow a run

Expand the tool or reasoning cards an agent reports. Use **Jump to latest** to return to new output. When an agent sends a table, wait for it to finish. Select a column heading to sort, **Expand table** for a larger view or **Copy table** to paste the rows into a spreadsheet. On a phone, swipe sideways to see more columns.

- **Question** — Select an answer or write your own, then submit it.
- **Approval** — Read the requested action first. **Allow once** covers this request. **Allow for session** can cover matching requests later in this agent session. Choose **Deny** to decline, or **Cancel request** when available.
- **Cancel** — Request a stop with the button or Escape. Check for saved files and completed actions. Stopping an agent cannot undo a message it sent or a file it changed.

A server restart can interrupt a run. If a connection drops, reopen the chat and check its most recent output before repeating a request with external effects.

## Continue and manage a conversation

Use **Load older messages** for earlier turns. In the sidebar, rename the chat to make its purpose clear or mark it unread as a reminder. **Delete chat** removes the conversation and can interrupt active work. Save anything important first. Files and actions outside the conversation have their own history.

### Rewind and edit

When the chat is idle, focus the user message you want to change. Select **Rewind** and confirm. Remote removes that prompt and later messages from the visible conversation, clears queued prompts and puts the selected text back in the composer. Edit and send it. Use [Git History](08-git-history-and-restore.md) to restore tracked files separately.

### Fork a chat

Choose **Fork from last message** in the sidebar. Continue in the new chat to explore a second approach while keeping the original discussion intact. Both chats still edit the same project files. Give alternative drafts distinct filenames.

## Parallel conversation pattern

![Multiple active chats in one workspace](../assets/screenshots/parallel-agents.webp)

Use one chat to draft a newsletter and another to check dates against the source material. Ask the reviewer to write a separate list of corrections. After both finish, apply the corrections in the first chat.

## Security boundary

Treat project files and agent output as shared with your project team. Use separate projects for different access needs. Loose chats can run directly on the host.

## Architecture references

See [Chat and agents](../02-workspaces/04-chat-and-agents.md) and [Known limitations](../known-limitations.md).
