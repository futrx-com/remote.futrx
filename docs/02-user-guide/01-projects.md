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

## Share a project

1. Open the **Sharing** tab.
2. Under **Project access**, enter the person's email and select **Add**.

The person must already be a user on the server. Admins add users in [**Settings → Users**](05-settings.md#users). Members can use everything in the project, including its chats, files, secrets and apps. To take access away, select the remove button next to their email.

Every member gets the same access. Admins can change what people may do in [**Settings → Permissions**](05-settings.md#permissions).

## Loose chats

When a project exists, the home screen also offers **Loose chat**. A loose chat isn't part of a project. It runs directly on the server, has no project files and every user can see it. Loose chats appear under **Other chats**. Use a project for normal work.
