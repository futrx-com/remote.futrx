# Chats

This page shows you how to work with an agent in a chat: send prompts and files, pick the agent and model, use skills, and manage the conversation.

## Send a prompt

1. Open a chat in a project, or select **New chat**.
2. Type what you want done.
3. Press Enter or select **Send**. Press Shift+Enter for a new line.

The agent works in the project's `/workspace` folder, and you see its reply and tool use as it works. If it asks a question or needs your approval, answer the card in the chat to let it continue. Each chat runs one prompt at a time. To work in parallel, use more chats.

## Attach files

Select the attach button, drag files onto the message box, or paste an image. Send after the uploads finish. Remote saves the files in `/workspace/.uploads` and tells the agent where they are. The attach button is off for text-only models.

## Set project instructions

Put rules for every chat in a project in `/workspace/AGENTS.md`, such as coding style or which commands to run. Agents read the file on each prompt.

## Choose the agent and model

The button at the bottom left of the message box shows the current agent and model.

1. Select the button.
2. Pick an agent on the left. If you have more than one account for it, pick the account.
3. Pick a model. **Auto** uses the agent's default model.

![The model picker open over the message box, with agents on the left and Claude models on the right](../assets/screenshots/model-picker.webp "Agents on the left, accounts and models on the right. A lock means the agent isn't set up for you.")

Star a model to keep it under **Favorites**. Select **Refresh** if a model is missing. Locked agents aren't set up for you yet. See [Agents and accounts](03-agents-and-accounts.md).

You can switch agent, account or model between prompts, and the new agent gets the conversation so far. New chats start with the agent and model you last chose in that project. A project where you have not chosen yet starts with your latest choice anywhere.

## Set run options

Next to the model button are the options the selected agent supports.

| Option | What it does |
| --- | --- |
| **Thinking** | How much the model reasons before it answers. More thinking is slower and uses more of your plan. |
| **Speed** | A faster service tier, when the model offers one. It can cost more. |
| **Mode** | **Default**, or **Plan** to have the agent plan before it changes anything. |
| **Approvals** | When the agent must ask you first: **Ask when needed**, **Untrusted only** or **Never ask**. |
| **Sandbox** | What the agent may change: **Workspace write**, **Read only** or **Full access**. |

## Use skills

A skill is a set of instructions the agent can load, such as how to deploy your app.

1. Select **Skills** under the message box, or type `/` in it.
2. Search for a skill and select it.
3. Send your prompt. The skill stays loaded for the rest of the chat and shows as **Loaded**.

To add your own skill to a project, save it as `/workspace/.agents/skills/<name>/SKILL.md`. Apps can add skills too.

## Queue a follow-up

While the agent is working, type your next prompt and select **Queue prompt**. Queued prompts send one at a time when the agent finishes. Select the remove button next to a queued prompt to drop it.

Queued prompts are kept on your device, not on the server, and only send while the chat is open there.

## Stop, rewind or fork

- **Stop:** select the stop button or press Esc.
- **Rewind:** point at one of your messages and select **Rewind**. Remote removes it and everything after it, and puts your text back in the message box to edit and resend. Rewind doesn't undo changes to files.
- **Fork:** in the sidebar, open the chat's menu and select **Fork chat** to get a copy of the chat. Both chats share the same project files.

To find text in a long chat, press Ctrl+F (Cmd+F on a Mac) or select **Find in chat** in the chat header.

## Close Remote

The agent keeps working on your server after you close Remote on your device. Turn on [notifications](05-settings.md#notifications) to hear when it finishes, fails or asks a question.

## Agent differences

- **Approvals** and **Sandbox** appear only for Codex, including Codex with other providers' models.
- **Plan** mode isn't available for Kimi, Pi or DeepSeek Harness.
- Kimi picks up changes to `/workspace/AGENTS.md` only in new chats.
- DeepSeek Harness and other providers' models, such as **MiniMax (Claude)**, work only in project chats.

Apps can add panels to the chat header, such as Terminal, File Manager and Browser. See [Use apps](../01-overview/03-using-apps.md).
