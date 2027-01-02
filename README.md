<p align="center">
  <a href="https://remote.futrx.com/">
    <img src=".github/assets/remote-futrx-on-dark.png" alt="Remote by FutrX" width="300">
  </a>
</p>

<h1 align="center">Give every AI project its own computer.</h1>

<p align="center">
  Run Codex, Claude Code, Kimi, and Antigravity, or Claude Code and Codex with models such as MiniMax, in separate, always-on Linux workspaces on your own server.
  Use everything from your device: chat, terminal, files, Git, live previews, and a shared browser.
</p>

<p align="center">
  <a href="https://remote.futrx.com/"><strong>Website</strong></a>
  ·
  <a href="https://docs.remote.futrx.com/"><strong>Documentation</strong></a>
  ·
  <a href="#quick-start"><strong>Install</strong></a>
  ·
  <a href="https://github.com/futrx-com/remote.futrx/issues"><strong>Roadmap</strong></a>
</p>

![Remote showing an AI conversation beside a live application preview](docs/assets/readme/feature-live-preview.webp)

## What is Remote?

Remote is an open-source, self-hosted home for AI coding agents.

Think of every project as its own server-side computer:

- It has a durable workspace, processes, ports, settings, and agent sessions.
- Codex, Claude Code, Kimi, and Antigravity, including Claude Code and Codex with other providers' models such as MiniMax, can work in the same project without moving files between tools.
- The work keeps running on your server when you close your laptop.
- You can watch, review, edit, restart, or take over from your device.

Remote is not another AI model. It gives the models you already use a complete place to work.

## A real project, end to end

These screenshots come from a real Remote project. An agent created the Orbit
Tasks demo, made two Git commits, started its server, and left the app running
for Remote to discover and preview.

### Create a project and let an agent work

<table>
  <tr>
    <td width="33%" valign="top">
      <img src="docs/assets/readme/feature-create-project.webp" alt="Creating a new isolated project in Remote">
      <br>
      <strong>Isolated project computers</strong><br>
      Name a project and Remote prepares its durable workspace, container, ports, and provider homes.
    </td>
    <td width="33%" valign="top">
      <img src="docs/assets/readme/feature-agent-chat.webp" alt="A completed Codex run in a Remote project chat">
      <br>
      <strong>Durable agent conversations</strong><br>
      Follow Markdown output plus provider-supported reasoning, grouped tool calls, questions, and usage. Queue or cancel work while it runs, then rewind or fork when you want another direction.
    </td>
  </tr>
</table>

<p align="center">
  <img src="docs/assets/readme/feature-project-navigation.webp" alt="Remote project sidebar with chat-management controls" width="900">
</p>

The sidebar searches projects and chats, remembers project order, and reports
running or unread work. Expand a project to start another chat; hover a chat to
mark it read or unread, fork its history, or delete it.

### Choose the agent and shape each run

<table>
  <tr>
    <td width="33%" valign="top">
      <img src="docs/assets/readme/feature-model-picker.webp" alt="Remote provider and model picker showing Codex, Claude, MiniMax, Kimi, and Antigravity">
      <br>
      <strong>Agent integrations</strong><br>
      Switch among Codex, Claude Code, Kimi, and Antigravity, or run Claude Code or Codex with other providers' models, such as MiniMax, on your own API key. Model choices come from the provider tooling installed in the current project.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-skills-and-controls.webp" alt="Remote skill picker and per-run controls">
      <br>
      <strong>Skills and per-run controls</strong><br>
      Combine reusable project or host skills, then tune supported thinking, speed, mode, approval, and sandbox policies before the next prompt.
    </td>
  </tr>
</table>

### See the application

Every app a project serves is reachable at an authenticated project URL, and a
project member can hand out a time-boxed public link to one preview.

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-agent-browser.webp" alt="A shared Chromium session in the Remote Browser application">
      <br>
      <strong>One browser for agents and humans</strong><br>
      Install the Browser application for a shared Chromium session with a durable profile: sign in yourself when needed, watch the agent work, and take over the same page at any moment.
    </td>
  </tr>
</table>

