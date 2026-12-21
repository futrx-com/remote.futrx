---
name: remote-application
description: Create, extend, review, test or release a private Remote app. Use for publisher onboarding, application.json, app architecture and coverage, disposable QA previews, GitHub releases, review fixes and marketplace publication. Exclude unrelated Remote Core changes.
---

# Develop a Remote application

Start at the step that matches the request. An app lives in one private
`remote-futrx-apps/remote-app-<id>` repository. Work there, even when a
Core checkout is available. Keep private source, tests and build inputs out
of Core, public issues and the distribution repository.

## Agree on the work

- Inspect the workspace, repository owner, branch, status, open release issue and existing implementation before changing anything. Preserve unrelated work. Identify the app ID, supported scopes, expected behavior, data retention and an observable success case.
- Ask about unresolved product choices that change behavior or privileges. If a human must act, explain why, give the exact page or command and say what to confirm. Continue independent checks while waiting. Never ask for secrets, setup tokens, sign-in links or private keys in chat.
- Match the user's authorization. Local development, deploying a preview, resetting a server, merging into `main` and publishing a release are separate actions. Do not infer permission to deploy or release from a request to build. Ask only for missing authorization and inputs.

## Get the right repository and branch

**New app.** Use [Create an application](https://remote.futrx.com/apps/create/).
Have the developer sign in with their own GitHub account. If pending, ask
them to give FutrX the displayed username for publisher approval. An owner
uses **Manage publishers → Approve publisher**. The developer selects
**Check approval**. No organization membership or access to other apps is
needed. Review the name, stable ID and description before creating a private
repository. For apps declaring permissions choose an ID that is also a
valid permission key segment (chapter 26). Have the developer accept the invitation to that repository.

**Interrupted setup.** Use the same account and ID. Open
`https://remote.futrx.com/apps/create/?resume=<id>` and select **Finish setup**.
Check pending invitations. If access or setup still
fails, give FutrX the ID and failing step. Never claim an existing repository
by name, change the ID to bypass a conflict or create a duplicate.

**Clone and branch.** Work happens in feature branches and `main`. There are
no release branches. Merging never puts an app live. For example, for an app
with ID `sample`, run the following in a workspace without an existing clone.

```sh
git clone https://github.com/remote-futrx-apps/remote-app-sample.git
cd remote-app-sample
git switch -c my-change
```

In an existing clean clone, fetch origin and start from current `main`, or
resume the feature branch already in use. Inspect divergent work before
integrating and never force-push over a contributor. The portal supplied the
manifest and README, so do not run `tools/start` again.

**Version.** A release needs a numeric MAJOR.MINOR.PATCH higher than the
version that is live. Raise the major number for a breaking change, the minor
for a compatible feature and the patch for a fix. Before the first version is
live, keep `1.0.0`. Attempts that did not go live do not use up a number.

## Build against this app's SDK

1. From the app root read `AGENTS.md`, `CONTRIBUTING.md`, `.development/README.md`, `.development/sdk-version`, `.development/core.sha` and the guardrails listed in [Architecture and capabilities](references/capability-selection.md). Read that reference before choosing files. Use the app's pinned rules even when old Core examples show a different layout.
2. Consult the [platform contract](https://docs.remote.futrx.com/dev/installable-applications/) for the chosen features. For version-sensitive details use `docs/dev/installable-applications/` in public `futrx-com/remote.futrx` at the pinned SHA. Start with chapters 01–03, 11, 13 and 16. A separate Core checkout is optional. If SDK files are missing or incompatible, report the exact gap to FutrX. Do not patch the SDK, workflows or baselines in an app repository.
3. Implement a working vertical slice under `applications/<first character>/<id>/`. A distributable app needs a working Go host backend or container command. If the request only needs static assets, discuss the missing runtime use case before proceeding. Never add a placeholder executable to pass checks.
4. Test behavior, denied access, invalid inputs, failures, retries and cleanup. Document install, use, verification, upgrades, backup needs, retention and removal in the package README. Record rights, dependencies, licenses and notices.

## Validate and preview

Run trusted code in an isolated Linux environment without customer data or
credentials. Check tool versions against the SDK guide. SDK 1.1 uses Bash,
Git, jq, tar, Go 1.25.13 with toolchain downloads, Node 22 and npm. The
checks fetch pinned public dependencies. From the app root, derive the ID from the
verified repository name and run the following in Bash.

```sh
repo=$(basename "$(git remote get-url origin)" .git)
id=${repo#remote-app-}
tools/marketplace architecture "$id"
tools/check
tools/dev check
git diff --check
```

- The quick structural check complements the full loader, shell, vet, tests and coverage run. Check each present layer independently against [the coverage rules](references/capability-selection.md#tests-and-coverage).
- For a browser suite, use the SDK's Playwright and Chromium versions and run `FUTRX_BROWSER_TEST=1 tools/check`. Verify the user flow in a real test project where authorized.
- `tools/dev check` compiles local files and verifies that the pinned runtime loads the preview. It contacts no QA server. For deployment, updates, verification, recovery and teardown, follow [Disposable QA](references/qa.md). Read it before any server change.
- Fix failures at their source. Report blocked checks and their impact. Never claim a server test, signed upgrade or publication from a local check.

## Commit and merge

When authorized, inspect the diff and stage only intended package files.
The validator rejects developer changes to `.github/`, `.development/`,
`tools/` and `AGENTS.md`. Exclude secrets, generated artifacts and test data.
From the feature branch run each step only after the previous one succeeds.
Substitute a meaningful commit message. Check that the working tree matches
the commit before running the comparison.

```sh
git add -- "applications/${id:0:1}/$id"
git diff --cached --check
git diff --cached
git commit -m "Describe the user-visible change"
git status --short
git fetch origin main
tools/check origin/main
git push -u origin HEAD
```

Open a pull request into `main` or merge it, as the developer prefers.
GitHub runs the same check on pull requests and on `main`. Fix a failing run
on the same branch, repeat the comparison check and push again.

## Request a release

Publishing a release on GitHub asks FutrX to check a version. It does not put
the app live. Publish only when the developer explicitly asks for it.
Otherwise prepare the version and release notes and give them these steps.

1. Set `version` in `application.json` and merge it into `main`.
2. In the app's repository on GitHub open **Releases** and select **Draft a new release**.
3. Create the tag `vX.Y.Z` with exactly that version and keep **Target** on `main`.
4. Describe what changed, including new privileges, network destinations, storage and anything administrators must do when they update.
5. Select **Publish release**.

A bot then checks that exact commit. It builds the app, tries it on a
temporary server and runs a security review, which sends the source to
Anthropic's Claude. Do not release a repository whose contents cannot be
shared that way.

- **Something to fix.** The bot turns the release back into a draft and lists the problems in one issue in the repository, updated on every attempt. Fix them, merge into `main`, keep the same version number, then open the draft and select **Publish release** again. Dispute a wrong finding in that issue.
- **Checks passed.** FutrX approves every release before it goes live. The release stays a pre-release until then and becomes **Latest** once it is live. FutrX builds, signs and publishes the archives. Never create release assets, manage signing keys or upload archives from the developer workflow.
- **After it is live.** Never move or delete its tag. Fix a live version with a higher one. An administrator adds or updates the app under **Settings → Applications → Marketplace** and installs it at the intended scope. Verify the actual installed version and behavior. See chapters 16–17 and the [publishing guide](https://docs.remote.futrx.com/dev/installable-applications/publishing/).
- **Blocked.** FutrX can block a version, or every version, of an app that turns out to be harmful. Servers stop it, keep its data and show administrators the reason. Publish a fixed higher version and ask FutrX to lift the block if it covers every version.

Report the app, branch, version, changes, tests and gaps, preview status
and cleanup, pull request, release and publication status as applicable.
Call out any remaining human action with a concrete next step.
