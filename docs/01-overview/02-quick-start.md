# Install Remote

Set up Remote on a Linux server, connect an agent and create a project you can reopen from your phone. If someone invited you to their server, [sign in with your invitation](../02-user-guide/01-first-run-and-sign-in.md) and skip installation.

## Prepare a server

Use a fresh Ubuntu or Debian server with administrator access. Choose a cloud server with a public IPv4 address. Keep it online if you want agents or scheduled tasks to work around the clock. Allow web traffic on ports 80 and 443.

> **Check your SSH key first.** Open a second terminal and confirm that you can sign in to the server with your key. The installer disables SSH password login. Keep your original connection open during setup.

Remote is open source. You supply the server and your agent accounts. Your hosting and AI providers may charge for their services.

## Choose a web address

Choose a hostname for Remote. If you own a domain, point all three names below at the server’s public IP address. Replace `remote.example.com` with your own hostname in each record.

| DNS name | What opens there |
| --- | --- |
| `remote.example.com` | Remote itself |
| `*.remote.example.com` | Installed apps that open in a separate tab |
| `*.dev.remote.example.com` | Previews of sites running in your projects |

For a free address, create a name at [DuckDNS](https://www.duckdns.org/). Set the IP to your **server’s public address**. The prefilled address may belong to your laptop’s network. DuckDNS resolves subdomains automatically, so you only need the one name.

## Run the installer

Connect to your server, replace the example hostname and run the command there. Use just the hostname, without `https://` or a trailing slash.

```bash
curl -fsSL https://remote.futrx.com/get | sudo bash -s -- remote.example.com
```

The installer selects the latest release by default. It prepares the server, sets up HTTPS and creates the base image for new projects. Allow it to finish. For details about system changes, version reporting and recovery, see [Deployment and operations](../04-operations/09-deployment-and-operations.md).

## Create the administrator account

Find the one-time setup link in the server log.

```bash
sudo journalctl -u remote --since "-10 min" | grep -A2 "first-time setup"
```

Open the link privately and follow the prompts to create your administrator account. The link expires in 30 minutes. If you lost it or it expired before setup, run the following command on the server to issue a new one. The previous link stops working.

```bash
sudo remote setup-token
```

## Connect an agent

When **Connect an AI provider** appears, sign in with Claude, Codex or Kimi. Follow the [sign-in steps for your account](../02-user-guide/01-first-run-and-sign-in.md#connect-your-first-agent).

Once setup is complete, open **Settings → Harnesses**. A harness is the program Remote runs for you, such as Claude Code or Codex. You can connect another account here later. Chats using the same subscription account may need to take turns.

- **Antigravity** supports saved accounts. Follow its Google sign-in prompts in Remote.
- To use another provider’s models through Claude Code or Codex, open **Model providers → Add provider**. [Connect a key](../02-user-guide/10-global-settings-users-providers.md#use-an-api-key-with-claude-code-or-codex) for a supported provider such as MiniMax. Keep the key out of chat.

See [Accounts and providers](../02-user-guide/10-global-settings-users-providers.md) for the available choices on your server.

## Create a first project

1. Select **New project**, name it **weekly-brief** and select **Create project**.
2. Open **New chat** under that project. Check the project name and the selected agent.
3. Send this request.

> Create a file named brief.md with three headings for this week’s decisions, open questions and next steps. Leave space under each heading. Tell me where you saved it.

Ask the agent to read the file back. If you want to open it yourself, [add File Manager](03-using-apps.md). Sign in to the same server on your phone and open **weekly-brief** to continue.

If the project stays offline or a run is waiting, use the [troubleshooting guide](../02-user-guide/12-troubleshooting.md).
