# Agents and accounts

This page shows admins how to connect each agent in **Settings → Harnesses** and give people access to it.

An agent is the AI coding tool that does the work in a chat, such as Claude Code or Codex. Remote calls agents *harnesses*. You connect each one with your own subscription or API key. Only admins can open **Settings → Harnesses**. If you aren't an admin, ask one to assign you an account.

![Settings → Harnesses with the Built-in, Model providers and Run settings tabs, and a signed-in Claude account](../assets/screenshots/settings-harnesses.webp "Settings → Harnesses.")

## Available agents

| Agent | How you connect it | Chats |
| --- | --- | --- |
| Claude | Claude subscription: open a link, then paste a code | Projects and loose chats |
| Codex | ChatGPT account: open a link, then enter a code | Projects and loose chats |
| Kimi | Kimi Code subscription: open a link, then enter a code | Projects and loose chats |
| Antigravity | Google account: open a link, paste a code and choose a plan if prompted | Projects and loose chats |
| OpenCode | A provider key or ChatGPT login | Projects and loose chats |
| Pi | A provider key or ChatGPT login | Projects and loose chats |
| DeepSeek Harness | DeepSeek API key | Projects only |
| Claude Code or Codex with other models | That provider's API key | Projects only |

To finish first-time setup, connect Claude, Codex, Kimi or Antigravity.

## How accounts work

1. An admin connects an agent and saves the login or key as an *account* in **Settings → Harnesses**.
2. The admin assigns the account to a person. In **Settings → Users**, select **Harness accounts** under the person, tick the account and select **Save accounts**. Admins must assign accounts to themselves too.
3. That person picks the agent and account in a chat. See [Chats](02-chats.md#choose-the-agent-and-model).

Each account belongs to one person at a time. You can save several accounts for the same agent.

## Connect Claude or Antigravity

1. Open **Settings → Harnesses** and stay on the **Built-in** tab.
2. Under **Claude authentication** or **Antigravity authentication**, select **Add account**.
3. Enter an **Account label**, such as `Personal Pro`, and select **Authenticate new account**.
4. Open the link and sign in, with your Claude subscription or your Google account. Copy the code you get.
5. Paste the code and select **Submit code**.
6. If Antigravity lists plans, select the one you want to use, even if only one appears.
7. Once Remote lists the account, assign it in **Settings → Users**.

## Connect Codex

1. Under **Codex authentication**, select **Add account**.
2. Enter an **Account label** and select **Authenticate new account**.
3. Remote shows a link and a code. Open the link, sign in with ChatGPT and enter the code before it expires.
4. When the account appears, assign it in **Settings → Users**.

Codex uses your ChatGPT plan, not an API key. To use an OpenAI API key, add **OpenAI API** under [Other models with your API key](#other-models-with-your-api-key).

Kimi works the same way under **Kimi authentication**. Sign in on kimi.ai with your Kimi Code subscription.

## Connect OpenCode, Pi or DeepSeek Harness

1. Under the agent's card, select **Add account** and enter a label.
2. Paste the credential:
   - **OpenCode** or **Pi**: the provider name and key together, such as `anthropic:YOUR_KEY`. Or paste one ChatGPT login entry from the tool's `auth.json`, including its outer braces. For OpenCode you can also paste the output of `opencode auth export` when it holds one entry. Use a login that only Remote uses.
   - **DeepSeek Harness**: your DeepSeek API key. Select **Get a DeepSeek API key** if you need one.
3. Select **Save account**, then assign it in **Settings → Users**.

## Other models with your API key

You can run Claude Code or Codex with models from about 20 other providers, such as OpenRouter, Anthropic API, OpenAI API, MiniMax, GLM, DeepSeek, Kimi and xAI. Each one you add appears in the chat's agent list with the tool in brackets, such as **MiniMax (Claude)** or **MiniMax (Codex)**.

1. Open **Settings → Harnesses** and select the **Model providers** tab.
2. Select **Add provider**.
3. Under **Run with**, choose **Claude Code** or **Codex**, then choose a **Provider**.
4. Check the **Account label**, use the link to get a key from the provider, and paste it.
5. Select **Add provider**. Remote checks the key with the provider before it saves it.
6. Assign the key in **Settings → Users**.

These entries work in project chats only, and the provider bills your key. To remove a provider and all its keys, select the remove button on its card. Chats that used it keep their history.

## Use a limit reset

OpenAI sometimes gives ChatGPT plans *limit resets*, which refill your Codex usage limits before their usual reset time. When an account gets a new one, admins see **Limit resets available** in the sidebar. Select **Dismiss** to hide it until another reset arrives.

1. Open **Settings → Usage** and find the Codex account under **Plan limits**. It shows how many resets it has and when the first one expires.
2. Select **Use reset**, then confirm. Remote uses the reset that expires first. You can't get a used reset back.

OpenAI normally accepts a reset only when a limit is below 80% remaining. Otherwise the reset stays on your account. Using one can also [change when your limits next refresh](https://help.openai.com/en/articles/20001498-how-banked-codex-resets-work). If a chat is using the account, wait for it to finish and try again.

Remote can use Codex resets only. Other plans have resets that you use with the provider, and Remote can't tell you when you get one. Their accounts are also under **Plan limits**:

- **Claude:** select **Check for resets** on the account. It opens [Claude's usage settings](https://claude.ai/settings/usage), where you sign in with that account. The refilled limits also apply in Remote.
- **GLM Coding Plan:** use [reset cards in the ZCode app](https://zcode.z.ai/en/docs/usage-stats). You only get them when you sign in to ZCode with your plan's account.

## Manage saved accounts

Each agent card lists its saved accounts.

- **Active** marks the account a person uses by default. Select **Switch** to make another account active.
- Select **Reconnect** when a login expires or stops working, then sign in again.
- If the agent is already signed in on the server, select **Add account**, enter a label and select **Save current login**.
- To remove an account, select the remove button next to it. You can't remove the active account.

To give an account to someone else, untick it for its current owner in **Settings → Users** and save. Then assign it to the new person.

## Set defaults for every run

The **Run settings** tab sets defaults for future runs in all projects, such as Claude's **Background task wait**. Pick an agent, change the settings and select **Save changes**. To undo all overrides, select **Reset to defaults**, then **Save changes**.
