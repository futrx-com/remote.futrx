#!/usr/bin/env bash
# remote.futrx — production application-only release deployer.
#
# Use this to deploy frontend/backend code when the installed and target
# releases have the same MAJOR.MINOR version (for example, 0.4.1 -> 0.4.2).
# The in-app updater selects this script automatically for that case; the
# command below is the manual operator equivalent.
#
# The target must resolve as a release tag after the script fetches tags from
# the installed checkout's origin. It builds the frontend and a staged backend
# binary, replaces the live binary, restarts remote.futrx.service, and verifies
# the local HTTP endpoint. Failure restores the previous checkout/binary only
# when it can read the current storage format. After SQLite cutover, rollback
# to a JSONL-only binary is blocked and the service stays stopped for recovery.
#
# This script does NOT converge host dependencies, Caddy, systemd units, LXD,
# the workspace base image, or project containers. It rejects major/minor
# crossings, unknown installed versions, and legacy two-component versions;
# use infra/update.sh for those infrastructure updates.
#
# Requirements: an existing installed service, root privileges, and the Git,
# Node/npm, and Go toolchains previously installed by infra/install.sh.
#
# Usage:
#   sudo bash /opt/remote.futrx/infra/deploy-app.sh --ref=<release-tag>
#
# Test-only overrides: FUTRX_INSTALL_DIR, FUTRX_SERVICE_NAME, FUTRX_SERVICE_PORT.
set -euo pipefail

usage() {
    sed -n '2,/^set -euo pipefail$/ { /^set -euo pipefail$/d; s/^# \{0,1\}//p; }' "$0"
}
finish() {
    local status="$1"
    trap - EXIT
    if [ "$DEPLOYMENT_SUCCEEDED" -ne 1 ]; then
        if [ -d "$INSTALL_DIR/data/conversation-migration" ]; then
            echo "Chat remains paused for migration recovery; see the update log." >&2
        elif remote_storage_rollback_safe "$BINARY" "$PREVIOUS_BINARY" "$INSTALL_DIR/data"; then
            echo "Application deployment failed; restoring the previous release" >&2
            git reset --hard "$PREVIOUS_SHA" >/dev/null 2>&1 || true
            if [ "$BINARY_REPLACED" -eq 1 ]; then
                install -m 0755 "$PREVIOUS_BINARY" "$BINARY" || true
                systemctl restart "$SERVICE_NAME" || true
            fi
        else
            systemctl stop "$SERVICE_NAME" || true
        fi
    fi
    rm -f "$PREVIOUS_BINARY" "$STAGED_BINARY"
    rmdir "$STAGE_DIR" 2>/dev/null || true
    exit "$status"
}
remote_load_configuration() {
SCRIPT_INFRA_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" >/dev/null 2>&1 && pwd)"
# shellcheck source=lib/common.sh
. "$SCRIPT_INFRA_DIR/lib/common.sh"
# shellcheck source=lib/../config/defaults.sh
. "$SCRIPT_INFRA_DIR/config/defaults.sh"
# shellcheck source=lib/chat-migration.sh
. "$SCRIPT_INFRA_DIR/lib/chat-migration.sh"
. "$SCRIPT_INFRA_DIR/lib/host-migration.sh"

DEFAULT_INSTALL_DIR="${INSTALL_DIR:-$FUTRX_DEFAULT_INSTALL_DIR}"
INSTALL_DIR="${FUTRX_INSTALL_DIR:-$DEFAULT_INSTALL_DIR}"
SERVICE_NAME="${FUTRX_SERVICE_NAME:-$FUTRX_DEFAULT_SERVICE_NAME}"
DEFAULT_SERVICE_PORT="${PORT:-$FUTRX_DEFAULT_SERVICE_PORT}"
SERVICE_PORT="${FUTRX_SERVICE_PORT:-$DEFAULT_SERVICE_PORT}"
BINARY="$INSTALL_DIR/backend/remote"
}

remote_parse_deploy_arguments() {
TARGET_REF=""
for argument in "$@"; do
    case "$argument" in
        --ref=*)  TARGET_REF="${argument#*=}" ;;
        -h|--help) usage; exit 0 ;;
        --*)      echo "unknown flag: $argument" >&2; exit 2 ;;
        *)        echo "unexpected argument: $argument" >&2; exit 2 ;;
    esac
done

if [ -z "$TARGET_REF" ]; then
    echo "--ref=<release-tag> is required" >&2
    exit 2
fi
}

remote_validate_deploy() {
if [ ! -d "$INSTALL_DIR/.git" ]; then
    echo "$INSTALL_DIR is not an installed git checkout; run infra/install.sh first" >&2
    exit 1
fi
# Root is required for real deployments (systemd units, /opt binaries), but
# the test harness overrides FUTRX_INSTALL_DIR with faked systemctl/npm/go, so
# demanding root there would make the script untestable in CI. The
# missing-installation check above intentionally runs first so a bad path
# reports the actionable error instead of a misleading root demand.
if [ -z "${FUTRX_INSTALL_DIR:-}" ]; then
    require_root "this application deployer"
fi
if ! systemctl cat "$SERVICE_NAME" >/dev/null 2>&1; then
    echo "$SERVICE_NAME is not installed; run infra/install.sh first" >&2
    exit 1
fi
if [ ! -x "$BINARY" ]; then
    echo "installed application binary is missing or not executable: $BINARY" >&2
    exit 1
fi
for command_name in git npm go systemctl; do
    command -v "$command_name" >/dev/null 2>&1 || {
        echo "missing required command: $command_name" >&2
        echo "run infra/update.sh to converge host dependencies" >&2
        exit 1
    }
done
}

