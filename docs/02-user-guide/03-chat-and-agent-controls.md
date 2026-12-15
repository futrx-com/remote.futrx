# Chat and agent controls

Choose the agent that fits the next task. You can ask Claude Code to draft a price comparison, then switch to Codex to check the arithmetic. Both can work with the same project files.

![Provider, account, model and skill controls](../assets/screenshots/05-chat-agent-controls-03m10s.webp)

## Choose an agent

1. Open a chat in the project that holds your files.
2. Open the picker and choose **Provider**, **Account** and **Model**, in that order. On a phone, follow the numbered steps. Start with **Auto** if you're unsure which model to choose.
3. Review any controls the agent offers. Use **Skill set** to add a specific workflow.
4. Write your request and send it.

Remote saves these choices with the chat. Your last choices also help set the defaults for new chats in the same scope. The account stays attached to the chat. Check its label when sharing work with a colleague.

## Provider, account, and model choices

| Pick | What it determines |
| --- | --- |
| Provider | The agent program that works on your task. Remote includes Claude Code, Codex, Kimi and Antigravity. |
| Account | Which saved sign-in or key the agent uses, including its access and usage limits |
| Model | Which model handles this request. **Auto** lets the provider choose its default. |

An administrator can [connect more accounts](10-global-settings-users-providers.md#harnesses). Entries such as **MiniMax (Claude)** run Claude Code with another provider’s models and API key. These appear in project chats after setup.

### Switch agents

Wait until the current run finishes before switching accounts or providers. The visible conversation stays in place. The new agent may start a fresh session with [retained context](04-prompts-context-and-conversation.md#how-context-reaches-the-agent). Review the model, skills, speed and other choices again. Tell the new agent which file to use and what to verify.

### Refresh model choices

Choose **Refresh models** in the picker after changing a login, subscription or provider configuration. Start the project first. Remote checks the tools available in that project. A signed-out or unavailable agent may show fallback choices. A listed model still requires access on the selected account.

![Switching agents in a project](../assets/screenshots/20-agent-switching-controls-15m15s.webp)

## Thinking and speed

**Thinking** requests a reasoning level. A higher setting can take longer and use more of your allowance. **Speed** selects a service tier. Fast options can cost more or require an eligible model and account.

Use **Auto** to follow the provider's default. The available controls vary by model and agent. Kimi can report reasoning options while using its own configured effort. Third-party model providers decide which options they support.

## Provider modes

Use **Default** for everyday work. When available, **Plan** asks the agent to plan first. Agents enforce this differently. If you need a review without edits, state that in your prompt and check the available execution controls. Kimi's non-interactive run mode does not support Plan.

**Approvals** controls when an agent asks before taking an action. **Sandbox** controls the access its tools can use. These are available only where supported, including Codex. Changing a setting during a run cannot change actions already taken. Review each [approval request](04-prompts-context-and-conversation.md#follow-a-run) before granting it.

## Select skills

A skill gives your agent instructions for a repeatable task. For example, install Scheduled Tasks to make its scheduling skill available.

1. Choose **Skill set** and search for the skill.
2. Select one or more skills. Check the source badge if two names look alike.
3. Remove any unwanted selections and send your prompt.

The chips clear after sending. A skill marked **Loaded** is already part of the conversation. Remote can reload it for a new session. Failed sends can restore the chips. Which skills appear depends on the selected agent and the project.

## Antigravity sign-in and output

An administrator can [save Google accounts for Antigravity](10-global-settings-users-providers.md#use-antigravity) in **Settings → Harnesses**. Choose the saved account in the picker. If the project has an older sign-in made in Terminal, refresh its model choices after changes. Antigravity can resume its conversations. A fork starts a fresh session using retained context.

## Background tasks

Open **Agent activity** to see agents working on parts of your request. Select **View** and expand a command to read its recorded output. Completed agents can remain visible. Load older messages for earlier activity.

If there are no subagents, the panel is called **Background tasks**. It shows reported jobs from the latest prompt. A reply can arrive before all jobs finish. If a job says **Unknown**, inspect its result before repeating it.

## What you can change during a run

- A chat handles one request at a time. **Working** and the sidebar indicator show that a run is active.
- Use [Queue prompt](04-prompts-context-and-conversation.md#queue-the-next-prompt) to follow up in the same browser tab. Use [Scheduled Tasks](09-scheduled-tasks.md) to start work later without an open tab.
- Separate chats can run in parallel. Chats sharing one Claude, Codex or Kimi subscription take turns.
- Select **Cancel** or press Escape to request a stop. Check what changed before trying again.

## Who can see a chat outside a project

**Loose chat** can run commands directly on the Remote server, normally as root. Choose a project chat to keep work inside the project container.

## Architecture references

See [Chat and agents](../02-workspaces/04-chat-and-agents.md), [Projects and containers](../02-workspaces/03-projects-and-containers.md) and [Threat model](../threat-model.md).
