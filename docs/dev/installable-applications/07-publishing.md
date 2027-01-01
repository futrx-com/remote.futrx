# Share your app

Choose a private ZIP for a server you administer or a Marketplace release
for other Remote users. [Set up the appropriate repository](README.md#start-here)
before you begin.

## Try a development build

Run `tools/check` and `tools/dev check` locally. To try the app in Remote,
upload a private build or [preview it on a disposable server](06-testing.md#try-it-on-a-test-server).

## Install a private build

Private builds are unsigned. Only install code you trust. It can access
server data and act as signed-in users.

1. Run `tools/build` from your app repository. It writes Linux ZIPs to `dist/`.
2. As an admin, open **Settings → Applications → Installed**. Enable **Developer Mode** and select **Upload private application**.
3. Choose the ZIP for the displayed architecture (`amd64` or `arm64`).
4. [Install the app](../../01-overview/03-using-apps.md#install-apps-from-your-server) in a project or globally.

For updates, increase `version` in `application.json`, rebuild and upload
again. Turning off Developer Mode stops new uploads and keeps installed apps.
Remote reserves Marketplace IDs and refuses private uploads if it can't
read the signed catalog.

## Submit to the Marketplace

**Publishing a GitHub release starts review.** Merging code into your app's
`main` branch only runs the repository checks.

Use the private repository from [Create an application](https://remote.futrx.com/apps/create/).
FutrX approves your GitHub account once and reviews each release.
If setup was interrupted, sign in with the same account and open
`https://remote.futrx.com/apps/create/?resume=<id>`.

FutrX builds the tagged commit, tests installation and scans the app.
The check sends your source and scan results to **Security Reviewer**,
an external AI service. Only submit code you have permission to share.

1. Set `version` in `application.json` to `1.0.0` for the first release. Document installation, upgrades, removal, retained data and licenses in the app's README.
2. [Test your changes](06-testing.md#run-the-checks) and merge your feature branch into `main`.
3. In the app repository, open **Releases → Draft a new release**. Target `main` and create the matching tag, such as `v1.0.0`.
4. Describe the changes, including new permissions, network access and upgrade steps. Select **Publish release**.

## What happens next

| GitHub status | What to do |
| --- | --- |
| **Pre-release** | Wait for checks. If they pass, the bot opens a Marketplace pull request (PR) for FutrX to review. |
| **Draft** | Read the issue in your app repository. Fix the problems on `main` and publish the draft again with the **same version**. |
| **Latest** | The signed release is live. Admins can add it under **Settings → Applications → Marketplace**. |

When FutrX merges the PR, it verifies the commit and packages, then signs
the catalog. You don't need to upload ZIPs or sign anything.

## Release the next version

Choose a number higher than the **live** version. For example, after `1.0.0`,
use `1.0.1` for a fix, `1.1.0` for a feature or `2.0.0` for a breaking change.
Repeat the submission steps with the new version and matching tag.
Never move or delete a live tag.

## What an update does

Remote replaces the package and restarts the host backend on its next call
or event. Running and failed installations update immediately. Stopped copies
update when started. The container, host port, backend data, agent records
and values for existing settings are preserved. Remote removes obsolete
commands, skills and settings.

If an update fails, fix the cause and select **Update** again. For a
`Managed file conflict`, move the edited file aside before retrying.
Keep existing permission and event names compatible across updates.

## Package reference

- Each archive includes `application.json` and at least one static Linux executable: `bin/host`, `bin/futrx-app` or a command in `bin/container/`. It can include UI files, scripts and skills. A FutrX app adds `futrx-app/app.json` and `futrx-app/frontend/dist/`. Keep source, dependencies and `.data` out of the ZIP.
- Remote verifies the signed catalog and archive hashes for Marketplace packages. It checks IDs, versions, architecture and file paths. A rejected package leaves the previous version intact.
- Limits are 64 MiB compressed, 192 MiB unpacked and 8,192 files. Use regular files without symlinks.
- Admins can read or change Developer Mode with `GET` or `PUT /api/applications/developer` and upload a ZIP with `POST /api/applications/developer/upload` as `application/zip`.
- Legacy source uploads no longer run. During migration, Remote replaces them with signed releases where available and moves the rest to `$DATA_DIR/app-packages/legacy-source/`. Rebuild those apps with the SDK.
