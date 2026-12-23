# Troubleshooting

This page lists common problems and how to fix them.

## Sign-in

- **The sign-in page says no one has set up this server.** The person who installed Remote runs `sudo remote setup-token` on the server and opens the setup link it prints. See [Install](../03-self-hosting/01-install.md).
- **"... is not invited to this server."** An admin must add your exact Google email in **Settings → Users**.
- **"The administrator must sign in with the local password."** The admin uses the email and password form, not **Sign in with Google**.
- **"You don't have access to an AI provider yet."** An admin must assign you an agent account in **Settings → Users**. The page continues by itself once that's done.
- **You lost your authenticator app.** Enter one of your recovery codes instead of the authenticator code. Then, in **Settings → Security**, select **Disable two-factor authentication** and set it up again on your new device.

## Projects

- **The sidebar shows "Project setup failed" or "Needs attention".** Select **Details** under the project. On the **Settings** tab, select **Start project**. If Remote is already repairing the setup, select **Open repair chat** to watch.
- **A new project fails because the disk is full.** Free up space on the server, then try again.
- **The project is stopped or the container is missing.** Open project settings and select **Start project**. Your `/workspace` files are still there.
- **The project is frozen or out of memory.** Select **Force restart** on the **Settings** tab. An admin can give the project more memory or CPU on the same tab.
- **The project has no internet.** On the **Info** tab, select **Repair network**.
- **Software disappeared after an update or restart.** Only `/workspace` is kept when Remote replaces a container. Ask the agent to put the install steps in `/workspace/setup.sh` so Remote can run them again.

## Agents and chats

- **An agent is locked or missing in the model picker.** An admin must connect it in **Settings → Harnesses** and assign you an account in **Settings → Users**. DeepSeek Harness and other providers' models, such as **MiniMax (Claude)**, appear only in project chats. See [Agents and accounts](03-agents-and-accounts.md).
- **The picker says "No authorized accounts."** Ask an admin to assign you an account.
- **The agent says it isn't signed in, or its login expired.** An admin opens **Settings → Harnesses**, finds the account and selects **Reconnect**.
- **"This chat's account is no longer available."** Open the model picker and choose another account.
- **A model you expect is missing.** Make sure the project is running. Open the model picker and select **Refresh**.
- **A queued prompt didn't send.** Queued prompts stay on the device where you wrote them. Open the chat there, or type the prompt again.
- **A chat shows a clock icon.** The run was interrupted, for example by a server restart. Send the prompt again.

## Previews

- **A preview won't load.** Check that the project and the app are running, the app listens on `0.0.0.0`, and its port is between 1024 and 65535. See [Previews](04-previews.md#when-a-preview-wont-load).

## Apps

- **A panel such as Terminal, File Manager or Browser is missing.** The app isn't installed in this project. Open project settings, select **Applications**, then **Available**, and install it. If the app isn't listed there, an admin must add it from **Settings → Applications → Marketplace**. See [Use apps](../01-overview/03-using-apps.md).
- **An app shows "Needs attention".** Its install failed. Select **Retry**.

## Still stuck

An admin can check the server's logs and services. See [Operations](../03-self-hosting/03-operations.md).
