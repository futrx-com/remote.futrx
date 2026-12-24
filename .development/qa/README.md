# QA workflows

Run commands from the repository root. QA settings come from `.qa.env`; never commit credentials or disable strict SSH host checks.

Before deploying a ref, ensure it is pushed, checked out locally, and the
tracked working tree is clean. Scripts resolve branches, tags, and commits to an
immutable SHA.

## Automatic deploy test

Every pull request also runs the
[Deploy test](../../.github/workflows/deploy-test.yml) workflow on a throwaway
GitHub machine, with no server or secrets needed. It installs the pull request
with `infra/install.sh`, creates the administrator from the one-time setup
link, signs in, creates a project, opens a new chat, and screenshots every page
at desktop and phone sizes. The report is on the run's summary page. The
screenshots, report, and server logs are in its `deploy-test` artifact.

After the test, [Deploy test report](../../.github/workflows/deploy-report.yml)
updates one comment on the open pull request. It groups desktop and phone
screenshots by screen, lists failures and links to the artifact. It skips
commits that are no longer at the head of the pull request. If publishing
fails, reviewers can still download the artifact.

Pull requests to `futrx-com/remote.futrx:qa` show screenshots automatically,
including contributions from forks. The fork test runs with read-only
permissions. A separate reporter on `qa` reads the finished artifact as
data, checks the PNG dimensions and format, and recompresses the image
data. It uses its own run ID and attempt for uploads and links back to
the original test.

The reporting job uploads the tour PNGs to
`screenshots.remote.futrx.com`. Anyone with the URL can view an image
for 14 days. The Cloudflare Worker checks the GitHub Actions OIDC token for
this repository, workflow, run and attempt. No Cloudflare credentials are
needed in GitHub. Logs and the diagnostic screenshot of a failed step stay
in the Actions artifact, which also expires after 14 days.

The [Worker](../../.github/scripts/deploy-test/storage/) uses the private
`remote-deploy-screenshots` R2 bucket. Keep the bucket's 14-day deletion
rule enabled. After changing the Worker, run `npm ci`, `node --test` and
`npx wrangler deploy` in its directory with Cloudflare deployment access.
Changing the tour viewport dimensions also requires updating the PNG size
checks in both the [reporter](../../.github/scripts/deploy-test/screenshot.cjs)
and the Worker.

The workflow runs the [local installer](../../docs/03-self-hosting/05-run-locally.md)
with `--local`. The installer verifies HTTPS for `remote.localhost` and
both wildcard domains after building the workspace image. The workflow
checks Caddy's listeners and opens all three origins in Chromium before
the tour. Both checks use normal certificate verification without DNS
overrides. Removing the runner's preinstalled Node is specific to the
disposable machine.

A placeholder Kimi login opens the workspace, so it does not test agent
replies. Nor does it test public DNS, Let's Encrypt certificates, Google
sign-in, or email; use a QA server for those. It does not change pull request
labels yet.

## Test a fresh installation

Use a rebuilt Ubuntu QA VM. Deleting `/opt/remote.futrx` is not a clean reset
because packages, services, Caddy, and LXD may remain.

```bash
# Public installer from main
bash infra/qa/install.sh

# Exact pushed branch, tag, or commit
bash infra/qa/install.sh <ref>
```

The script refuses an existing installation and verifies the deployed SHA,
service, and public URL. After rebuilding the VM, verify its provider identity
before replacing its stale `known_hosts` entry.

## Test a new update

Run against an existing installation:

```bash
bash infra/qa/update.sh <ref>
```

This tests the production updater: host dependencies, agent CLIs, application,
base image, and idle workspace recycling. It takes several minutes. Use it
before releases and for changes to `infra/`, versions, Caddy, systemd, LXD, or
workspace images. Do not clear the server first.

## Test a deployment

Use for normal frontend/backend development:

```bash
bash infra/qa/deploy-app.sh <ref>
```

This builds frontend and backend on QA, restarts `remote.futrx.service`, checks
health, and restores the previous binary on failure. It does not update host
dependencies, infrastructure, the base image, or project containers, so it is
not a substitute for testing the complete updater.

## Suggested cycle

1. Commit and push the candidate.
2. Iterate with `deploy-app.sh`.
3. Test `install.sh` on a rebuilt VM if installer behavior changed.
4. For a patch release, finish with `deploy-app.sh` against an existing installation.
5. For a major/minor release, run `update.sh` against an existing installation.
6. Release only the verified commit. Tags use `MAJOR.MINOR.PATCH`; infrastructure changes require a major/minor bump.
