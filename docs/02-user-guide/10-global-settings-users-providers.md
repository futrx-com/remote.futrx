# Global settings, users, and providers

Open **Settings** from the sidebar account area. Use it for your sign-in, notifications and server-wide choices. To change one project, use [the gear beside that project](09-project-settings.md).

## Appearance

Choose **System** to follow your device or choose **Dark** or **Light**. Wait for the saved state before leaving.

## Notifications

Enable push notifications on each device where you want alerts. Accept the browser’s permission request. Choose alerts for questions, completed work and failed runs where available. If alerts stop arriving, check browser and operating system permissions on that device.

## Harnesses

A harness is the program that runs an agent. Administrators connect accounts under **Settings → Harnesses**. **Built-in** lists Claude, Codex, Kimi and Antigravity. **Model providers** lets you use another model through Claude Code or Codex.

For first setup, connect Claude, Codex or Kimi. Later, use **Add account** to give each saved login a recognizable label. Choose **Authenticate new account** when prompted. Select the saved account you intend to use in each chat.

![Agent account settings](../assets/screenshots/03-agent-authentication-01m05s.webp)

### Connect Claude Code

Choose the Claude sign-in action. Open the Anthropic link, complete sign-in and paste the returned code into Remote. Choose **Submit code**. Check the connected status. Refresh the login if it expires.

### Connect Codex

Choose the ChatGPT device sign-in action. Open the verification page, enter the code and approve the intended account. Return to Remote and check the connection. For API billing, use the model provider option below.

### Use other models with Claude Code or Codex

You can keep working in Claude Code or Codex and choose a different provider’s model. For example, connect MiniMax to use its models with either program. The provider bills the selected key separately from a Claude or ChatGPT subscription.

### Use an API key with Claude Code or Codex

1. Open **Harnesses → Model providers → Add provider**.
2. Under **Run with**, choose **Claude Code** or **Codex**. Pick a compatible provider from the list. The available providers differ between the two.
3. Give the account a clear name and enter the provider’s API key. Choose **Add provider**. Remote checks the key before saving it.
4. Open a project chat and choose the new entry, such as **MiniMax (Claude)** or **MiniMax (Codex)**. Pick the account and model.

You can save several keys per provider. These choices appear in project chats only. MiniMax accepts pay-as-you-go and Token Plan keys. The latter can report plan limits in **Usage**.

Removing a provider removes all its saved keys from Remote. Existing chats keep their history. To invalidate a key elsewhere, also revoke it with the provider.

### Connect Kimi

Add a labeled account under **Kimi authentication**. Start authentication, open the verification page and approve the displayed code with your Kimi account. Check **Saved accounts**. Use **Save current login** if offered for an existing sign-in.

### Use Antigravity

1. Under **Antigravity authentication**, choose **Add account**, enter a label and choose **Authenticate new account**.
2. Follow the Google link. Copy the code from the Antigravity page back into Remote and choose **Submit code**.
3. Check **Saved accounts**. Open a chat and choose Antigravity, the account and a model.

An existing project-local sign-in made with `agy` can still work when no Remote login is configured. It belongs to that project’s shared environment. Choose **Refresh models** after changing it. Antigravity does not complete the first server setup step.

### Who can use a connected account

The person signed into Remote and the provider account used by a chat can be different. People using the same account share its quota. Chats using the same Claude, Codex or Kimi subscription take turns so the agent can refresh that login safely. Different accounts can run in parallel.

Remote supplies saved logins for runs. A new Terminal shell does not automatically receive them. Separate account folders help keep sessions organized. They do not make a shared workspace safe for mutually untrusted people.

## Users

The server has one local administrator login. Invited users sign in with Google. There is no public registration.

### Configure Google OAuth

Create a web client in Google Cloud. Copy the callback address shown under **Settings → Users** exactly into the client configuration. Save its client ID and secret in Remote and confirm Google sign-in is enabled. Protect the server and backups that store this secret. Review [the access model](../02-workspaces/02-auth-users-and-access.md) before inviting users.

### Add a user

Enter the person’s Google email, choose **member** or **admin** and select **Add**. Give a member access through [Sharing](09-project-settings.md#sharing) in each relevant project. An administrator can already access every project.

### Change a role

Use the role control beside an invited user. Check the new role before saving. Keep the local administrator account. Remote protects it and the final administrator against removal or demotion.

### Remove a user

Choose the remove action and confirm. Also review project memberships, permissions, preview links, shared sign-ins and credentials that person may have copied.

## Permissions

Administrators can inspect permission definitions, group rules into roles, bind roles to users and make direct assignments. Check whether each change applies to the whole platform or one project. Verify the result with the affected person. Restricting one screen cannot prevent every way of accessing data inside a shared workspace.

## Security

- For a local password login, use **Change password** to set a new password.
- Set up two-factor authentication with an authenticator app. Store recovery codes away from your device. Enable **Alert on depleted recovery codes** to get a reminder when supplies run low.
- Enable **Single active session** to sign out other devices when you sign in again. Leave it off to use a phone and laptop at the same time.
- Enable **Sign-in history** to keep a record of devices and locations used for your account.

## Usage

Administrators can compare tokens, runs and active projects by day, user, project, provider or model. Check **Plan limits** for connected accounts that report them. See [Usage and cost](../02-workspaces/10-usage-and-cost.md) for what the figures include.

## Audit log

Administrators can filter and export recorded server activity. For your own login activity, use **Security → Sign-in history**. An audit entry records the action Remote observed. It does not describe every change an agent made inside a project.

## Email

Configure outgoing mail under **Email**. Use the Gmail preset with an app password or enter the SMTP details from your mail provider. Send a test email and check the recipient before relying on delivery.

## Updates

Administrators can choose **Check for updates**. Review the proposed changes, make backups and coordinate a maintenance window before installing. Checking alone never starts an update. Infrastructure updates can interrupt projects.

| Version | Where to look |
| --- | --- |
| 0.48.0 | Choose **Review updates** from the sidebar or open **Settings → Updates** to check Remote and app updates together. |
| 0.47.1 | Check Remote under **Settings → Updates**. Check apps under **Settings → Applications → Marketplace**. |

Use **Retry release notes** if the notes fail to load. Recheck project health after updating.

## Info

Check server uptime, CPU, memory, storage, network and Remote process information here. Choose **Refresh** for a current reading. For one project's usage, open its own **Info** tab.

## Sign out

Use **Sign out** in the account area when you leave a shared device. This ends your Remote session on that device. Agent accounts and websites open in the project's shared Browser have separate sign-ins.

## Access summary

Account and device preferences belong to the signed-in person. Administrators manage users, server-wide agent connections, permissions and updates. Project members work within their project permissions. See [Feature reference](13-feature-reference.md) for a quick comparison.
