---
name: remote-application
description: Create, extend, review, test or release a private Remote app. Use for publisher onboarding, application.json, app architecture and coverage, disposable QA previews, version branches, review fixes and marketplace publication. Exclude unrelated Remote Core changes.
---

# Develop a Remote application

Start at the step that matches the request. An app lives in one private
`remote-futrx-apps/remote-app-<id>` repository. Work there, even when a
Core checkout is available. Keep private source, tests and build inputs out
of Core, public issues and the distribution repository.

## Agree on the work

- Inspect the workspace, repository owner, branch, status, open review and existing implementation before changing anything. Preserve unrelated work. Identify the app ID, supported scopes, expected behavior, data retention and an observable success case.
- Ask about unresolved product choices that change behavior or privileges. If a human must act, explain why, give the exact page or command and say what to confirm. Continue independent checks while waiting. Never ask for secrets, setup tokens, sign-in links or private keys in chat.
- Match the user's authorization. Local development, deploying a preview, resetting a server, and submitting a private PR are separate actions. Do not infer permission to deploy from a request to build. Ask only for missing authorization and inputs.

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
Check pending invitations and the starter branch. If access or setup still
fails, give FutrX the ID and failing step. Never claim an existing repository
by name, change the ID to bypass a conflict or create a duplicate.

**First release.** Use the portal's clone command. For example, for an app
with ID `sample`, run the following in a workspace without an existing clone.

```sh
git clone --branch release/1.0.0 https://github.com/remote-futrx-apps/remote-app-sample.git
cd remote-app-sample
```

In an existing clean clone, fetch origin and switch to the existing release
branch. The portal supplied the manifest and README. Do not rerun
`tools/start`. Keep `1.0.0` throughout development, previews and review.

**Review fixes.** Resume the open PR's branch and version. Fetch and inspect
divergent work before integrating. Never force-push over a contributor.
Ask the reviewer about reopening a closed PR.

**Next release.** Confirm the last merge and publication status. Choose a
new numeric MAJOR.MINOR.PATCH for a breaking change, compatible feature
or fix respectively. From a clean checkout, before editing, for example
to patch 1.0.0, run the following.

```sh
git switch main
git pull --ff-only origin main
tools/release 1.0.1
git diff
```

The helper creates a local release branch and updates the manifest and
changelog. Resume an existing branch instead of recreating it. Preserve
published versions, tags and prior release notes.

## Build against this app's SDK

1. From the app root read `AGENTS.md`, `CONTRIBUTING.md`, `.development/README.md`, `.development/sdk-version`, `.development/core.sha` and the guardrails listed in [Architecture and capabilities](references/capability-selection.md). Read that reference before choosing files. Use the app's pinned rules even when old Core examples show a different layout.
2. Consult the [platform contract](https://docs.remote.futrx.com/dev/installable-applications/) for the chosen features. For version-sensitive details use `docs/dev/installable-applications/` in public `futrx-com/remote.futrx` at the pinned SHA. Start with chapters 01–03, 11, 13 and 16. A separate Core checkout is optional. If SDK files are missing or incompatible, report the exact gap to FutrX. Do not patch the SDK, workflows, review policy or baselines in an app PR.
3. Implement a working vertical slice under `applications/<first character>/<id>/`. A distributable app needs a working Go host backend or container command. If the request only needs static assets, discuss the missing runtime use case before proceeding. Never add a placeholder executable to pass checks.
4. Test behavior, denied access, invalid inputs, failures, retries and cleanup. Document install, use, verification, upgrades, backup needs, retention and removal in the package README. Replace the placeholder under the matching `## X.Y.Z` in root `CHANGELOG.md`. Record rights, dependencies, licenses and notices.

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

## Submit for private review

When authorized, inspect the diff and stage only intended package files
and release notes. The validator rejects developer changes to `.github/`,
`.development/`, `tools/` and `AGENTS.md`. Exclude secrets, generated
artifacts and test data. From the release branch run each step only after
the previous one succeeds. Substitute a meaningful commit message. Check
that the working tree matches the commit before running the comparison.

```sh
git add -- "applications/${id:0:1}/$id" CHANGELOG.md
git diff --cached --check
git diff --cached
git commit -m "Describe the user-visible change"
git status --short
git fetch origin main --tags
tools/check origin/main
git push -u origin HEAD
```

Open one private PR from `release/X.Y.Z` into the app's `main`.
Complete `.github/pull_request_template.md` including privileges, network
destinations, storage, cleanup inventory, licensing, compatibility,
verification evidence and gaps. Inspect checks on the latest commit.

- A failing run gets **rejected**. Structural failures also get **architecture violation**. Use the linked run and annotations. Fix on the same branch, commit, fetch, repeat the comparison check and push. Explain the verification in review and request another review when authorized. Rerun cancelled checks.
- **Ready for review** still needs human review. FutrX selects the reviewed commit, builds and validates platform archives privately, signs the catalog and publishes releases. Never create release assets, manage signing keys or upload source from the developer workflow.
- After publication an administrator adds or updates the signed package under **Settings → Applications → Marketplace** and installs it at the intended scope. Verify the actual installed version and behavior. Upgrades require a supported predecessor in the signed catalog. See chapters 16–17 and the [publishing guide](https://docs.remote.futrx.com/dev/installable-applications/publishing/).

Report the app, branch, version, changes, tests and gaps, preview status
and cleanup, PR and publication status as applicable. Call out any remaining
human action with a concrete next step.