### Open the actual workspace

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-files.webp" alt="Remote workspace file browser showing the demo project files">
      <br>
      <strong>Files without leaving the chat</strong><br>
      Browse a lazy-loaded tree, search by filename, download files or folders, preview supported media, and use an installed application's file opener when available.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-terminal.webp" alt="Remote container terminal verifying Git commits and a running service">
      <br>
      <strong>A live container terminal</strong><br>
      Install the Terminal application to install dependencies, inspect processes, run tests, or take over manually in a resizable terminal attached to the project computer.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-git-history.webp" alt="Remote Git history showing commits and a structured source diff">
      <br>
      <strong>Repository-aware Git history</strong><br>
      Install the Git History application to discover repositories, review commits and structured file diffs, and switch to an earlier commit, with a checkpoint commit first when the tree is dirty.
    </td>
  </tr>
</table>

### Run work later

Install the Scheduled Tasks application in a project and ask in normal language
for a one-time or recurring reminder. Tasks become active immediately and return
to the same chat even when Remote is closed on your device. The application clock action
lets you pause, resume, run and delete tasks.

### Operate and share each project

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-project-info.webp" alt="Remote project information showing container and operating system status">
      <br>
      <strong>Container observability</strong><br>
      Inspect state, OS, CPU, memory, disks, network, mounts, agent versions, and provider-auth synchronization from the project page.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-project-controls.webp" alt="Remote project resource and lifecycle settings">
      <br>
      <strong>Resource and lifecycle controls</strong><br>
      Administrators can set CPU, memory, and disk limits; start, stop, restart, or remove a project without entering its container.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-secrets.webp" alt="Remote project secrets editor with multiline value support">
      <br>
      <strong>Project-scoped secrets</strong><br>
      Add, reveal, edit, and remove environment values, including multiline PEM keys and JSON, without committing them to the workspace.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-sharing.webp" alt="Remote project sharing settings">
      <br>
      <strong>Explicit project membership</strong><br>
      Give registered users access to a project's chats, files, terminal, previews, secrets, and browser, then remove access from the same page.
    </td>
  </tr>
</table>

### Administer the whole Remote server

<table>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-agent-providers.webp" alt="Remote agent-provider authentication settings">
      <br>
      <strong>Provider connections</strong><br>
      Connect managed providers, review provider-specific setup instructions, and synchronize the appropriate host-managed state into projects.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-usage.webp" alt="Remote token usage dashboard">
      <br>
      <strong>Usage and plan limits</strong><br>
      Compare tokens, runs, and active projects by project, user, provider, model, or day, and see each subscription account's current plan limits.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-appearance.webp" alt="Remote system, dark, and light appearance preferences">
      <br>
      <strong>Per-device appearance</strong><br>
      Follow the operating system or choose a dark or light theme.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-notifications.webp" alt="Remote per-device notification settings">
      <br>
      <strong>Push notifications</strong><br>
      Opt in per device for agent questions, completed or failed runs, and application results while you are away.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-users.webp" alt="Remote server user and Google sign-in settings">
      <br>
      <strong>Server user management</strong><br>
      Configure Google sign-in, invite or remove users, and assign member or administrator roles.
    </td>
    <td width="50%" valign="top">
      <img src="docs/assets/readme/feature-security.webp" alt="Remote two-factor authentication and session security settings">
      <br>
      <strong>Account security</strong><br>
      Change your password and manage two-factor authentication, recovery codes, active-session policy, and sign-in history.
    </td>
  </tr>
</table>

<p align="center">
  <img src="docs/assets/readme/feature-updates.webp" alt="Remote built-in release checker and infrastructure updater" width="900">
</p>

Remote checks releases from the app. Patch updates rebuild the application;
major and minor releases can converge host infrastructure, rebuild the project
image, and recycle idle containers through a controlled administrator flow.

