# Prompts, context, and conversation

A **project** shares files across chats. A **chat** keeps the transcript. Each **turn** starts with a request and can include several tool calls before the agent replies.

## What goes into a turn?

```mermaid
flowchart LR
    Base["Provider’s base instructions"] --> Agent["Agent turn"]
    Platform["Remote defaults"] --> Rules["Project instructions"]
    Workspace["Workspace rules, when supported"] --> Rules
    Rules --> Agent
    Task["Your request or a scheduled prompt"] --> Prompt["User prompt"]
    Skills["Selected skill references"] --> Prompt
    Files["Attached file paths"] --> Prompt
    Prompt --> Agent
    History["Earlier conversation"] --> Agent
```

- **Remote defaults** cover platform behavior such as preview URLs and completion notifications. Installations using provider-home files supply these defaults to Claude, Codex, and MiniMax.
- **Workspace rules** apply across a project’s chats on installations with PR #452. Put conventions such as “use pnpm” in `/workspace/AGENTS.md`. Remote seeds a missing file on container creation or replacement and reads it each turn. The platform instructions tell all five harnesses to prefer project conventions where they differ. Codex and MiniMax may use stored instructions for the first turn after a cold resume or fork. Kimi starts a fresh session with retained history when rules change.
- **Skills** describe reusable procedures. Choose one under **Skill set**. Claude receives a slash trigger, Codex and MiniMax a dollar mention, and Kimi and Antigravity a request to read the selected `SKILL.md`.
- **Your prompt** describes the task at hand. Attach a file, wait for the upload, then select **Send**. The agent receives the file’s path. **Plan** selects the provider’s planning mode. [Chat and agent controls](03-chat-and-agent-controls.md#provider-modes)

## What carries into the next turn?

Remote saves the transcript even when the provider needs a fresh session.

```mermaid
flowchart TD
    Turn["Continue the same chat"] --> Session{"Can the selected provider and account resume?"}
    Session -->|Yes| Resume["Resume saved session"]
    Session -->|No| Fresh["Start fresh session"]
    Resume --> Missing["Supply any history the session is missing"]
    Fresh --> Retained["Supply retained chat history"]
    Missing --> Run["Run current request"]
    Retained --> Run
```

When switching providers, Remote tries to transfer the needed messages, tool calls, results, and attachment references. If they exceed the receiver’s input limit, the sending provider can summarize them. The original transcript stays available in the chat.

| Action | Result |
| --- | --- |
| **Queue prompt** | Sends the follow-up when the chat is active and idle. The queue survives a reload in the same tab. For delivery with the browser closed, use [Scheduled tasks](09-scheduled-tasks.md). |
| **Cancel** | Requests a stop for the current run. |
| **Rewind** | Removes the selected message and later events, restores the prompt for editing, and clears the queue. File edits persist. |
| **Fork from last message** | Starts a separate chat with the retained history and the same project files. |
| **New chat** | Starts a separate conversation with the same project files. |
