#!/usr/bin/env bash
# Installs Remote on a GitHub-hosted runner the way a new user installs it on
# a server: infra/install.sh read from standard input, as
# `curl -fsSL https://remote.futrx.com/get | sudo bash -s -- <host>` runs it.
# The installer clones main from GitHub, selects the candidate commit with
# --ref, and converges the host: packages, Node, Go, Caddy, LXD, the
# application, the backend service and the workspace base image.
#
# A runner is not a fresh server, so this first undoes the differences that
# would make the installer fail where a real server would not:
#   - Node in /usr/local/bin comes before the installer's /usr/bin/node on
#     root's PATH, so the installer's Node 24 check would keep seeing it.
#   - sshd may be missing; the installer hardens it.
# The runner has no public DNS name, so the hostname resolves only on this
# machine and Caddy serves it with a certificate from its own local authority.
#
# Usage: sudo bash install-remote.sh <hostname> <40-character commit SHA>
set -euo pipefail

hostname="${1:?usage: install-remote.sh <hostname> <commit-sha>}"
commit="${2:?usage: install-remote.sh <hostname> <commit-sha>}"
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"

echo "::group::Make the runner look like a fresh server"
rm -f /usr/local/bin/node /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack
rm -rf /usr/local/lib/node_modules
if ! command -v sshd >/dev/null; then
    DEBIAN_FRONTEND=noninteractive apt-get install -y -qq openssh-server
fi
if ! grep -qE "^127\.0\.0\.1[[:space:]]+${hostname//./\\.}$" /etc/hosts; then
    printf '127.0.0.1 %s\n' "$hostname" >> /etc/hosts
fi
echo "::endgroup::"

# Some runners reserve 127.0.0.2:443 for their outbound proxy. Keep it
# running and serve HTTPS only on localhost and the project bridge.
FUTRX_LOCAL_HTTPS=1 bash -s -- "$hostname" --skip-dns-check "--ref=$commit" < "$repo_root/infra/install.sh"
