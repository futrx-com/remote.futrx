# Publish and update a Remote app

Each app has its own private GitHub repository. You write the code and
submit a pull request there. FutrX reviews the exact revision and handles
building, signing and distribution. The same process applies to free and
paid apps.

## Get your repository

1. Ask a FutrX owner to approve your GitHub username once. Sign in at
   [Create an application](https://remote.futrx.com/apps/create/) with that account.
2. Enter a name, a unique ID and a description. Keep the ID for the lifetime
   of the app. It determines the repository name and package path.
3. Accept the invitation to that repository. Copy the clone command on the
   confirmation screen. Each additional app gets a separate repository.
   Approval alone gives you no access to other publishers’ repositories.

Use Linux with Git, Bash, jq, tar, Node.js 22, npm and Go. Check
`CONTRIBUTING.md` in your repository for the exact tool versions.
Authenticate Git with an account that can access the private repository.

## Build the first version

For an app with ID `my-tool`, the portal prepares the following checkout.
Substitute your actual ID or use the command the portal gives you.

```sh
git clone --branch release/1.0.0 https://github.com/remote-futrx-apps/remote-app-my-tool.git
cd remote-app-my-tool
```

If you cloned `main` and see no application, run `git fetch origin` and
`git switch release/1.0.0`. The app appears on `main` after the first merge.
Skip `tools/start` because the portal already created the starter.

- Keep `applications/m/my-tool/application.json` at version `1.0.0` for the
  first review. Implement a [capability](03-application-capabilities.md).
  The starter manifest alone cannot load.
- Add tests under `applications/m/my-tool/tests/` and describe how to
  install, use and remove the app in its package README. Document
  permissions, dependencies, licenses and what happens to stored data.
- In the repository’s `CHANGELOG.md`, replace the placeholder under
  `## 1.0.0` with what users can do and any setup they need.

## Try a development build

Work on your release branch. Open `.development/local-development.md` in
your app repository for a complete example with a command and a test.
From Linux on AMD64 or ARM64, run the following in your app clone.

```sh
tools/check
tools/dev check
```

The first command runs the checks and tests. The second compiles the app,
embeds the programs and runtime files in a temporary catalog, and verifies
that Remote can load it. You need a Go host backend or container command.
Both commands work before the first commit and without a server.

### First installation

**Use a disposable server with test data only.** A push rebuilds and
restarts Remote itself and can migrate its data. It runs your unpublished
code with server, container or browser privileges. Use a fresh Remote
installation with the same CPU architecture, a compatible Core version,
a test project, HTTPS, Git, npm, Go and root SSH access. Check the SSH
host fingerprint against your provider's records before connecting.

On the test server, as root, enable previews for one app by its ID.
Substitute your app ID for `my-tool`. Use a machine without a stored
marketplace package for that ID.

```sh
printf '%s\n' my-tool > /etc/remote-app-preview
```

Back in your local app clone, substitute your development hostname.

```sh
tools/dev push dev.example.com
```

The default key is `~/.ssh/id_ed25519`. You can append a different key
path to push or reset. After the health checks pass, open **Project settings
→ Applications → Available** and choose **Install in project**. The build
already includes the app. No marketplace publication or pull request is
needed for this step.

### Test an update

Save an edit and repeat `tools/check` and `tools/dev push dev.example.com`.
Refresh the same project and start the app if stopped. Verify the new
behavior and confirm that existing test data survived. Each push generates
a temporary development version. Your manifest stays at `1.0.0` throughout
the first review. Only `git push` sends commits to your GitHub repository.

Uninstall the app in every scope before running `tools/dev reset dev.example.com`.
Reset rebuilds the pinned Core without your app. It cannot undo migrations
or restore the previous server version. Remove `/etc/remote-app-preview`
when finished or discard the server.

## Submit for review

From the repository root, run the checks on your working files, review
what you plan to commit and check the committed changes against main.

```sh
tools/check
git add applications CHANGELOG.md
git diff --cached
git commit -m "Add the first working version of my tool"
git fetch origin main --tags
tools/check origin/main
git push -u origin HEAD
```

Open **Pull requests → New pull request** in your private repository.
Select `main` as base and `release/1.0.0` as compare. Include test results,
new permissions, third-party notices and any upgrade or cleanup steps.
Keep source, credentials and customer data out of public issues.
Never commit secrets to the private repository either.

## Respond to requested changes

For a failed check, open its run and read the annotations. For a reviewer
request, reply on the affected lines with what changed and how to verify it.
Use the same branch and version while that submission is under review.

```sh
git add applications CHANGELOG.md
git commit -m "Address review feedback"
git fetch origin main --tags
tools/check origin/main
git push
```

The existing pull request updates automatically. Request another review.
If the reviewer closed it, ask whether to reopen it. If the branch already
exists, fetch and switch to it instead of creating a duplicate or force-pushing.

## Prepare an update

Wait for the previous version to merge and confirm its publication status
with FutrX. Start with a clean working tree. For a patch to `1.0.0`, run
the following commands **before** editing files.

```sh
git switch main
git pull --ff-only origin main
tools/release 1.0.1
```

The command creates a local `release/1.0.1` from the latest `origin/main`,
updates the manifest version and adds a section to `CHANGELOG.md`.
It leaves the edits uncommitted. Review `git diff`, replace the placeholder,
implement and test the change, then [submit it](#submit-for-review) with
the new branch as compare and a commit message describing the update.

| Change from 1.0.0 | Next version | What to document |
| --- | --- | --- |
| Compatible fix | 1.0.1 | The symptom and fix |
| Compatible feature | 1.1.0 | New behavior and permissions |
| Breaking change | 2.0.0 | Compatibility, backups and migration steps |

Use three numbers with no leading zeroes. The helper rejects older versions,
uncommitted work, existing release branches and conflicting tags. A published
version is immutable. If it has a defect, submit a higher patch with the fix
or a revert. Preserve earlier notes and the app ID.

## Check publication

Passing CI and merging a PR are milestones. Publication happens when FutrX
ships the reviewed build in the signed marketplace catalog. Leave tags,
archive uploads and signing to FutrX. If a merged version is missing, share
the private PR link and version with the reviewer to check release status.

After publication, a Remote administrator chooses **Settings → Applications
→ Marketplace** and selects **Add to server** or **Update**. For a new
project installation, open **Applications → Available** in the project.
Verify the installed version and test the upgrade with existing data.
See [Versions and upgrades](17-versions-and-upgrades.md) for runtime behavior.
