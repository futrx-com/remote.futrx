# Project settings

Open the gear beside a project in the sidebar. Check the project name at the top before sharing work, entering a credential or stopping a service.

| If you want to… | Choose |
| --- | --- |
| Check whether the project is healthy | **Info** |
| Rename, start, stop or restart it, or adjust its limits | **Settings** |
| Give the project access to another service | **Secrets** |
| Add a browser, editor, scheduler or another tool | **Applications** |
| Invite a teammate or share one preview | **Sharing** |

## Info

Choose **Refresh** for a new snapshot. Check the container state, CPU and peak memory if work is slow. For a missing preview check the network address. For missing files check the workspace mount. The page also reports the operating system, disks, installed agent tools and resource limits.

![Project information and agent versions](../assets/screenshots/01-project-container-info-00m37s.webp)

### Repair project networking

If the project is running but lacks a usable IPv4 address, find the network section under **Info** and choose **Repair network**. Refresh and check for an address other than loopback. If several projects are affected, ask the administrator to check the host network.

## Settings

Edit **Project name** and choose **Save** to change the display name. The container and workspace retain their original slug, so existing preview addresses keep using it.

![Resources and lifecycle controls](../assets/screenshots/02-project-resources-00m40s.webp)

### Set resource limits

Administrators can set **CPU cores**, **Memory** and **Disk quota**. Leave an override blank to inherit the server default. Check effective values before choosing **Save limits**. **Reset to defaults** removes the overrides.

The standard profile targets six CPU cores, 4 GiB of memory and 2,000 processes. Lowering memory can end running processes. Disk quota covers the container root disk. Workspace files and mounted agent folders still use space on the server outside that quota.

### Start, stop, and force-restart

| Control | Effect on the project |
| --- | --- |
| **Start project** | Starts the container or recreates it if missing, reconnecting persistent folders |
| **Stop project** | Stops running processes and keeps the workspace |
| **Force restart** | Interrupts processes immediately, then starts the container again |

Coordinate with teammates first. After a container replacement, check that required packages are available. If Remote reports automatic setup repair, use **Open repair chat** to see its progress before starting another repair.

### Delete a project

Only administrators can delete a project. Copy important files and configuration to a separate backup, confirm the project name, then select **Delete project** and follow the confirmation.

Deletion removes the workspace, agent folders, access list and secrets. Chat records are stored separately and may remain. Deleting a project is neither a backup nor a guarantee that every record is erased.

## Secrets

Store service credentials in **Secrets** instead of pasting them into chat. Use credentials limited to the project’s needs. **Anyone who can run commands or agents in the workspace may be able to read its secrets**, even if they can’t open the Secrets screen.

![Adding a multiline project secret](../assets/screenshots/21-project-secrets-17m20s.webp)

### Add a secret

1. Choose **Secrets** and enter a name such as `REPORT_API_KEY`. Start with a letter or underscore, then use letters, digits or underscores.
2. Enter the value, including any required line breaks, and choose **Add**.
3. Restart the service that needs the value. Ask the agent to check that the variable exists without printing it.

### Reveal, edit, or delete

Reveal values only in private. Use **Edit** and **Save** to replace a value, or confirm deletion to remove it. If someone may have seen a credential, revoke or rotate it at the issuing service as well.

### Where values go

Remote stores secrets in a restricted plaintext file on the server and writes them to the project’s managed `/workspace/.env`. Keep that file out of Git, shared archives and web responses.

New agent runs receive project values subject to provider-specific rules. Remote also tries to set single-line values in the container environment. Multiline values can be read through the managed file or the agent environment. Existing processes keep their old environment and a failed sync can leave an older copy. [Check stale values](12-troubleshooting.md#secrets-and-sharing).

## Applications

Choose **Available** to add a tool, review its requested permissions and choose **Install in project**. Check **Installed** for its status and controls. Ask an administrator to add missing apps from the marketplace. See [Using apps](../01-overview/03-using-apps.md).

## Sharing

For a client who only needs to try a running app, create a [public preview link](06-previews.md#share-one-preview). Add a project member when you want them to work alongside you.

### Share a project with a teammate

1. Ask an administrator to register the person under **Settings → Users**.
2. Open the project’s **Sharing** tab, enter the exact registered email and select **Add**.
3. Ask the person to open the project from their own device.

Members work with the same chats, files, apps and browser sessions. For separate customer credentials, use separate projects.

### Remove a member

Find the email in **Sharing**, select the remove action and confirm. Review outstanding preview links and rotate any credentials the person could have copied. An administrator can still access every project. A member cannot remove the final member.

## Project-settings permissions

Members normally manage the project lifecycle, membership, secrets and project name. [Server permissions](10-global-settings-users-providers.md#permissions) can change those defaults. Resource limits and project deletion require an administrator.

See [Projects and containers](../02-workspaces/03-projects-and-containers.md) and [Threat model](../threat-model.md).
