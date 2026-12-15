# Chat and agent controls

The controls above and below the composer define how the next prompt is run.
They are stored on the chat, and most selections also become the starting
preference for new chats.

When a user has no stored provider preference, Remote asks the backend module
catalog for the default compatible with the chat's host/project scope. Codex is
the current explicit built-in default; a deployment that changes the compiled
catalog can choose another without changing chat or frontend switch logic.

![Provider, account, model, skill, thinking, speed, and mode controls](/assets/docs/screenshots/05-chat-agent-controls-03m10s.webp)

## Configure a run

Before sending a prompt:

1. Select an available agent under **Provider**.
2. Select one of that provider's saved accounts when account choices are
   available.
3. Open **Model** and choose a provider-supported model or **Auto**.
4. Optionally open **Skill set**, search the catalog, and select one or more
   skills.
5. Set **Thinking** when the provider exposes reasoning effort.
6. Set **Speed** when the selected provider and model expose a service tier.
7. Set **Mode** for the task.
8. Write and send the prompt.

**Outcome:** Remote saves the selections to the chat and uses supported values
to construct the next provider CLI run. The composer presents these choices in
dependency order: select the provider first, then one of that provider's saved
accounts when available, then the provider's model. On a phone the picker shows
the same three choices as numbered steps; a provider without saved accounts
shows its default login at the account step. The three values are
applied together, and the account is pinned to the chat. Changing between two
pinned accounts keeps the visible transcript but starts a fresh provider
session. The last provider, account, and model selection becomes that user's
starting preference for new chats in the same host or project scope. If the
remembered account has since been removed, a new chat falls back to the
provider's current default account.

Independent chats can use the same saved Claude Code, Codex or Kimi account
at the same time, even in different projects. One chat can renew the login.
Other chats use the current access token. If it has five minutes or less
left, or Remote cannot verify its expiry, retry once the first chat finishes
or choose another account. If a long parallel turn outlasts its token, you
may need to retry it. Forks that share a session folder still take turns.

