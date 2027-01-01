---
name: remote-application
description: Create, extend, test or release a Remote app. Use for SDK setup, app capabilities, private ZIPs, disposable previews and Marketplace submissions.
---

# Develop a Remote app

Work in the app's `remote-app-<id>` repository. Keep private source, tests
and build inputs out of Core, public issues and the distribution repository.

## Start with the repository

- Check the owner, branch, working tree, manifest, live version and any open review. Preserve unrelated work. Resume an existing app. Never force-push over a contributor.
- Identify who will use the app, its scope, privileges, retained data and one observable success case. Ask only about unresolved choices. A local build does not authorize pushing changes, deploying or publishing.
- **Private installation.** Use the [SDK template](https://github.com/remote-futrx-apps/remote-app-sdk). In a fresh clone named `remote-app-greeter`, run `tools/start greeter "Greeter" "Greet the current user"` once. Substitute the actual ID, name and description.
- **Marketplace.** Direct the developer to [Create an application](https://remote.futrx.com/apps/create/). They sign in with GitHub, get publisher approval, choose a permanent ID and accept the invitation. Clone the private repo using the portal's command. The starter is on `main`. Skip `tools/start`.
- If portal setup stopped, resume with the same account at `https://remote.futrx.com/apps/create/?resume=<id>`. If setup still fails, report the ID and failed step to the developer. Never request passwords, tokens or private keys in chat.

## Build and test

1. Read `AGENTS.md`, `CONTRIBUTING.md` and `.development/README.md`. Check `.development/sdk-version` and `.development/core.sha`. Follow [Architecture and capabilities](references/capability-selection.md) and the guardrails shipped with the app. For version-specific APIs, check the [Core docs](https://github.com/futrx-com/remote.futrx/tree/main/docs/dev/installable-applications) at the pinned revision.
2. Start a feature branch from the latest `main` or resume the developer's branch. Work under `applications/<first character>/<id>/`. Keep the ID stable. Implement a working Go host backend, container command or [FutrX app](references/capability-selection.md#futrx-apps). Never add a placeholder to pass a check.
3. Put tests under the package's `tests/`. Cover errors, permissions and cleanup. Document install, verification, upgrades, removal, retained data and licensing in the package README.
4. Run the following from the app repository root in an isolated Linux environment without credentials or customer data. Review changes before executing code.

```sh
tools/check
tools/dev check
git diff --check
```

Check each active layer for 50% overall and 80% changed coverage. For browser
suites, follow the SDK setup and run `FUTRX_BROWSER_TEST=1 tools/check`.
After committing, run `git fetch origin main` and `tools/check origin/main`.
Keep SDK files, workflows, credentials and generated archives out of the change.

## Preview or install privately

- `tools/dev check` verifies a local preview. It does not install the app.
- For a private build, run `tools/build`. An admin can enable **Developer Mode** under **Settings → Applications → Installed** and upload the matching Linux ZIP from `dist/`. Private builds are unsigned and cannot use a Marketplace ID. Increase the version for each update.
- Only deploy or reset an explicitly authorized disposable server. Follow [Disposable QA](references/qa.md) first. Both operations replace Remote with the SDK's pinned build and can migrate data. Never target a shared or production server.

## Submit to the Marketplace

Merging the app into `main` runs repository checks.
**Only publish a GitHub release when the developer explicitly requests it.** Explain that the review
sends the app's source and scan results to Security Reviewer, an external AI service.

1. For a first release use `1.0.0`. For an update choose a version higher than the live one. Verify the intended commit, manifest version and test results. Never move a live tag or manage signing keys.
2. Follow the [release guide](https://github.com/remote-futrx-apps/remote-app-sdk/blob/main/CONTRIBUTING.md#publish-a-release). Target the reviewed app code on `main` by default, use a matching tag such as `v1.0.0` and describe access and upgrade changes.
3. A pre-release awaits checks or approval. FutrX handles the Marketplace PR, signing and publication. If the release returns to draft, read the issue in the app repository, fix the code and retest. Republish the same version only when authorized.
4. Verify the version in the signed Marketplace catalog before reporting it live.

Report the version, checks, any untested steps, preview cleanup and release
status. Link the relevant issue or release and state any remaining human action.