See the continuous five-step product tour at [remote.futrx.com](https://remote.futrx.com/#product-tour), or read the [user guide](docs/02-user-guide/README.md).

## What you get

- **One project computer per project** — an unprivileged LXC container with durable files and agent homes.
- **Your choice of agent** — use Codex, Claude Code, Kimi, or Antigravity, or Claude Code or Codex with other providers' models such as MiniMax, with provider-specific models, thinking, speed, mode, approval, and sandbox controls where supported.
- **Durable, inspectable conversations** — stream Markdown, reasoning, tools, questions, errors, and usage; queue, cancel, rewind, fork, mark unread, or continue later.
- **A complete development surface** — chat, files, uploads, reusable skills, and optional terminal, Git history, and editor applications.
- **Live applications** — Remote finds listening ports, creates project URLs, adds HTTPS, and shows the app beside the conversation.
- **A browser agents and humans can share** — reuse authenticated sessions, let an agent browse visually, watch it work, or take over.
- **Scheduled work** — install Scheduled Tasks and create one-time or recurring prompts that run later, even when Remote is closed on your device.
- **Controls outside the workspace** — manage access, secrets, CPU, memory, lifecycle, provider connections, usage, notifications, security, updates, and recovery from the Remote host.

## How it works

```mermaid
flowchart LR
    A["You<br>your device"] --> B["Remote host<br>identity, routing, lifecycle"]
    B --> C["Project computer<br>one unprivileged LXC container"]
    C --> D["Codex · Claude · Kimi · Antigravity<br>MiniMax and other models via Claude Code or Codex"]
    C --> E["Terminal · Git · files · optional editors"]
    C --> F["Browser · apps · HTTPS previews"]
```

The project computer is the capability boundary: agents can install tools, run servers, use Git, and browse inside it. The Remote host keeps authentication, routing, membership, and container lifecycle controls outside that boundary.

## Quick start

To use Remote on the same Linux machine without public DNS, follow [Run Remote locally](docs/03-self-hosting/05-run-locally.md). The steps below cover a public server.

### What you need

- A fresh Ubuntu or Debian server
- Root or `sudo` access
- A hostname pointing at that server — one you own, or a free one
- A working SSH key
- Ports 80 and 443 open

> [!IMPORTANT]
> The installer disables SSH password login. Confirm that key-based SSH access works before you run it.

### 1. Point DNS to the server

Every project gets its own HTTPS address, so Remote needs a hostname with wildcard subdomains under it. Pick whichever case describes you — HTTPS is automatic in all three, with free Let's Encrypt certificates issued and renewed for you.

**If you already own a domain,** use a subdomain of it. For a base domain such as `remote.example.com`, create these records, all pointing at your server's IP address:

| DNS name | Purpose |
| --- | --- |
| `remote.example.com` | Remote web app |
| `*.dev.remote.example.com` | Per-project application previews |
| `*.remote.example.com` | Installed project applications at `<label>--<project>` |

**If you want a free hostname,** [DuckDNS](https://www.duckdns.org) is the quickest, because it resolves every subdomain automatically and there are no DNS records to create:

1. Sign in with GitHub or Google.
2. Add a name such as `yourname`. You now own `yourname.duckdns.org`.
3. Replace the pre-filled IP address with **your server's** address, then select **update ip**. The page fills in the address of the computer you are browsing from, which is usually not your server.

Then install using `yourname.duckdns.org` as the hostname.

[deSEC](https://desec.io) is a good alternative, run by a non-profit and less likely to be filtered on corporate networks. It is a full DNS host rather than a wildcard service, so create the records from the table above under your `yourname.dedyn.io` name.

> [!NOTE]
> Free dynamic-DNS providers are community-run with no uptime guarantee, and some corporate networks block all of `*.duckdns.org` because of unrelated abuse elsewhere on it. If a preview link refuses to open at the office, that is usually why, and a domain you own avoids it.

**If you have neither,** a domain costs around $10 a year and gives you the shortest, most reliable URLs. Register one and follow the first case.

### 2. Install Remote

Connect to the server and run:

```bash
curl -fsSL https://remote.futrx.com/get | sudo bash -s -- remote.example.com
```

Replace `remote.example.com` with the hostname you set up above. The installer downloads Remote, installs its dependencies, builds the workspace image, starts the services, and enables HTTPS.

#### Pseudonymous version telemetry

Starting with `0.21.0`, Remote reports its version once after installation or a
version change, then at most weekly. The payload is only the version and a
random, stable installation ID; the collector adds a receipt timestamp and
retains reports for three months. No hostname, user, project, provider, chat,
prompt, source code, or resource data is sent. `dev` and `qa-*` builds do not
report, and pre-`0.21.0` installations are not counted.

See [Updates](docs/03-self-hosting/02-updates.md#version-telemetry)
for cadence and counting limitations.

### 3. Create your first project

1. When Remote starts for the first time, it prints a one-time setup link to
   the server's log. To see it, connect to the server and run:
   `journalctl -u remote.futrx --since "-10 min" | grep -A2 "first-time setup"`.
   The link looks like `https://remote.example.com/?token=...` and works for
   30 minutes. If it has expired or you lost it, run `sudo remote setup-token` on
   the server to print a fresh one. The setup data is root-owned; omit
   `sudo` if you are already root.
2. Open that link on your device and create your administrator account —
   this is the login you'll use to manage the server. Only someone who can
   read that link on the server (not just visit the page) can do this, so a
   stranger who finds the URL cannot claim the server before you do.
3. On **Connect an AI provider**, sign in with Codex, Claude Code, Kimi, or
   Antigravity. In **Settings → Users**, assign the saved account to yourself.
   Remote supplies saved logins when you run a chat. Fresh project terminals
   do not automatically inherit these logins. Chats using the same Claude,
   Codex, or Kimi subscription account take turns so the CLI can renew its
   login safely. Different accounts can run in parallel.
4. Select **New project**.
5. To run Claude Code or Codex with another provider's models, such as MiniMax, open **Settings → Harnesses**, select the **Model providers** tab, then **Add provider**. Pick the CLI and the provider, and save a named API key. MiniMax takes a pay-as-you-go or a Token Plan key. See [Use other models with Claude Code or Codex](docs/02-user-guide/03-agents-and-accounts.md#other-models-with-your-api-key).
6. Start a chat and describe what you want in normal language.
7. To send email from this server, open **Settings → Email** and choose the Gmail preset
   (address plus an app password; the Google account needs 2-Step Verification
   enabled to generate a 16-character app password) or configure a custom SMTP server.

Remote will show the agent's progress. When the work is ready, review it in the chat, terminal, file manager, Git history, live preview, or an installed editor.

## Security in plain language

Remote is designed to reduce the blast radius of agent work, not to promise an air gap:

- Projects use separate unprivileged LXC containers, but they share the host kernel.
- The host administrator can access project data and controls.
- Secrets given to a project are readable by agents working in that project.
- Durable storage survives routine container replacement, but it is not a backup.

To change a password, open **Settings → Security → Password**. Enter your current password, a different new password and its confirmation, plus an authenticator or recovery code if two-factor authentication is enabled. Other sessions are signed out and this device stays signed in. Google-only accounts do not show this card.

Before using Remote with valuable code or credentials, read the [security model and known limitations](docs/03-self-hosting/04-security.md) and the [security policy](SECURITY.md).

## Updating

Administrator workspaces check for new releases on opening and hourly while
visible. An **Update available** notice in the sidebar opens **Settings → Updates**
to read its release notes and install the release. Checking for a release never installs it automatically.

The in-app updater selects the deployment path from the release version:
patch releases rebuild and restart only the frontend/backend application,
while major or minor releases also converge host infrastructure, rebuild the
workspace image and replace outdated containers when that image changed.
Every update stops any running agent.

To force a full infrastructure convergence from the server, run:

```bash
sudo bash /opt/remote.futrx/infra/update.sh
```

The full updater preserves project files and provider homes. It stops any running agent, so coordinate a maintenance window if people are working. See [Updates](docs/03-self-hosting/02-updates.md) for details.

## Learn more

- [Documentation](https://docs.remote.futrx.com/) — operator and user guides
- [Development guidelines](.development/README.md) — where the rules and checks for each part of the code live
- [Frontend guardrails](.development/guardrails/frontend/README.md) — architecture rules and checks for frontend changes
- [Backend guardrails](.development/guardrails/backend/README.md) — architecture rules and checks for backend changes
- [How Remote works](docs/01-overview/04-how-it-works.md) — projects, containers, agents, and what persists
- [Contributing](CONTRIBUTING.md) — issues, pull requests, and the contribution workflow
- [Issue tracker](https://github.com/futrx-com/remote.futrx/issues) — bugs, ideas, and roadmap

## License

Copyright © 2026 FutrX.

Remote is free software licensed under the [GNU Affero General Public License v3.0](LICENSE). You may self-host, modify, and redistribute it under the AGPL's terms. If you offer a modified version as a network service, the AGPL requires you to make the modified source available to its users.
