# Projects

This page shows you how to create, run and delete projects, store secrets and share a project with teammates.

A project is a separate workspace on your server for one piece of work. It has its own container, its own files in `/workspace` and its own chats. See [How Remote works](../01-overview/04-how-it-works.md) for what is kept when a container restarts.

## Create a project

1. In the sidebar, select **+** next to **Projects**. On an empty server, select **New project** in the middle of the page.
2. Enter a **Project name**. Use lowercase letters, numbers and dashes.
3. Select **Create project**. Setting up the container can take a minute.
4. Select **New chat** under the project.

## Use the sidebar

- **New chat** at the top starts a chat in the project you have open, or the one you used last.
- **Search** finds projects, chats and messages. Press Ctrl+K (Cmd+K on a Mac) to search from anywhere.
- Select a project to show or hide its chats. Drag projects to reorder them.
- A spinning icon means an agent is working. A blue dot means new output you haven't read.
- Point at a project to show the gear icon, which opens project settings, and a button to start a chat in it.
- Point at a chat and open its menu to **Rename**, **Mark as read** or **Mark as unread**, **Fork chat** or **Delete** it.

If a project has a problem, a short message such as **Project setup failed** appears under it. Select **Details** to open its settings.

## Open project settings

Point at the project in the sidebar and select the gear icon.

