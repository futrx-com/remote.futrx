# Publish your app

This page explains how to ship your app, from your private repository through a GitHub release to an install or update on a Remote server. To run an app on your own server only, see [Private apps](#private-apps).

## How it works

1. You write the app in a private `remote-app-<id>` repository, in feature branches and `main`. Merging puts nothing live.
2. When a version is ready, you publish a GitHub release. This asks FutrX to check it.
3. If something needs fixing, the release becomes a draft again. You fix it and publish the same version again.
4. When it passes and FutrX approves it, FutrX signs it and it goes live in **Settings → Applications → Marketplace**.

## Get your repository

1. Sign in at [Create an application](https://remote.futrx.com/apps/create/) with your GitHub account. A FutrX owner approves your username once.
2. Enter a name, an ID and a description. The ID never changes. It names the repository, the package folder and your permission keys.
3. Accept the invitation to `remote-futrx-apps/remote-app-<id>`.

If setup stopped halfway, open `https://remote.futrx.com/apps/create/?resume=<id>` with the same account.

Your app lives in `applications/<first letter>/<id>/`. The repository includes the SDK tools (`tools/check`, `tools/build`, `tools/dev`), pinned to a Remote version. `CONTRIBUTING.md` lists the tool versions. Keep your source private.

## Build the app

```sh
git clone https://github.com/remote-futrx-apps/remote-app-<id>.git
cd remote-app-<id>
git switch -c my-change
```

Keep `version` at `1.0.0` until the first version is live. The app needs a working host backend or container command. In the package `README.md`, describe how to install, use and remove the app and what data it keeps.

Test it as described in [Testing](06-testing.md), including a `tools/dev` preview. Then check, commit and push:

```sh
tools/check
git add applications
git commit -m "Add report sharing"
git fetch origin main
tools/check origin/main
git push -u origin HEAD
```

Open a pull request into `main`, or merge it yourself. Don't change `.github/`, `.development/`, `tools/` or `AGENTS.md`. The checks reject it.

## Publish a release

1. Set `version` in `application.json` and merge it into `main`.
2. In your repository on GitHub, open **Releases** and select **Draft a new release**.
3. Create a tag named `v` plus the same version, for example `v1.0.0`. Keep **Target** on `main`.
4. Write what changed. Include new access, new network addresses and anything users must do when they update.
5. Select **Publish release**.

Publishing asks for a check. It doesn't put your app live. The release shows where it is:

| On GitHub | Meaning |
| --- | --- |
| **Pre-release** | The check is running, or the release is waiting for FutrX |
| **Draft** | The check found something to fix. See the issue in your repository |
| **Latest** | This version is live |

The check builds static Linux archives for amd64 and arm64 from the tagged commit. It installs, updates, restarts and removes the app on a temporary server, and looks for security problems. FutrX sends your app's source code and scan results to DeepSeek for an automated security review.

After FutrX approves the release, the same archives are published through [futrx-com/remote-applications](https://github.com/futrx-com/remote-applications) with a signed catalog. Servers read the catalog from `https://remote.futrx.com/api/marketplace/v1/`, verify its signature with a key built into Remote, and check each archive's SHA-256.

## If something needs fixing

The problems are listed in one issue in your repository, which is updated on every try.

1. Fix them and merge into `main`. Keep the same version.
2. Open the draft under **Releases** and select **Publish release** again. It uses the latest commit on `main`.

## Install or update

An admin opens **Settings → Applications → Marketplace** and selects **Add to server**, or **Update to X.Y.Z** for an app the server already has.

Adding an app installs nothing. Then:

- for one project: **Project settings → Applications → Available → Install in project**
- for the whole server: **Settings → Applications → Installed → Install globally**

After an update, check the installed version and that existing data is still there. End-user steps: [Use apps](../../01-overview/03-using-apps.md).

## Choose the next version

The version must be higher than the one that is live. Tries that didn't go live don't count.

| Change | From 1.0.0 to |
| --- | --- |
| Fix | 1.0.1 |
| Compatible feature | 1.1.0 |
| Breaking change | 2.0.0 |

A live version never changes. To fix a bad release, publish a higher version. Remote offers an update only when the signed catalog lists the installed version as one the new release replaces.

## What an update does

When an admin applies a new release, Remote replaces the package. At once:

- the catalog entry, `ui/` and permission keys change;
- the old backend process stops. The new `bin/host` starts on the next call or event.

Then Remote reinstalls the container side of each copy whose version differs. Running and failed copies update now. Stopped copies update when they start. The steps are: preinstall, commands, `install.sh`, service, healthcheck and skills. Commands and skills the new release dropped are removed.

An update keeps:

- the container and the host port;
- values for env keys that are still declared, including generated passwords. New keys get their defaults, and removed keys are dropped;
- the backend's `DataDir` and agent turn records.

If a copy fails to update, the release stays applied and the copy shows `error`. Fix the cause, then select **Update** again. Remote retries without downloading again. A command or skill someone edited stops the update with `Managed file conflict`. Move the file aside and retry.

Don't rename permission actions or events in an update. Add new ones, and remove old ones in a later release.

## Blocked releases

FutrX can block a release that turns out to be harmful. The signed catalog then carries a `blocked` list:

```json
{ "blocked": [{ "id": "my-app", "versions": ["1.0.0"], "reason": "Leaks tokens." }] }
```

Empty or missing `versions` blocks every version. A server with marketplace apps reads the list at startup and then every 15 to 20 minutes. On a block:

- nobody can add, update to, install or start the version. The request answers `409` with the reason;
- running copies stop and keep their data. Copies in a stopped project stop again as soon as its container starts;
- admins see **Blocked by FutrX** and the reason next to the app.

When the block is lifted, or the app is updated to a version that isn't blocked, an admin selects **Start**. Nothing restarts by itself.

The server keeps the last verified list in `$DATA_DIR/applications/blocked.json`, so a block survives a restart and an unreachable marketplace. If an entry's versions can't be read, every version of that app is blocked. Private apps are never blocked, but a blocked ID stays reserved. Remote 0.53.0 and older ignore the list.

## Private apps

You can run your own app on a server where you are an admin, without FutrX. Start from the public [Remote app SDK](https://github.com/remote-futrx-apps/remote-app-sdk) and run `tools/build`. It writes one ZIP per CPU architecture to `dist/`.

1. Open **Settings → Applications → Installed** and turn on **Developer Mode**. It is off by default.
2. Select **Upload private application** and choose the ZIP for the architecture shown there.
3. Install the app like any other.

To update it, raise `version`, build and upload again. Turning Developer Mode off stops new uploads and keeps installed apps.

A private app is unsigned and nobody has reviewed it. It can run with the server's privileges and act as signed-in users, so upload only code you trust. Remote refuses an ID that the marketplace uses, and refuses every upload while it can't read the signed catalog. A ZIP can be up to 64 MiB.

## What a release archive holds

```text
application.json          its id and version must match the signed release
bin/host                  host backend, a static Linux executable
bin/container/<command>   container commands, static Linux executables
infra/                    install, preinstall and uninstall scripts
ui/                       browser extension
skills/<name>/SKILL.md    project skills
```

A release needs at least one executable. It never contains `backend/` source.

## What Remote refuses

| Refused | Why |
| --- | --- |
| A marketplace archive whose SHA-256 doesn't match the signed catalog | Only reviewed bytes are stored |
| No `application.json`, no `version`, or another ID or version | The files must match the release |
| A path outside the app folder, a symlink or a special file | A package holds regular files only |
| An executable that isn't a static Linux binary for this CPU, or an undeclared file in `bin/` | Remote runs only the verified executables |
| A blocked version | FutrX withdrew it |
| `backend/` source next to the executables | Releases ship compiled code only |
| More than 8192 files, over 192 MiB unpacked, or too little disk space | Size limits protect the server |
| Anything the catalog loader rejects | Problems surface when the app is added, not at install |

A refused release leaves the previous version untouched.
