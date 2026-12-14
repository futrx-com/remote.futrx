# Global settings, users, and providers

Open **Settings** from the account footer or the collapsed sidebar gear. The
page has six tabs: **Appearance**, **Notifications**, **Harnesses**, **Users**,
**Updates**, and **Info**.

## Appearance

Choose how Remote looks on the current device:

- **System** follows the browser or operating-system preference.
- **Dark** always uses the dark theme.
- **Light** always uses the light theme.

The preference is saved to your Remote user settings. Wait for the **Saved** state before leaving if the network is slow.

## Harnesses

For an administrator, the **Harnesses** list is generated from the server's
ordered harness catalog. **Built-in** opens first and
lists the harnesses Remote ships with (Claude, Codex, Kimi, Antigravity).
**Model providers** lists the providers you have added to run Claude Code
or Codex with other models. **Run settings** lists harnesses with a saved account or a signed-in host.
Each card uses the module label, authentication mode, current normalized
status, and provider-owned instructions. Managed authorization-code and device
flows expose the appropriate controls; external providers show their sign-in
instructions without a host-login button; a no-auth module is reported ready
without login controls.

Claude, Codex, and Kimi authentication is host-wide and administrator-managed.
Sign in once on the parent host; Remote then seeds those provider credentials
into project containers. Claude Code and Codex with other providers' models
use API keys you save in Remote. Antigravity uses a project-local sign-in
flow; both are described below.

![Administrator view of Claude, Codex, and Kimi authentication](/assets/docs/screenshots/03-agent-authentication-01m05s.webp)

### Set harness defaults

Open **Settings → Harnesses → Run settings** and select a connected harness.
Each harness appears once, even when it has several accounts. Vendor pairings
have their own settings. You need the `agents.options.manage` permission,
which administrators have by default.

For example, select **Claude**, set **Background task wait** to **30 minutes**,
then select **Save changes**. That gives background tasks longer to finish
after Claude replies. Other run limits still apply.

![Run settings for two Claude accounts](/assets/docs/screenshots/harness-run-settings.webp)

Changes apply to future launches for every user and project. Kimi's default
model only applies to new sessions without a selected model. Use **Discard**
to undo edits or **Reset to defaults** followed by **Save changes** to clear
all overrides for the selected harness.

### Connect Claude

1. Open **Settings → Harnesses**.
2. Under **Claude authentication**, choose **Sign in with Claude**.
3. Open the displayed Anthropic authorization link.
4. Complete sign-in in the new tab.
5. Paste the returned code into Remote.
6. Choose **Submit code**.
7. Wait for **Subscription signed in**.

Use **Refresh Claude login** to replace an expired or unwanted host credential.
When Remote detects the completed login, it requests a refresh for model
catalogs currently open in that browser. A project probe sees the credentials
currently present inside its container, so if a later run propagates new host
credentials, choose **Refresh models** again afterward.

### Connect Codex

1. Under **Codex authentication**, choose the device-login action.
2. Open the verification URL.
3. Enter the displayed device code.
4. Approve the OpenAI account.
5. Return to Remote and wait for the connected state.

Remote may also detect a configured API key, but subscription/device authentication is the intended shared-host flow.

### Use other models with Claude Code or Codex

Remote can run Claude Code or Codex against another provider's models with
your own API key. Each provider you add becomes its own entry in the chat's
agent list, named after the provider and the CLI, such as **MiniMax (Claude)**
or **MiniMax (Codex)**. Until a provider has a key, chats do not list it.

| CLI | Providers |
| --- | --- |
| Claude Code | OpenRouter, Anthropic API, MiniMax, GLM (Z.ai), DeepSeek, Kimi (Kimi platform), Vercel AI Gateway, Together AI, Fireworks AI, DeepInfra, Novita AI, Hugging Face, Ollama Cloud, StepFun, Xiaomi MiMo, LongCat, SiliconFlow, MiniMax China, GLM China, Kimi China |
| Codex | OpenRouter, OpenAI API, xAI, MiniMax, GLM (Z.ai), DeepSeek, Kimi (Kimi platform), Vercel AI Gateway, Together AI, DeepInfra, Novita AI, StepFun, Xiaomi MiMo, LongCat, MiniMax China, GLM China, Kimi China |

