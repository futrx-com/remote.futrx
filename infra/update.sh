#!/usr/bin/env bash
# remote.futrx — full infrastructure update for an installed box.
#
# Use this when a release crosses a MAJOR or MINOR boundary, or when an
# operator intentionally needs to converge/repair host infrastructure. A
# same-major/minor PATCH release should normally use Settings -> Updates or
# infra/deploy-app.sh instead.
#
# The updater deliberately pulls and re-executes itself before doing any
# convergence. That guarantees newly committed toolchain and agent CLI pins
# are used on this run, rather than requiring a second run after install.sh
# updates the checkout.
#
# Default flow:
#   1. Reset /opt/remote.futrx to the latest release (or the --ref target).
#   2. Converge host dependencies and all host agent CLIs.
#   3. Build and restart the application.
#   4. Rebuild the base image with the pinned agent CLIs.
#   5. Recycle eligible workspaces onto the new image.
#
# Workspace replacement is disruptive. The default upgrader intends to skip
# containers with an active agent process, but busy-process detection is
# best-effort; coordinate a maintenance window. Use --skip-workspaces when
# project containers must remain untouched.
#
# Usage:
#   sudo bash /opt/remote.futrx/infra/update.sh
#   sudo bash /opt/remote.futrx/infra/update.sh --ref=<release-tag>
#   sudo bash /opt/remote.futrx/infra/update.sh <hostname> [flags]
#
# Flags:
#   --include-busy     also recycle workspaces with an active agent process
#   --ref=<ref>        select a release tag or Git ref resolvable after fetching
#                      origin; the in-app updater supplies a release tag
#   --skip-workspaces  do not force-rebuild an existing base image or recycle
#                      project containers; host dependencies/configuration and
#                      the application are still fully converged
#
# With no hostname, the script reads it from the installed systemd unit.
# Test/QA overrides: FUTRX_INSTALL_DIR, FUTRX_LEGACY_INSTALL_DIR,
# FUTRX_SERVICE_UNIT_PATH, and FUTRX_LEGACY_SERVICE_UNIT_PATH.
set -euo pipefail

usage() {
    sed -n '2,/^set -euo pipefail$/ { /^set -euo pipefail$/d; s/^# \{0,1\}//p; }' "$0"
}
remote_load_configuration() {
SCRIPT_INFRA_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" >/dev/null 2>&1 && pwd)"
# shellcheck source=lib/common.sh
. "$SCRIPT_INFRA_DIR/lib/common.sh"
# shellcheck source=lib/../config/defaults.sh
. "$SCRIPT_INFRA_DIR/config/defaults.sh"

INSTALL_DIR="${FUTRX_INSTALL_DIR:-$FUTRX_DEFAULT_INSTALL_DIR}"
LEGACY_INSTALL_DIR="${FUTRX_LEGACY_INSTALL_DIR:-$FUTRX_DEFAULT_LEGACY_INSTALL_DIR}"
UNIT="${FUTRX_SERVICE_UNIT_PATH:-/etc/systemd/system/remote.futrx.service}"
LEGACY_UNIT="${FUTRX_LEGACY_SERVICE_UNIT_PATH:-/etc/systemd/system/remote.futrx.dev.service}"
}

remote_parse_update_arguments() {
HOSTNAME=""
INCLUDE_BUSY=0
UPDATE_WORKSPACES=1
TARGET_REF="${FUTRX_UPDATE_SELECTED_REF:-}"
for a in "$@"; do
    case "$a" in
        --include-busy)    INCLUDE_BUSY=1 ;;
        --ref=*)           TARGET_REF="${a#*=}" ;;
        --skip-workspaces) UPDATE_WORKSPACES=0 ;;
        -h|--help)         usage; exit 0 ;;
        --*)               echo "unknown flag: $a" >&2; exit 1 ;;
        *)
            if [ -n "$HOSTNAME" ]; then
                echo "unexpected argument: $a" >&2
                exit 1
            fi
            HOSTNAME="$a"
            ;;
    esac
done
}

remote_migrate_legacy_install() {
# shellcheck source=lib/install-migration.sh
. "$SCRIPT_INFRA_DIR/lib/install-migration.sh"
bash "$SCRIPT_INFRA_DIR/install.sh" --check-chat-space "$INSTALL_DIR/data" "$LEGACY_INSTALL_DIR/data"
migrate_legacy_install_dir "$INSTALL_DIR" "$LEGACY_INSTALL_DIR"
}

