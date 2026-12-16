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