Account, provider, model, thinking, and speed
cannot be changed while that chat is streaming. See the Kimi exception under
[Thinking and speed](#thinking-and-speed).

## Provider, account, and model choices

Remote loads the provider list from its backend agent registry. For a project
chat, the backend probes the provider CLIs installed in that project's
container and normalizes their models, reasoning efforts, service tiers, and
native-mode metadata into one catalog. Loose chats use the host CLIs instead.
The composer therefore follows the installed CLI version and the connected
account rather than a model list compiled into the frontend.

[Claude Code or Codex with another provider's models](10-global-settings-users-providers.md#use-other-models-with-claude-code-or-codex),
such as **MiniMax (Claude)** or **MiniMax (Codex)**, appears only for project
chats, and only once an administrator saves an API key for that provider under
**Settings → Harnesses**. It remains absent from loose-chat capability
catalogs.

On a successful live probe, the model picker uses the catalog published through
the selected CLI's discovery surface and shows its versioned display names.
Codex pages through the app-server catalog. Claude attempts to resolve every
`/model` selection (including `best`, 1M-context, and `opusplan`) so an alias
such as `opus` is displayed as the concrete Opus version selected for the
connected account. Kimi shows configured aliases with their provider
model/display name and per-model effort metadata. Antigravity preserves the
full display names returned by `agy models`, including thinking variants.
Claude Code or Codex with another provider's models shows a fixed list of
that provider's models from Remote's catalog, such as `MiniMax-M4`,
`MiniMax-M3.1-Flash`, and `MiniMax-M3` for MiniMax.

Remote still submits the provider's required selection value. For example, a
Claude row labeled **Opus 5** can carry the dynamic `opus` alias underneath;
this lets Claude Code keep resolving account-specific model revisions without
reducing the UI label to merely “Opus.” **Auto** and a conservative fallback
catalog remain available when a CLI is older, unavailable, or signed out.

**Auto** omits an explicit model so the provider chooses its configured
default. Its Claude label includes the currently resolved default version.
Model availability and account entitlements are ultimately enforced by the
provider; a listed choice can still fail if the connected account changes or
loses access after the catalog is loaded.

Switching providers clears the previous model, reasoning effort, service tier,
and selected skills because those values may not be compatible with the new
provider.

### Refresh model choices

Start the project first, then open the provider/model picker and choose
**Refresh models** when the installed
CLI, CLI configuration, signed-in account, or account entitlements have
changed. Remote keeps the previous choices visible while it asks the backend to
probe the current host or project container again.

If you see **Account busy**, another chat or account check is using the
login. Remote keeps the last model list for that account when available.
Otherwise the picker shows the default choices and your current selection.
Leave the chat open and Remote will retry every 15 seconds until the account
is free. You can also choose **Refresh** to try again sooner.

![The model picker retains a demo account’s model during an automatic retry](../assets/model-picker-busy.png)

The shared backend result is normally reused for 24 hours. For other warnings
or fallback data, Remote normally checks again on the next read after 2 hours.
Successful managed-provider authentication changes request a refresh for
catalog scopes currently open in the browser, and using the UI's project
**Start** action in the sidebar requests a refresh for that project. Starting
or restarting from **Project workspaces** does not; choose **Refresh models**
afterward. The result reflects the credentials currently present in the
container, so if credential propagation happens during a later run, refresh
again afterward. A backend restart also clears the in-memory cache.

Remote cannot detect a provider login performed manually in a project
terminal. Always choose **Refresh models** after signing in to Antigravity, or
after changing a provider's configuration in the terminal.

![Switching among providers and their controls](/assets/docs/screenshots/20-agent-switching-controls-15m15s.webp)

## Thinking and speed

**Thinking** contains the reasoning efforts reported for the selected model.
It is hidden when that provider/model does not advertise an effort control.
Claude, Codex, and Antigravity forward supported selections. Claude Code and
Codex with another provider's models, such as MiniMax (Claude) and MiniMax
(Codex), offer no Thinking or Speed control: each provider decides how much
its models reason. Kimi currently
shows and stores its per-model effort metadata but does not forward the chosen
Thinking value when launching a run; Kimi uses its configured model/default
effort instead.

**Auto** omits the explicit effort flag. The provider or model then chooses its
default. Higher labels request more reasoning; they can increase latency and
usage, and unsupported provider/model combinations may be rejected upstream.

**Speed** contains the service tiers reported for the selected model and is
hidden when there are none. **Auto** omits an explicit tier.

Tier availability, behavior, cost, and quotas belong to the connected provider
account. Remote does not guarantee that every model accepts every tier.
Claude exposes Fast for Auto and Opus selections. Fast mode may switch Auto to
an eligible Opus model, uses usage credits at a higher token price, and can be
disabled by the connected organization or authentication provider.

## Provider modes

**Default** uses the provider's normal agent behavior. **Plan** invokes the
provider's own planning mode and is shown when the backend adapter reports it.
If a provider exposes only Default, the mode control is hidden. Claude's
adapter declares its known native Plan mode; the other adapters derive it from
their CLI surfaces.

Remote does not prepend custom Chat, Code, Review, Debug, or Full auto prompts.
Default project runs remain approval-free inside the isolated project
container. Plan-mode enforcement belongs to the provider and can differ: for
example, Claude applies its read-only Plan permission mode while Codex,
also with another provider's models, applies native Codex-harness Plan
collaboration instructions.

Changing **Mode** while a run is already active affects a later prompt, not the
provider process that is currently producing output.

Do not select Plan for Kimi in the currently pinned release. Its CLI advertises
`--plan` in help but rejects it together with the non-interactive prompt mode
Remote uses, so that combination fails before a run begins.

## Select skills

1. Select **Skill set**.
2. Use the provider-labeled skill search when needed.
3. Select a skill by name. Its source badge identifies where it was found.
4. Repeat to combine skills.
5. Remove a selected-skill chip before sending if it is not needed.

Selected skills go with the next message only: sending loads them into the
agent and clears the chips. A loaded skill stays with the agent for the rest
of the conversation, so the list shows it as **Loaded** and it cannot be
selected again; pick other skills to add more. When the agent starts a new
session, such as after a rewind or a switch from another agent, Remote loads
the conversation's skills into it again. If a message fails, its chips come
back.

The catalog lists the skills the chat's agent can read. A host chat offers
the agent's own skill folders on the server. A project chat offers the
project's skills, the skills Remote ships, and agent skills that follow the
sign-in, such as Claude's account skills; it never offers the server's own,
which the agent cannot see inside the project. A provider change clears
selected skills.

Each agent invokes the selected skills the way its CLI documents:

- Claude starts the message with the first skill as `/name` and names the
  others after it; headless Claude Code runs only one slash command per
  message.
- Kimi names each as `/skill:name`.
- Antigravity starts the message with `/name` for each.
- Codex mentions each as `$name`.
- Claude Code and Codex with another provider's models, such as MiniMax
  (Claude) and MiniMax (Codex), invoke skills as Claude and Codex do.
- The `browser` skill comes from the Browser application and works with every
  agent that can read skills; it drives Chromium through the `browser` command.

These generated triggers are an internal integration detail. The composer does
not currently implement general-purpose user `@` mentions or slash commands.

## Antigravity sign-in and output

Antigravity appears in the administrator's **Settings → Harnesses** list as a
provider-managed, instruction-only card. Its `agy` CLI has no host-wide login flow that Remote
can safely complete and copy.

Before the first Antigravity prompt in a project:

1. Open that project's **Terminal**.
2. Run `agy`.
3. Complete the URL-and-code sign-in shown by the CLI.
4. Close the interactive CLI after sign-in.
5. Return to the chat and choose **Refresh models** in the provider/model picker.
6. Choose **Antigravity**, select a discovered model if needed, and send the prompt.

The sign-in is project-local. Its provider-owned files under
`/root/.gemini/antigravity-cli` are mounted from the host and survive normal
stop/start as well as container replacement. Other files under `/root/.gemini`
are not part of that durable mount.

Antigravity print mode streams plain assistant text. It does not currently
provide Remote's structured tool cards or usage totals. It can resume its
conversation while the CLI brain directory remains present; a fork starts a
fresh Antigravity conversation.

A loose chat probes any Antigravity state configured on the Remote host, but
Remote provides no host `agy` sign-in UI and loose chats have no usable project
Terminal. Use a project chat for the supported Antigravity sign-in flow.

## Background tasks

Open **Agent activity** above the composer to see foreground and background
subagents. Select **View** beside an agent, then expand a command to read
the full command and its recorded output. Other tools show their inputs and
results. The harness decides which agents to use and what to run. The panel
is read-only and can only show calls the harness reports.

Subagents stay visible after they finish and when you send another prompt.
Load older messages to see delegations from earlier turns. The panel also
shows background jobs from the latest prompt. If there are no subagents,
the panel is called **Background tasks**.

A reply can arrive while a task is still running. You can queue your next
prompt while the session finishes. **Unknown** means Remote cannot verify the
outcome. Check the result before repeating work that could have side effects.

## Running-state rules

- A chat permits one active prompt run at a time.
- Separate chats can run in parallel.
- While a chat is working, its header reads the provider name and **Working**;
  the sidebar shows a spinner.
- A second prompt entered in that chat is queued in the loaded page rather than
  started concurrently.
- Select **Cancel** or press Escape to request cancellation of the current run.

The server enforces the one-run-per-chat lock, but queued prompts are a browser
feature. See [Prompts, context, and conversation](04-prompts-context-and-conversation.md)
for queue persistence and recovery behavior.

## Isolation warning for loose chats

These controls are also shown for **Loose chat**, but the execution boundary is
different. A loose chat runs its approval-free provider CLI directly as the
backend service user on the host—root in production—not inside a project
container. Use a project chat unless fully trusted host-level execution is
intended.

## Architecture references

- [Chat and agents](../02-workspaces/04-chat-and-agents.md)
- [Projects and containers](../02-workspaces/03-projects-and-containers.md)
- [The philosophy of remote](../01-overview/00-philosophy.md)
- [Threat model](../threat-model.md)
