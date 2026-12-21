#!/usr/bin/env bash
# Exercise the --local installation from stdin with the candidate SHA.
# Only this disposable runner needs its preinstalled Node removed: it
# shadows the installer's /usr/bin/node on root's PATH.
set -euo pipefail

commit="${1:?usage: install-remote.sh <commit-sha>}"
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"

echo "::group::Make the runner look like a fresh server"
rm -f /usr/local/bin/node /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack
rm -rf /usr/local/lib/node_modules
echo "::endgroup::"

bash -s -- --local "--ref=$commit" < "$repo_root/infra/install.sh"