remote_build_application() {
# shellcheck source=lib/release-version.sh
. "$SCRIPT_INFRA_DIR/lib/release-version.sh"
# shellcheck source=lib/update-progress.sh
. "$SCRIPT_INFRA_DIR/lib/update-progress.sh"

cd "$INSTALL_DIR"
PREVIOUS_SHA="$(git rev-parse --verify 'HEAD^{commit}')"
git fetch --quiet --tags --prune --prune-tags origin
CURRENT_VERSION="$(git describe --tags --abbrev=0 --match '[0-9]*' --match 'v[0-9]*' HEAD 2>/dev/null || true)"
TARGET_COMMIT="$(git rev-parse --verify --quiet "refs/tags/${TARGET_REF}^{commit}" || true)"
if [ -z "$TARGET_COMMIT" ]; then
    echo "release tag is unavailable after fetching origin: $TARGET_REF" >&2
    exit 1
fi

UPDATE_KIND="$(release_update_kind "$CURRENT_VERSION" "$TARGET_REF")"
if [ "$UPDATE_KIND" != "application" ]; then
    echo "refusing application-only deployment from ${CURRENT_VERSION:-unknown} to $TARGET_REF" >&2
    echo "major/minor changes require: sudo bash $INSTALL_DIR/infra/update.sh --ref=$TARGET_REF" >&2
    exit 1
fi

STAGE_DIR="$(mktemp -d "$INSTALL_DIR/backend/.app-deploy.XXXXXX")"
PREVIOUS_BINARY="$STAGE_DIR/previous"
STAGED_BINARY="$STAGE_DIR/remote"
cp -p "$BINARY" "$PREVIOUS_BINARY"
BINARY_REPLACED=0
DEPLOYMENT_SUCCEEDED=0

trap 'finish $?' EXIT

write_update_progress "application-build" "Building the application update"
echo "==> Deploying application release $TARGET_REF ($TARGET_COMMIT)"
echo "    infrastructure, base image, and project containers will be unchanged"
git reset --hard "$TARGET_COMMIT"

echo "==> Building frontend"
(
    cd frontend
    npm install --silent --no-audit --no-fund 2>&1 | tail -3
    npm run build
)

echo "==> Building backend"
# The selected ref was verified as a release tag above. Stamp that exact tag:
# git describe can choose a different tag when two releases share one commit.
APP_VERSION="$TARGET_REF"
(
    cd backend
    go build -trimpath \
        -ldflags="-s -w -X main.buildVersion=${APP_VERSION}" \
        -o "$STAGED_BINARY" ./cmd/remote
)

remote_check_storage_compatibility "$STAGED_BINARY" "$INSTALL_DIR/data"
install -m 0755 "$STAGED_BINARY" "$BINARY"
BINARY_REPLACED=1
}

remote_verify_deployment() {
write_update_progress "conversation-migration" "Migrating conversation storage"
remote_migrate_conversations "$BINARY" "$INSTALL_DIR/data" "$SERVICE_NAME" "$INSTALL_DIR" "$APP_VERSION"
write_update_progress "application-restart" "Restarting the application"
systemctl restart "$SERVICE_NAME"

# shellcheck source=lib/health-check.sh
. "$INSTALL_DIR/infra/lib/health-check.sh"
wait_for_http_health "http://127.0.0.1:${SERVICE_PORT}/" 30 "$INSTALL_DIR/data/projects"
remote_clear_upgrade_page
systemctl is-active --quiet "$SERVICE_NAME"
write_update_progress "finishing" "Verifying the application update"

DEPLOYED_SHA="$(git rev-parse --verify 'HEAD^{commit}')"
if [ "$DEPLOYED_SHA" != "$TARGET_COMMIT" ]; then
    echo "deployed $DEPLOYED_SHA, expected $TARGET_COMMIT" >&2
    exit 1
fi

DEPLOYMENT_SUCCEEDED=1
echo
echo "✓ application release $TARGET_REF deployed"
}

main() {
    remote_load_configuration
    remote_parse_deploy_arguments "$@"
    remote_validate_deploy
    remote_build_application
    remote_verify_deployment
}

# Sourced (e.g. by tests) - definitions only. Note the guard
# defaults to *executing*: BASH_SOURCE is unset when bash reads
# from stdin (`bash -s`), which must still run (curl|bash mode).
if [[ -n "${BASH_SOURCE[0]:-}" ]] && [[ "${BASH_SOURCE[0]}" != "${0}" ]]; then
    return 0 2>/dev/null || exit 0
fi
main "$@"
