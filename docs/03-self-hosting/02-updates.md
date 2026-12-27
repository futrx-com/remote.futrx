# Updates

This page explains how to update Remote from the app or the command line, what each kind of update does and what it keeps.

## Update from the app

Only administrators can update Remote. While an administrator has Remote open, it checks for a new release when the page loads and then every hour. A check never installs anything.

1. When a release is ready, the sidebar shows **Remote update available**. Select **Review updates**. You can also open **Settings → Updates** at any time and select **Check for updates**.
2. Read the release notes.
3. Select the update button. Its label shows the kind of update:
   - **Deploy 0.52.1** for a patch release.
   - **Update infrastructure to 0.53.0** for a minor or major release.
4. Keep Remote open. It shows progress and the **Installer log**, and reconnects by itself after Remote restarts. Other open sessions switch to the new version on their own.

![Settings → Updates after an update to 0.52.0, with release notes and the installer log](../assets/screenshots/settings-updates.webp "Settings → Updates after a finished update.")

If an update fails, read the **Installer log**, fix the cause and select **Retry update to …** or **Retry deploy of …**.

The same page lists **App updates** for installed apps. See [Using apps](../01-overview/03-using-apps.md).

## Patch, minor and major updates

Release numbers look like `MAJOR.MINOR.PATCH`, for example `0.52.1`.

| Update | Example | What it does | Downtime |
| --- | --- | --- | --- |
| Patch | `0.52.0` → `0.52.1` | Rebuilds and restarts Remote. The server setup, base image and project containers stay as they are. If the new version doesn't start, Remote puts the previous one back when it safely can. | A short reconnect |
| Minor or major | `0.52.1` → `0.53.0` | Updates the server setup and agent CLIs, and rebuilds and restarts Remote. If the release changes the base image, such as its Ubuntu or Node version, it also rebuilds that image and replaces idle project containers made from the old one. | A short reconnect, or several minutes if containers are replaced |

While containers are being replaced, Remote doesn't accept new prompts.

Remote tries to skip containers where an agent is still working, but this check can miss a running agent. Install minor and major updates when no agent is working.

## What an update keeps

Every update keeps:

- everything in `/opt/remote.futrx/data`: users, settings, chats, project secrets and saved agent accounts;
- each project's files in `/workspace`;
- each project's agent sign-ins, sessions and settings;
- installed apps and their data.

A minor or major update that replaces a project's container removes:

- anything installed in a project container outside `/workspace`, such as packages added with `apt`. To get those tools back by itself, put the install commands in an executable `/workspace/setup.sh`. Remote runs it as root after it replaces the container. If the script fails, Remote can start an **Automatic setup repair** chat to fix it.

Every update also resets `/opt/remote.futrx` to the release, so don't edit files there.

## Update from the command line

Run the full updater on the server:

```bash
sudo bash /opt/remote.futrx/infra/update.sh
```

It always takes the minor or major path, even for a patch release. It installs the latest release unless you choose one.

| Option | What it does |
| --- | --- |
| `--ref=0.53.0` | Install this release instead of the latest. |
| `--skip-workspaces` | Update the server and Remote, but keep the current base image and project containers. Use it while agents are working. |
| `--include-busy` | Also replace containers where an agent is running. This stops those runs. |
| `--help` | Show the usage. |

For example, to update now without touching any project container:

```bash
sudo bash /opt/remote.futrx/infra/update.sh --skip-workspaces
```

To rebuild the base image and replace every idle project container, even if nothing changed:

```bash
sudo /opt/remote.futrx/backend/remote-infra upgrade-workspaces
```

Running the installer again is a full repair of the server setup, not the normal way to update. See [Operations](03-operations.md#recover).

## Version telemetry

Remote reports its version to `https://remote.futrx.com/api/telemetry/version` once after you install it or change version, then at most once every seven days. A report holds only the version and a random installation ID, which Remote keeps in `/opt/remote.futrx/data/telemetry`. It sends no hostname, users, projects, chats, prompts or code. Development and QA builds never report. There is no setting to turn it off.