| Tab              | What you can do                                                                                                             |
| ---------------- | --------------------------------------------------------------------------------------------------------------------------- |
| **Info**         | See the container's state, resources, network and agent versions. Select **Repair network** if the project has no internet. |
| **Settings**     | Rename, start, stop, restart or delete the project.                                                                         |
| **Secrets**      | Store API keys and other values for agents.                                                                                 |
| **Applications** | Install apps in this project. See [Use apps](../01-overview/03-using-apps.md).                                              |
| **Sharing**      | Choose who can use the project and create [public preview links](04-previews.md#share-a-preview-publicly).                  |

## Start, stop or restart a project

On the **Settings** tab, under **Project lifecycle**:

- **Start project** starts a stopped project. If the container is missing, Remote creates a new one.
- **Stop project** shuts the container down. Your files in `/workspace` stay.
- **Force restart** kills every process and starts the container again. Use it when the project is stuck.

Admins can also set **CPU cores**, **Memory** and **Disk quota** on this tab.

![The project Settings tab with resource limits and the Project lifecycle buttons](../assets/screenshots/project-settings.webp "Resource limits and lifecycle controls on the Settings tab.")

## Delete a project

Only admins can delete a project. This can't be undone.

1. On the **Settings** tab, select **Delete project**.
2. Type the project name and select **Delete project**.

Remote removes the container, the project's files, its settings and its chats.

## Add secrets

Secrets are environment variables, such as API keys, for the agents in a project.

1. Open the **Secrets** tab.
2. Enter a name, such as `STRIPE_API_KEY`, and its value.
3. Select **Add**.

Agents get the value on their next run. Remote also writes secrets to `/workspace/.env`. Every member and agent in the project can read them. To change one, select **edit** next to it.

For a real login or API key, use a protected secret instead.

## Protect a secret

Remote keeps the key on the server. Your agent gets a placeholder and a private URL for Remote's gateway. The gateway adds the key when it calls the site you choose.

**The agent can do anything the key allows.** For example, give it a read-only key to list servers without letting it delete them.

1. Have the site generate a new key of at least 16 characters. Choose the fewest permissions you need.
2. Open the **Secrets** tab and select **Add protected secret**.
3. Use the name your tool expects, such as `HCLOUD_TOKEN`. Paste the key into **Value**.
4. In **Site**, enter the API address, including any fixed path, such as `api.hetzner.cloud/v1`. Your agent can tell you the name and site.
5. Select **Save**.

Agents can use the key on their next run. Remote won't display the saved value again. To change the site, enter the key again.

### How the agent uses the key

When the agent runs `hcloud server list`, `hcloud` reads the placeholder from `HCLOUD_TOKEN` and the gateway URL from `HCLOUD_ENDPOINT`.

```mermaid
sequenceDiagram
    accTitle: Listing servers with a protected Hetzner key
    accDescr: The tool sends a placeholder to Remote. Remote calls Hetzner with the real key and checks the reply before returning the server list.
    participant T as hcloud
    participant G as Remote gateway
    participant S as Hetzner API
    T->>G: List servers<br/>with placeholder
    G->>S: List servers<br/>with real key
    S-->>G: Server list
    Note over G: Check reply<br/>for the key
    G-->>T: Server list
```

The gateway replaces any copies of the key it recognizes in the response headers and body. The site still receives the real key and can store or share it. [Choose a site you trust](../03-self-hosting/04-security.md#what-remote-doesnt-protect).

**Seeing a placeholder in a webhook?** Check the request headers too. The original gateway added a bearer token when a request had no login and left the body unchanged. See [the planned POST flow](../../backend/internal/modules/vault/README.md#request-substitution-and-response-redaction).

### Use it in setup.sh, terminals and services

`setup.sh` can use all protected secrets while it runs. In scripts, use the gateway URL, for example `curl "$API_KEY_URL/servers"`. A direct request to the site bypasses the gateway, so it gets no key from Remote. `hcloud` and `wrangler` pick up the gateway URL automatically.

Turn on **Also let terminals and services use it** if a program needs access between runs. This also covers agents started through the [CLI API](../dev/agents/cli-api.md). Remote writes the placeholder and a lasting URL to `/workspace/.env`. That URL works only inside this project's container.

Remote rewrites `/workspace/.env` when you turn this on, as it does when you add a normal secret. Lines you added to that file yourself are lost.

The Terminal app doesn't load your secrets by itself, neither these nor normal ones. Run `set -a; source /workspace/.env; set +a` in it first. Do that again, and restart your services, after you add or change such a secret.

### Use it for Git

For GitHub, create a fine-grained token limited to the repositories the agent needs, and enter `github.com` as the site. Git then works with the addresses your repositories already have, including `git@github.com:owner/repo.git`. The same goes for `gitlab.com`, `codeberg.org` and other Git servers that accept a token as the password.

A fine-grained token covers one owner. For a second owner, add another secret with the site `github.com/second-owner`. GitHub's API is a different site, `api.github.com`, and needs a secret of its own.

### What doesn't work

- The site must be on the public internet and use HTTPS.
- A program that needs the real value itself, for example to sign something, can't use one. Give it a test value as a normal secret.
- SSH keys, database logins, WebSockets and downloads in parts aren't supported.

### Replace moved keys

An update moves the keys Remote knows how to protect out of your project secrets, once, a few minutes after it finishes: the Hetzner Cloud and Cloudflare API tokens. They keep their name and may do everything they could before, also in terminals and services. All other secrets stay readable, because Remote doesn't know which site they are for. A Hetzner or Cloudflare token stays readable too if `setup.sh` calls that site directly, or if the project already sets the tool's address variable. If a project has two tokens for the same service, only the one its tool reads moves.

Agents could read the moved keys before, so replace them. The sidebar lists them under **Replace your keys**:

1. Create a new key at the site.
2. Select the project in the notice, then **edit** next to the key.
3. Enter the new value and select **Save**.
4. Delete the old key at the site.

A key leaves the notice when you save a new value. **Don't show again** closes the notice for you only.

## Share a project

1. Open the **Sharing** tab.
2. Under **Project access**, enter the person's email and select **Add**.

The person must already be a user on the server. Admins add users in [**Settings → Users**](05-settings.md#users). Members can use everything in the project, including its chats, files, secrets and apps. To take access away, select the remove button next to their email.

Every member gets the same access. Admins can change what people may do in [**Settings → Permissions**](05-settings.md#permissions).

## Loose chats

When a project exists, the home screen also offers **Loose chat**. A loose chat isn't part of a project. It runs directly on the server, has no project files and every user can see it. Loose chats appear under **Other chats**. Use a project for normal work.
