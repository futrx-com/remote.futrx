# First run and sign-in

Open the address of **your team’s Remote server**. If you have an invitation, [sign in with Google](#invited-user). If you installed Remote, use the private setup link from the server to create the first administrator.

## Claim a new server

1. After [installation](../01-overview/02-quick-start.md), find the one-time setup link in the server terminal. It expires after 30 minutes. Anyone who has it could claim the server, so keep it private.
2. Open that link in your browser. On **Create your admin account**, enter the admin email and a unique password of at least 12 characters.
3. Confirm the password and choose **Create admin account**. Save the login in your password manager.

If you see **Finish setup from the server terminal**, the ordinary address is missing the setup token. The person who installed Remote can print a fresh link on the server with the following command.

```sh
sudo remote setup-token
```

This command is for first setup. It won't reset an existing password. On older installations showing **Secure your admin account**, the existing administrator signs in with Google once and creates a local password.

## Connect your first agent

When **Connect an AI provider** appears, connect one of the following accounts. You can add the others later under **Settings → Harnesses**. A harness is the program that runs an agent, such as Claude Code or Codex.

![Authentication cards for Claude, Codex and Kimi](../assets/screenshots/03-agent-authentication-01m05s.webp)

### Claude Code

Choose **Sign in with Claude**, open the authorization link and complete sign-in. Paste the returned code in Remote and choose **Submit code**. Check for **Subscription signed in**.

### Codex

Choose **Sign in with ChatGPT**, copy the device code and open the verification page. Enter the code, approve the account and return to Remote. Start again if the code expires. **API-key login detected** is a different login from **ChatGPT signed in**.

### Kimi

Choose **Sign in with Kimi**. Copy the device code, open the verification page and confirm the code with your account. Return to Remote to check the connection.

After setup you can also [connect Antigravity](10-global-settings-users-providers.md#use-antigravity) or [use other models through Claude Code or Codex](10-global-settings-users-providers.md#use-an-api-key-with-claude-code-or-codex). Those choices do not complete the first connection step.

## Sign in after setup

### Local administrator

Enter the administrator email and password and choose **Sign in as administrator**. If prompted, enter the six-digit code from your authenticator or an unused recovery code and select **Verify**.

### Invited user

1. Ask your administrator to register your Google email under **Settings → Users** and add you to the relevant project.
2. Visit your server and choose **Sign in with Google**. Use the exact invited address.
3. If the project is missing, ask a member to check **Sharing**. A server account and project membership are separate.

Google sign-in requires [Google configuration](10-global-settings-users-providers.md#configure-google-oauth). If the server is waiting for an administrator to connect an agent, return after they finish.

## Roles and availability

Administrators manage the server and can open all projects. Members can usually create projects and work in those they join. [Permissions](10-global-settings-users-providers.md#permissions) can change the actions available to each person.

## Whose agent account are you using?

Your Remote sign-in identifies you. The agent account chosen for a chat determines whose provider quota that chat uses. Saved provider accounts can be shared across projects. Check the selected account before starting a large job.

On a shared device, choose **Sign out** when you finish. Review [security options](10-global-settings-users-providers.md#security) if your team uses several devices.

## Next steps

[Create a project](02-projects-and-sidebar.md) or see [how Remote controls access](../02-workspaces/02-auth-users-and-access.md).
