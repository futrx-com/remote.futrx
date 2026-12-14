#!/usr/bin/env bash
# Shared output, guard, and validation helpers for the infra entry points
# (install.sh, update.sh, deploy-app.sh, upgrade-workspaces.sh).
#
# Source this file — it executes nothing on its own. Callers are expected to
# run under `set -euo pipefail`. The curl|bash bootstrap block at the top of
# install.sh intentionally stays self-contained and must not source this file
# (no checkout exists on disk yet at that point).

# Colored status output. Bootstrap steps (infra/steps/*.sh) rely on these via
# `export -f` from the entry point that sources them.
log()  { printf "\n\033[1;36m==> %s\033[0m\n" "$*"; }
warn() { printf "\n\033[1;33m!! %s\033[0m\n" "$*"; }
ok()   { printf "\033[1;32m✓\033[0m %s\n" "$*"; }
err()  { printf "\n\033[1;31m✗ %s\033[0m\n" "$*" >&2; }

# die MESSAGE...
# Print a plain error to stderr and exit 1. Use err() + exit for styled or
# non-1 exits instead.
die() {
    printf '%s\n' "$*" >&2
    exit 1
}

# require_root SUBJECT
# Abort unless running as root, e.g. require_root "this installer" prints
# "this installer needs root; rerun with sudo".
require_root() {
    if [ "$EUID" -ne 0 ]; then
        printf '%s needs root; rerun with sudo\n' "$1" >&2
        exit 1
    fi
}

# validate_full_sha VALUE
# Abort unless VALUE is a full 40-character commit SHA. The error text is
# pinned by infra/tests/qa-scripts-test.sh — keep it byte-identical.
validate_full_sha() {
    if ! printf '%s' "${1:-}" | grep -qE '^[0-9a-fA-F]{40}$'; then
        printf -- '--ref must be a full 40-character commit SHA\n' >&2
        exit 1
    fi
}

# script_dir
# Print the directory containing the calling script. Call at the caller's top
# level so BASH_SOURCE[1] is the caller's file.
script_dir() {
    ( cd "$(dirname "${BASH_SOURCE[1]}")" >/dev/null 2>&1 && pwd )
}

# build_infra_tool CHECKOUT OUTPUT
# Build the Go host tool (backend/cmd/infra) from CHECKOUT into OUTPUT. Most
# host convergence lives there; the shell keeps only what must run before Go
# is installed or what deployed releases call by path.
build_infra_tool() {
    go -C "$1/backend" build -trimpath -o "$2" ./cmd/infra
}

# run_infra_tool CHECKOUT ARGS...
# Build the Go host tool from CHECKOUT into a temporary directory, run it with
# ARGS, remove it, and return its exit status. The tool runs from the checkout
# that invoked it, as the shell it replaces did, even if it resets that
# checkout to another release while running.
run_infra_tool() {
    local checkout="$1" build_dir status=0
    shift
    if ! command -v go >/dev/null 2>&1; then
        printf 'missing required command: go\nrun infra/update.sh to converge host dependencies\n' >&2
        return 1
    fi
    build_dir="$(mktemp -d)" || return 1
    if ! build_infra_tool "$checkout" "$build_dir/remote-infra"; then
        rm -rf -- "$build_dir"
        return 1
    fi
    "$build_dir/remote-infra" "$@" || status=$?
    rm -rf -- "$build_dir"
    return "$status"
}
