#!/usr/bin/env bash
# remote.futrx — production application-only release deployer.
#
# Use this to deploy frontend/backend code when the installed and target
# releases have the same MAJOR.MINOR version (for example, 0.4.1 -> 0.4.2).
# The in-app updater selects this script automatically for that case; the
# command below is the manual operator equivalent.
#
# The deployment itself is `remote-infra deploy-app` (backend/cmd/infra),
# built from this checkout. It fetches the release tag, builds the frontend
# and a staged backend binary, replaces the live binary, restarts
# remote.futrx.service, and verifies the local HTTP endpoint. Failure restores
# the previous checkout/binary only when it can read the current storage
# format. After SQLite cutover, rollback to a JSONL-only binary is blocked and
# the service stays stopped for recovery.
#
# This does NOT converge host dependencies, Caddy, systemd units, LXD, the
# workspace base image, or project containers. It rejects major/minor
# crossings, unknown installed versions, and legacy two-component versions;
# use infra/update.sh for those infrastructure updates.
#
# Deployed releases' in-app updaters run this file by path; keep it here.
#
# Usage:
#   sudo bash /opt/remote.futrx/infra/deploy-app.sh --ref=<release-tag>
#
# Environment: FUTRX_INSTALL_DIR, FUTRX_SERVICE_NAME, FUTRX_SERVICE_PORT.
set -euo pipefail

SCRIPT_INFRA_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" >/dev/null 2>&1 && pwd)"
# shellcheck source=lib/common.sh
. "$SCRIPT_INFRA_DIR/lib/common.sh"

main() {
    run_infra_tool "$SCRIPT_INFRA_DIR/.." deploy-app "$@"
}

# Sourced (e.g. by tests) - definitions only. Sourcing must never run a
# deployment or touch LXD.
if [[ -n "${BASH_SOURCE[0]:-}" ]] && [[ "${BASH_SOURCE[0]}" != "${0}" ]]; then
    return 0 2>/dev/null || exit 0
fi
main "$@"
