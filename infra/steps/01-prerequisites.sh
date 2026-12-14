#!/usr/bin/env bash
# Bootstrap prerequisites: the base APT packages and the pinned Go toolchain.
# Everything after this runs as `remote-infra install` (backend/cmd/infra),
# which needs Go to build, so only this step stays in shell. An update must
# install the release's Go pin here before compiling any of its Go code.
# Idempotent — re-runs are fast no-ops when everything's already installed.
#
# Expects from caller:
#   - log / ok / warn / err helpers
#   - $INFRA_DIR (path to infra/ in the selected checkout)
set -euo pipefail

step_01_prerequisites() {
export DEBIAN_FRONTEND=noninteractive
# shellcheck source=../lib/host-apt.sh
. "$INFRA_DIR/lib/host-apt.sh"

# ───────────────── base apt deps ─────────────────
# Only what Remote itself needs. Tools that exist for one optional installable
# application — restic, for instance — are not listed here: the application
# declares its own host tool and Remote downloads it, checksum-pinned, when
# someone installs that application. A host that installs none of them keeps
# exactly the packages below.
log "apt update + base packages"
host_apt_get update -qq
apt-get install -y -qq git curl ca-certificates gnupg jq tmux dnsutils unzip openssl

# ───────────────── Go (pinned, official tarball) ─────────────────
# infra/versions.env (a symlink to the canonical manifest embedded by the
# backend) declares the exact versions the host must run. Bump a pin and
# re-run to upgrade. Installed to /usr/local/go with symlinks in
# /usr/local/bin, which precedes /usr/bin on PATH — so this safely upgrades
# older distro installs.
VERSIONS_FILE="$INFRA_DIR/versions.env"
if [ ! -r "$VERSIONS_FILE" ]; then
    err "missing version manifest: $VERSIONS_FILE"
    exit 1
fi
# shellcheck source=/dev/null
. "$VERSIONS_FILE"
if [ -z "${GO_VERSION:-}" ]; then
    err "version manifest is missing GO_VERSION: $VERSIONS_FILE"
    exit 1
fi

GO_TOOLCHAIN_INSTALLER="$INFRA_DIR/lib/go-toolchain.sh"
if [ ! -r "$GO_TOOLCHAIN_INSTALLER" ]; then
    err "missing Go toolchain installer: $GO_TOOLCHAIN_INSTALLER"
    exit 1
fi
# shellcheck source=/dev/null
. "$GO_TOOLCHAIN_INSTALLER"
ensure_go_toolchain "$GO_VERSION"
}
