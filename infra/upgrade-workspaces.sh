#!/usr/bin/env bash
# upgrade-workspaces.sh — converge every project container to the current
# base image.
#
# Runs `remote-infra upgrade-workspaces` (backend/cmd/infra), built from this
# checkout:
#   1. Rebake futrx-remote-dev-base from the recipe (skip with --no-rebake,
#      e.g. when you just rebaked by hand).
#   2. Delegate replacement to the Go lifecycle. It migrates agent homes,
#      replaces each idle container, attaches every durable mount, and
#      validates the result before reporting success.
#
# Safety:
#   - Workspace files always survive (bind-mounted from the host). Anything
#     installed in the container ROOTFS outside /workspace (ad-hoc apt/npm
#     installs, caches) is lost — that is what "upgrade by re-clone" means.
#     An executable /workspace/setup.sh is replayed automatically after
#     replacement so projects can restore their own tooling.
#   - Containers with a running agent process are SKIPPED by default.
#   - The control plane stays online in maintenance mode so update progress is
#     visible, while new prompts are rejected until replacement is complete.
#   - Go reads the project repository; unrelated LXD containers are untouched.
#
# Usage:
#   sudo bash /opt/remote.futrx/infra/upgrade-workspaces.sh [flags]
#
# Flags:
#   --dry-run        show what would happen, change nothing
#   --no-rebake      skip step 1, only recycle containers
#   --include-busy   also replace containers with an active agent process
#   --target-version=X.Y.Z  run migrations through this release on an untagged
#                    QA checkout. Tagged updates use their selected release.
set -euo pipefail

INFRA_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" >/dev/null 2>&1 && pwd)"
# shellcheck source=lib/common.sh
. "$INFRA_DIR/lib/common.sh"

main() {
    run_infra_tool "$INFRA_DIR/.." upgrade-workspaces "--checkout=$INFRA_DIR/.." "$@"
}

# Sourced (e.g. by tests) - definitions only. Sourcing must never run a
# deployment or touch LXD.
if [[ -n "${BASH_SOURCE[0]:-}" ]] && [[ "${BASH_SOURCE[0]}" != "${0}" ]]; then
    return 0 2>/dev/null || exit 0
fi
main "$@"
