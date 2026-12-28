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

| Tab | What you can do |
| --- | --- |
| **Info** | See the container's state, resources, network and agent versions. Select **Repair network** if the project has no internet. |
| **Settings** | Rename, start, stop, restart or delete the project. |
| **Secrets** | Store API keys and other values for agents. |
| **Applications** | Install apps in this project. See [Use apps](../01-overview/03-using-apps.md). |
| **Sharing** | Choose who can use the project and create [public preview links](04-previews.md#share-a-preview-publicly). |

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

Agents can use a protected secret but never see it. Remote keeps the value on the server, sends the agent's requests to the site itself, and adds the value on the way. An agent that needs a key tells you what to enter.

1. Create a new key at the site, with as few permissions as it offers. Agents may already have read an older one. Use a key the site generates, of at least 16 characters. An agent could guess a password a person made up.
2. Open the **Secrets** tab and select **Add protected secret**.
3. Enter a **Name**, such as `HCLOUD_TOKEN`, and the **Value**.
4. Enter the **Site**: the address of the API the key is for, such as `api.hetzner.cloud/v1`. If you're not sure, ask your agent.
5. Select **Save**.

Agents can use it from their next run. You can't show the value again. To send it to another site, you have to enter it again.

Everything else is optional and under **Advanced**.

### Limit what agents can do with it

Agents can make every request the key allows at that site. To limit them, change **Advanced → Allowed requests**. Select **View only**, or write one rule per line.

A rule is a method and a path, which starts after the site address. `*` stands for one part of the path and `**` for the rest. Everything no rule allows is refused.

| Rule | Allows |
| --- | --- |
| `* /**` | Everything |
| `GET /**` | Reading everything |
| `POST /servers/*/actions/reboot` | Rebooting any server |
| `FETCH /owner/*` | Cloning and pulling every Git repository of `owner` |
| `PUSH /owner/repo` | Pushing to one repository, and pulling from it |

Reading can reveal other secrets. Allow only the paths an agent needs if a site shows keys or passwords in its answers.

### Choose where the key goes

Remote puts the key where the agent's tool sends it: in a login header, a username or password, or a URL parameter such as `api_key`. If a site wants it somewhere unusual, your agent asks you to choose the place under **Advanced → How the site expects it**.

### Connect a tool

An agent gets the address for its requests in a variable named after the secret, such as `API_KEY_URL`. Some command-line tools read their address from a variable of their own. Agents can set it for each command. To set it for `setup.sh`, terminals and services too, enter its name under **Advanced → Address variable**.

| Tool | Name | Site | Address variable |
| --- | --- | --- | --- |
| `hcloud` | `HCLOUD_TOKEN` | `api.hetzner.cloud/v1` | `HCLOUD_ENDPOINT` |
| `wrangler` | `CLOUDFLARE_API_TOKEN` | `api.cloudflare.com/client/v4` | `CLOUDFLARE_API_BASE_URL` |

### Use it in setup.sh, terminals and services

`setup.sh` can use every protected secret while it runs. It gets the same variables as an agent. A script that calls a site directly must send its requests to the address variable instead, for example `curl "$API_KEY_URL/servers"`.

Terminals, services and scripts can use a secret only with **Advanced → Also let terminals and services use it** on. They find the placeholder and an address that keeps working in `/workspace/.env`. The address works only from this project's container. With this on, an agent can use it between its runs too, but still only for the requests you allow, and without seeing the value.

Remote rewrites `/workspace/.env` when you turn this on, as it does when you add a normal secret. Lines you added to that file yourself are lost.

The Terminal app doesn't load your secrets by itself, neither these nor normal ones. Run `set -a; source /workspace/.env; set +a` in it first. Do that again, and restart your services, after you add or change such a secret.

### Use it for Git

For GitHub, create a fine-grained token limited to the repositories the agent needs, and enter `github.com` as the site. Git then works with the addresses your repositories already have, including `git@github.com:owner/repo.git`. The same goes for `gitlab.com` and `codeberg.org`. For another Git server, also add `FETCH` or `PUSH` rules under **Advanced → Allowed requests**.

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
