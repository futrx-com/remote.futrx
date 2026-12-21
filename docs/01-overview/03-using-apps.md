# Use apps

This page explains how to add, install, open, update and remove apps such as the browser, terminal and file manager.

Remote's extra tools are apps, and a new server has none. An admin adds an app to the server from the marketplace. Then project members install it in their project. An app can add a panel beside the chat, a skill for your agents, or a background service.

## Apps you can add

The **Marketplace** in **Settings → Applications** shows the current list. Apps include:

| App | What it does |
| --- | --- |
| Browser | A web browser shared by you and your agents. Sign in to sites yourself, watch the agent work, and take over at any time. |
| Terminal | A shell in the project's container, docked beside the chat. |
| File Manager | Browse, search, preview and download the project's files. |
| Git History | Review commits and diffs, and switch a repository to an earlier commit. |
| Scheduled Tasks | Ask an agent to do something later or on a schedule. Results come back to the same chat, even when Remote is closed on your device. |
| Code Server | A VS Code editor inside Remote for one project. |
| Hello Remote | A sample app that developers use to test an installation. |

## Add an app to the server

Only admins can do this.

1. Open **Settings → Applications**. You can also select **Applications** in the sidebar.
2. Select **Marketplace**.
3. Find the app, read its description and **Permissions**, and select **Add to server**.

The app now appears under **Installed**, but no project has it yet.

![The Marketplace tab in Settings → Applications, listing Browser, Code Server, File Manager, Git History and Hello Remote](../assets/screenshots/settings-applications-marketplace.webp "Settings → Applications → Marketplace.")

## Install apps from your server

To install an app in one project:

1. In the sidebar, point at the project and select the gear icon to open its settings.
2. Select **Applications**, then **Available**.
3. Select **Install in project** next to the app.
4. Check the settings and select **Install**. Select **View progress** to watch the installer log.

To install an app for the whole server (admins only):

1. Open **Settings → Applications** and stay on **Installed**.
2. Expand the app and select **Install globally**.

An app that runs inside projects is then installed in every existing project. Projects you create later need their own install.

## Open an app

Open a chat in the project. Apps with a panel add an icon to the chat header. Select the icon to open the panel beside the chat. To see every panel, select **Open a surface**.

Apps without a panel add a skill for your agent or run in the background.

## Update an app

When an app has a new version, the sidebar shows **App update available**.

1. Select **Review updates**, or open **Settings → Updates**.
2. Under **App updates**, select **Update to** next to the app.

Running copies update right away. Stopped copies update the next time they start.

## Stop or remove an app

1. Open **Applications** in the project's settings, or **Settings → Applications** for server-wide copies.
2. Under **Installed**, expand the app.
3. Select **Stop** to pause it, or **Uninstall** to remove it. You can't undo an uninstall.

To take an app off the server, an admin opens **Settings → Applications**, expands the app and selects **Remove from server**. This uninstalls every copy first, including the app's data in dedicated containers.

If an install fails, the app shows **Needs attention**. Select **Retry** to remove the failed attempt and install again.

## Blocked apps

FutrX can block an app version that turns out to be harmful. Your server stops it within about 20 minutes and shows **Blocked by FutrX** with the reason. Its data is kept, and nobody can install or start that version.

Update the app if a newer version is offered, or wait until the block is lifted. Then an admin selects **Start**. It doesn't restart by itself.

## Before you add an app

An app's interface runs inside your Remote page, and its backend can run on the server. Add only apps you trust. Remote marks apps that an admin uploaded with Developer Mode as **Private · Unverified**. FutrX hasn't checked those. To build your own, see [Installable applications](../dev/installable-applications/README.md).