Codex offers only providers that document OpenAI's Responses API, which it
needs. Subscription plans whose terms allow only interactive use, such as
Kimi Code, Alibaba's Coding and Token Plans, and Volcengine's Coding Plan, are
not offered, since Remote runs these CLIs unattended. The Anthropic API and
OpenAI API entries bill your API key by the token, apart from the Claude and
Codex subscriptions.

To add one:

1. Open **Settings → Harnesses**, switch to the **Model providers** tab, and
   choose **Add provider**.
2. Under **Run with**, pick **Claude Code** or **Codex**, then pick a provider.
   The dialog shows only the providers that CLI can use and you have not
   added yet.
3. Follow the link to get a key from the provider, check the account label,
   paste the key, and choose **Add provider**. Remote asks the provider whether
   it takes the key before saving it.
4. In a project chat, pick the new entry, such as **MiniMax (Claude)**, and one
   of its models.

You can save several keys for one provider and pick one per chat, as with
other saved accounts. The trash button on a provider's card removes it with
all its keys; chats stop listing it, and chats that used it keep their history.

These harnesses run in project chats only. Each keeps its own CLI home, such
as `/root/.withclaude/minimax` or `/root/.withcodex/deepseek`, so its sessions and
settings never mix with your Claude or Codex login. This is runtime
separation, not a security boundary: container root can read every provider
home mounted in that project. Remote passes the chat's key to the CLI in an
environment variable, never on its command line, and never shows it again
after saving. These harnesses offer no effort or Fast settings: each provider
decides how much its models reason.

**MiniMax (Claude)** and **MiniMax (Codex)** take a Token Plan (`sk-cp-…`) or
a pay-as-you-go key; for a Token Plan key, Remote shows the plan's limits in
**Usage**.

### Connect Kimi

1. Under **Kimi authentication**, choose **Add account** and give the account
   a label.
2. Choose **Authenticate new account**, open the verification URL, and enter
   the displayed code.
3. Approve the account.
4. Return to Remote and wait for the account to appear under
   **Saved accounts**.

Add as many Kimi Code accounts as you like and pick one per chat, as with
Claude and Codex. A Kimi login made before saved accounts keeps working while
no account is active; **Save current login** in the **Add account** form keeps
it as a saved account.

### Use Antigravity

Antigravity signs in with a Google account from **Settings → Harnesses**:

1. Under **Antigravity authentication**, choose **Add account** and give the
   account a label.
2. Choose **Authenticate new account** and open the Google sign-in link.
3. Sign in, copy the code Google's Antigravity page shows, paste it into
   Remote, and choose **Submit code**.
4. Wait for the account to appear under **Saved accounts**, then select
   **Antigravity** and a model in a chat.

You can save several Google accounts and pick one per chat. Each account runs
with a home of its own, so its conversations and tokens never mix with
another account's; your Antigravity settings, rules, plugins, and skills are
shared by every account. A login made before saved accounts keeps working
while no account is active; **Save current login** keeps it as a saved
account.

Without a login in Remote, a login made by running `agy` in a project's
**Terminal** keeps working in that project. Its files under
`/root/.gemini/antigravity-cli` are a durable provider-home mount, shared with
everyone who can access the project. Remote cannot observe that terminal
login, so choose **Refresh models** after it.

Antigravity does not satisfy Remote's initial provider gate because Remote
cannot observe external auth authoritatively. A server administrator must still
connect one of the current gate-eligible modules: Claude, Codex, or Kimi.

### Shared-provider implications

- Every user and project shares the same host Claude, Codex, and Kimi accounts
  and their quotas.
- Those three provider credentials are copied into project credential
  locations.
- An agent that can read its project credential files can act with that provider authority.
- Claude, Codex, and Kimi homes are durable but separate by provider format, not separate security principals.
- Re-authentication can affect every project.
- Antigravity is project-local rather than host-wide, but its credential state
  is still readable by container root and shared by everyone with authority in
  that project.
- Claude Code and Codex with other providers' models run only in projects.
  Their named API keys are installation-wide and administrator-managed; the
  account selected in a chat determines which key is injected into that run
  and whose quota it uses.

