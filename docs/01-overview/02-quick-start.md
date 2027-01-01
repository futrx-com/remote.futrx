# Quick start

This page takes you from an empty server to your first agent chat.

## What you need

- A fresh Ubuntu or Debian server with root or `sudo` access.
- Ports 80 and 443 open, including in your cloud provider's firewall.
- SSH login with a key. The installer turns off SSH password login, so check that your key works first.
- A hostname for Remote, such as `remote.example.com`.
- An account for Claude Code, Codex, Kimi or Antigravity.

## 1. Point DNS at the server

Point three DNS names at your server's public IP address: `remote.example.com` for Remote itself, `*.remote.example.com` for installed apps, and `*.dev.remote.example.com` for project previews. A free DuckDNS name also works and needs no extra records. See [Install](../03-self-hosting/01-install.md) for all DNS options.

## 2. Run the installer

Connect to the server over SSH and run this command with your own hostname:

```bash
curl -fsSL https://remote.futrx.com/get | sudo bash -s -- remote.example.com
```

Use the bare hostname, without `https://`. The installer sets up the server, HTTPS and the base image for project containers. Let it finish.

## 3. Create the admin account

1. On the server, run:

   ```bash
   sudo remote setup-token
   ```

   It prints a one-time link such as `https://remote.example.com/?token=...`. The link works for 30 minutes. Run the command again if it expires.
2. Open the link on your device.
3. Enter an **Admin email** and a **Password**, confirm the password, and select **Create admin account**.

Keep the link private. Whoever uses it first becomes the admin.

## 4. Connect an agent

On **Connect an AI provider**, pick Claude Code, Codex, Kimi or Antigravity and select **Add account**. For Antigravity, sign in with Google, paste the authorization code into Remote and choose a plan if prompted.

Once the workspace opens, go to **Settings → Users** and assign the saved account to yourself under **Harness accounts**.

You can connect more agents and accounts later in **Settings → Harnesses**. See [Agents and accounts](../02-user-guide/03-agents-and-accounts.md).

## 5. Create a project

1. Select **New project** on the start screen, or the **+** next to **Projects** in the sidebar.
2. Enter a **Project name**. Use lowercase letters, numbers and dashes.
3. Select **Create project**. Remote creates the project's container. This can take a minute.

![The New project dialog with a Project name field](../assets/screenshots/new-project.webp "The New project dialog.")

## 6. Start a chat

1. In the sidebar, point at the project and select **New chat in this project** (the pencil icon).
2. Pick an agent and model in the message box.
3. Describe what you want, for example "Create a small web page that says hello and serve it on port 3000", and select **Send**.

The agent works on your server. You can close Remote and check back later from your device.

## Next steps

- [Use apps](03-using-apps.md) to add a browser, terminal, file manager or Git history.
- [Open a preview](../02-user-guide/04-previews.md) of the app your agent is running.
- [Add users](../02-user-guide/05-settings.md) so other people can sign in.
- If something goes wrong, see [Troubleshooting](../02-user-guide/06-troubleshooting.md).