remote_refresh_checkout() {
if [ ! -d "$INSTALL_DIR/.git" ]; then
    echo "$INSTALL_DIR is not an installed git checkout; run infra/install.sh first" >&2
    exit 1
fi

# update.sh can itself change in a release. Select it once, then hand control
# to the freshly checked-out copy before reading manifests or invoking
# install.sh.
# Releases before deterministic stamping set only FUTRX_UPDATE_REEXECED after
# resetting to origin/main. A missing selected ref is therefore a legacy
# handoff, not proof that an immutable release was selected; resolve and
# re-exec once more with both values populated.
if [ "${FUTRX_UPDATE_REEXECED:-0}" != "1" ] || [ -z "$TARGET_REF" ]; then
    git -C "$INSTALL_DIR" fetch --quiet --tags --prune --prune-tags origin
    if [ -n "$TARGET_REF" ]; then
        UPDATE_REF="$TARGET_REF"
    else
        # shellcheck source=lib/release-version.sh
        . "$SCRIPT_INFRA_DIR/lib/release-version.sh"
        if ! UPDATE_REF="$(release_latest_tag "$INSTALL_DIR")"; then
            echo "no complete numeric release tag is available for update" >&2
            exit 1
        fi
    fi
    echo "==> Updating repository at $INSTALL_DIR (ref: $UPDATE_REF)"
    # Tags win over identically named branches: --ref pins a release.
    UPDATE_COMMIT="$(git -C "$INSTALL_DIR" rev-parse --verify --quiet "refs/tags/${UPDATE_REF}^{commit}" \
        || git -C "$INSTALL_DIR" rev-parse --verify "${UPDATE_REF}^{commit}")"
    git -C "$INSTALL_DIR" reset --hard "$UPDATE_COMMIT"
    export FUTRX_UPDATE_SELECTED_REF="$UPDATE_REF"
    export FUTRX_UPDATE_REEXECED=1
    exec bash "$INSTALL_DIR/infra/update.sh" "$@"
fi
}

remote_detect_hostname() {
INFRA_DIR="$INSTALL_DIR/infra"
if [ -z "$HOSTNAME" ]; then
    # The installer renders BASE_URL=https://<hostname> into the unit. During
    # a rename migration, only the legacy unit may exist yet.
    HOSTNAME="$(installed_hostname_from_units "$UNIT" "$LEGACY_UNIT" || true)"
fi
if [ -z "$HOSTNAME" ]; then
    echo "could not detect hostname from $UNIT or $LEGACY_UNIT — pass it explicitly:" >&2
    echo "  sudo bash $0 <hostname>" >&2
    exit 1
fi

# Keep install.sh's checkout step (steps/00-checkout.sh) on the same ref this
# updater just checked out instead of resolving the latest release again.
export FUTRX_CHECKOUT_REF="$TARGET_REF"
}

remote_converge_update() {
# shellcheck source=lib/update-progress.sh
. "$SCRIPT_INFRA_DIR/lib/update-progress.sh"
if [ "$UPDATE_WORKSPACES" -eq 1 ]; then
    write_update_progress "host-convergence" "Converging the host and rebuilding the workspace image"
    # Rebuild once in install.sh, after the new backend has been built. The
    # workspace upgrader then only needs to recycle containers onto that image.
    FUTRX_INSTALL_CHECKOUT_SELECTED=1 FORCE_REBUILD_BASE_IMAGE=1 \
        bash "$INFRA_DIR/install.sh" "$HOSTNAME" --skip-dns-check

    WORKSPACE_ARGS=(--no-rebake)
    if [ "$INCLUDE_BUSY" -eq 1 ]; then
        WORKSPACE_ARGS+=(--include-busy)
    fi
    write_update_progress "workspace-migration" "Preparing workspace migration"
    bash "$INFRA_DIR/upgrade-workspaces.sh" "${WORKSPACE_ARGS[@]}"
else
    write_update_progress "host-convergence" "Converging the host and application"
    FUTRX_INSTALL_CHECKOUT_SELECTED=1 \
        bash "$INFRA_DIR/install.sh" "$HOSTNAME" --skip-dns-check
    write_update_progress "finishing" "Finishing the infrastructure update"
fi

# Keep the workspace summary, including project setup warnings, for the UI.
echo
echo "✓ update complete"
}

main() {
    remote_load_configuration
    remote_parse_update_arguments "$@"
    require_root "this updater"
    remote_migrate_legacy_install
    remote_refresh_checkout "$@"
    remote_detect_hostname
    remote_converge_update
}

# Sourced (e.g. by tests) - definitions only. Note the guard
# defaults to *executing*: BASH_SOURCE is unset when bash reads
# from stdin (`bash -s`), which must still run (curl|bash mode).
if [[ -n "${BASH_SOURCE[0]:-}" ]] && [[ "${BASH_SOURCE[0]}" != "${0}" ]]; then
    return 0 2>/dev/null || exit 0
fi
main "$@"
