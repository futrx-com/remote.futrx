# Publish your app

This page explains how to ship your app, from your private repository through review and a signed release to an install or update on a Remote server.

## How it works

1. You write the app in a private `remote-app-<id>` repository.
2. You set the release `version`, run the checks and open a pull request.
3. FutrX reviews it, builds the compiled archives, signs the catalog and publishes the release.
4. An admin adds or updates the app in **Settings → Applications → Marketplace**.

## Get your repository

1. Sign in at [Create an application](https://remote.futrx.com/apps/create/) with your GitHub account. A FutrX owner approves your username once.
2. Enter a name, an ID and a description. The ID never changes. It names the repository, the package folder and your permission keys.
3. Accept the invitation to `remote-futrx-apps/remote-app-<id>`.

If setup stopped halfway, open `https://remote.futrx.com/apps/create/?resume=<id>` with the same account.

Your app lives in `applications/<first letter>/<id>/`. The repository includes the SDK tools (`tools/check`, `tools/dev`, `tools/release`), pinned to a Remote version. `CONTRIBUTING.md` lists the tool versions. Keep your source private.

## Build the first version

```sh
git clone --branch release/1.0.0 https://github.com/remote-futrx-apps/remote-app-<id>.git
cd remote-app-<id>
```

Keep `version` at `1.0.0` until the first release is published. The app needs a working host backend or container command. In the package `README.md`, describe how to install, use and remove the app and what data it keeps. Fill in the `## 1.0.0` section of `CHANGELOG.md`.

Test it as described in [Testing](06-testing.md), including a `tools/dev` preview.

## Submit for review

```sh
tools/check
git add -- applications CHANGELOG.md
git commit -m "Add report sharing"
git fetch origin main --tags
tools/check origin/main
git push -u origin HEAD
```

Open a pull request from `release/X.Y.Z` into `main`. Complete the template: privileges, network access, storage, cleanup, licenses and test results. Don't change `.github/`, `.development/`, `tools/` or `AGENTS.md`. The checks reject it.

If a check fails, read the annotations in its run, fix the problem on the same branch and push again. Passing checks still need a human review.

## Release

After the merge, FutrX builds static Linux archives for amd64 and arm64 from the reviewed commit, signs the catalog and publishes it through [futrx-com/remote-applications](https://github.com/futrx-com/remote-applications). You don't tag, upload or sign anything. A merge is not a release. If a merged version doesn't appear, ask your reviewer.

Servers read the catalog from `https://remote.futrx.com/api/marketplace/v1/`, verify its signature with a key built into Remote, and check each archive's SHA-256.

## Install or update

An admin opens **Settings → Applications → Marketplace** and selects **Add to server**, or **Update to X.Y.Z** for an app the server already has.

Adding an app installs nothing. Then:

- for one project: **Project settings → Applications → Available → Install in project**
- for the whole server: **Settings → Applications → Installed → Install globally**

After an update, check the installed version and that existing data is still there. End-user steps: [Use apps](../../01-overview/03-using-apps.md).

## Release the next version

Start from a clean, current `main` before you edit anything:

```sh
git switch main
git pull --ff-only origin main
tools/release 1.0.1
```

`tools/release` creates the `release/1.0.1` branch, sets the version and adds a changelog section. Then build, test and submit as before.

| Change | From 1.0.0 to |
| --- | --- |
| Fix | 1.0.1 |
| Compatible feature | 1.1.0 |
| Breaking change | 2.0.0 |

A published version never changes. To fix a bad release, publish a higher version. Remote offers an update only when the signed catalog lists the installed version as one the new release replaces.

## Install a private build

A server admin can run an app that isn't in the marketplace, such as an internal tool. Remote doesn't review or sign a private build, so the admin who uploads it is responsible for reviewing its source. Its code can reach host data, project data and signed-in sessions.

1. Run `./tools/build` in your app repository. Use a numeric `MAJOR.MINOR.PATCH` version and keep the app ID stable.
2. Open **Settings → Applications → Installed**, turn on **Developer Mode** and select **Upload private application**.
3. Choose the ZIP in `dist/` for the Linux architecture shown.
4. Install the app in a project or globally, as for a marketplace app. The usual permissions apply.

To update it, raise the version and upload again. Remove it like any other app. Turning Developer Mode off blocks new uploads and keeps installed apps.

Developer Mode is off by default. Remote refuses an upload when:

- its ID belongs to a marketplace app, or the signed catalog can't be read to check that;
- the ZIP is over 64 MiB, unpacks to over 192 MiB or holds more than 8192 files.

Remote no longer runs apps uploaded as source. When a server upgrades, an app with a signed marketplace release is replaced by it. Any other source package is moved to `$DATA_DIR/app-packages/legacy-source/` and listed as inactive under **Developer Mode**. Rebuild it with the SDK and upload the ZIP.

Admins can also use the API: `GET` and `PUT /api/applications/developer` read and change Developer Mode, and `POST /api/applications/developer/upload` takes the ZIP as `application/zip`.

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
| `backend/` source next to the executables | Releases ship compiled code only |
| More than 8192 files, over 192 MiB unpacked, or too little disk space | Size limits protect the server |
| Anything the catalog loader rejects | Problems surface when the app is added, not at install |

A refused release leaves the previous version untouched.
