#!/usr/bin/env bash
# remote.futrx — full infrastructure update for an installed box.
#
# Installs this checkout's Go pin, builds its backend/remote-infra and runs
# `remote-infra update --kind=infrastructure`, which selects the release
# (--ref, or the latest release tag), hands over to that release's own
# remote-infra when the selection moves the checkout, converges the host like
# install.sh, rebuilds the base image and recycles outdated workspaces onto it.
# Updating stops any running agent; use --skip-workspaces to leave project
# containers untouched. --include-busy only matters to older releases.
#
# Usage:
#   sudo bash /opt/remote.futrx/infra/update.sh [hostname] [--ref=<release-tag>]
#        [--include-busy] [--skip-workspaces]
#
# CROSS-RELEASE CONTRACT: older backends reset the checkout to the target tag
# and run `bash "$install_dir/infra/update.sh" "--ref=$target"` with
# FUTRX_INSTALL_DIR, FUTRX_LEGACY_INSTALL_DIR, FUTRX_UPDATE_REEXECED=1 and
# FUTRX_UPDATE_PROGRESS_PATH; older updaters also set FUTRX_UPDATE_SELECTED_REF.
# Keep this path and these arguments working; `remote-infra update` reads the
# environment.
set -euo pipefail

# main ARGS...
# Build this checkout's remote-infra and replace this process with its update.
main() {
    local checkout
    checkout="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." >/dev/null 2>&1 && pwd)"
    case " $* " in
        *" -h "*|*" --help "*) sed -n '2,/^set -euo pipefail$/{/^set -euo/d; s/^# \{0,1\}//p}' "${BASH_SOURCE[0]}"; return 0 ;;
    esac
    # shellcheck source=lib/common.sh
    . "$checkout/infra/lib/common.sh"
    # shellcheck source=lib/go-toolchain.sh
    . "$checkout/infra/lib/go-toolchain.sh"
    require_root "this updater"
    # Started without HOME (systemd-run, cloud-init), Go has no module cache.
    export HOME="${HOME:-/root}"
    export PATH="/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin"
    ensure_checkout_go_toolchain "$checkout"
    build_infra_tool "$checkout" "$checkout/backend/remote-infra"
    exec "$checkout/backend/remote-infra" update --kind=infrastructure "$@"
}

# Sourced (e.g. by tests) - definitions only.
if [[ -n "${BASH_SOURCE[0]:-}" ]] && [[ "${BASH_SOURCE[0]}" != "${0}" ]]; then
    return 0 2>/dev/null || exit 0
fi
main "$@"