Non-admins can use connected providers but cannot connect or refresh them.

## Users

Remote has one local password administrator. Additional users sign in through Google OAuth and must be registered before they can enter.

### Configure Google OAuth

Administrator steps:

1. Create an OAuth web client in Google Cloud.
2. Add the callback URL shown in **Settings → Users**.
3. Copy the Google client ID and client secret into Remote.
4. Save and confirm that Google sign-in is enabled.

The Google client secret is stored on the host in plaintext with restrictive file permissions.

> **Current authentication caveat:** Remote authorizes Google users by normalized email, does not check Google's `verified_email` claim, does not bind invitations to the immutable Google `sub`, and does not enforce a hosted-domain (`hd`) restriction. Treat invitations on custom domains with care and read the [threat model](../threat-model.md) before enabling multi-user access.

### Add a user

1. Open **Settings → Users**.
2. Enter the user's exact Google-account email.
3. Choose **member** or **admin**.
4. Choose **Add**.
5. Add a member to specific projects through each project's **Sharing** tab.

There is no public sign-up. A successful Google identity that is not in the user directory is denied.

### Change a role

Administrators can promote a member to admin or demote an invited admin to member.

- An **admin** can manage global providers, Google OAuth, users, all projects, resource limits, and deletion.
- A **member** sees only projects where their email is a member, plus any loose chats.

The local administrator cannot be removed or demoted. Remote also prevents removal or demotion of the final administrator.

### Remove a user

1. Find the user under **Users**.
2. Choose the remove action.
3. Confirm that access should end.

Removal blocks future authenticated requests for that email. Sessions are stateless 30-day tokens and have no individual revocation UI; deleting a user is the practical access-control lever.

## Updates

Administrators see an **Update available** notice near the sidebar's settings
controls when a newer release is found. The notice remains accessible as a
download icon when the sidebar is collapsed, and appears in the mobile drawer.
Select it to open **Settings → Updates** directly.

![Update available notice above the sidebar account footer](../assets/update-available-notice.png)

Remote checks when an administrator opens the workspace and hourly while the
page is visible. Returning to a hidden tab or reconnecting also checks if the
previous attempt was at least an hour ago. Members do not run these checks or
see the notice. Failed checks are shown in **Updates** without interrupting chats.

Use **Check for updates** for an immediate check. Installing still requires an
administrator to select the update action; discovery never starts an update.
The notice is hidden while an update is running.

The Updates screen displays the release notes recorded in the offered
version's tagged commit—the same text used by the release workflow. Opening
the screen reads that commit locally, fetching the tag from the installation's
origin if needed using its existing Git credentials. No additional API or
token is needed. If the notes cannot be loaded, use **Retry release notes**;
checking for and installing updates still work independently.

![Release notes shown before the update action](../assets/update-release-notes.png)

## Info

Use **Info** to inspect the parent host rather than one project container.

The page reports:

- current account email and role;
- server URL and collection time;
- CPU model, usage, load, and core counts;
- total, used, available, cached memory, and swap;
- filesystem mounts, capacity, used space, and free space;
- interfaces, addresses, and traffic counters;
- operating system, kernel, architecture, Go version, and uptime;
- backend PID, goroutines, file handles, heap, and system memory;
- configured application and storage paths.

Choose **Refresh** for a new point-in-time sample. These readings are operational observations, not performance guarantees.

## Sign out

Use the sign-out control in the account footer. This clears the platform session cookie from the browser. It does not disconnect host-wide agent-provider accounts.

## Access summary

| Settings action | Admin | Member |
| --- | ---: | ---: |
| Change own appearance | Yes | Yes |
| View own account and server information | Yes | Yes |
| Connect or refresh agent providers | Yes | No |
| Add, replace, or remove other providers' API keys | Yes | No |
| Sign in to Antigravity inside an assigned project | Yes | Yes |
| Configure Google OAuth | Yes | No |
| Add, remove, promote, or demote users | Yes | No |

For the full sign-in state machine and proxy checks, see [Authentication, users, and access](../02-workspaces/02-auth-users-and-access.md).
