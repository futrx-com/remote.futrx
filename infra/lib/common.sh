#!/usr/bin/env bash
# Shared helpers for the shell that runs before the Go host tool exists:
# install.sh (after its checkout is on disk), update.sh, steps/ and the QA
# deployment scripts.
#
# Source this file — it defines functions only and executes nothing. Callers
# are expected to run under `set -euo pipefail`.

# Colored status output, matching the Go tool's console (internal/host), so
# shell and Go steps read the same in one log. lib/go-toolchain.sh uses them.
log()  { printf "\n\033[1;36m==> %s\033[0m\n" "$*"; }
warn() { printf "\n\033[1;33m!! %s\033[0m\n" "$*"; }
ok()   { printf "\033[1;32m✓\033[0m %s\n" "$*"; }
err()  { printf "\n\033[1;31m✗ %s\033[0m\n" "$*" >&2; }

# require_root SUBJECT
# Abort unless running as root, e.g. require_root "this updater" prints
# "this updater needs root; rerun with sudo".
require_root() {
    if [ "$EUID" -ne 0 ]; then
        printf '%s needs root; rerun with sudo\n' "$1" >&2
        exit 1
    fi
}

# build_infra_tool CHECKOUT OUTPUT
# Build the Go host tool (backend/cmd/infra) from CHECKOUT into OUTPUT. It
# runs before remote-infra provisions swap. From a cold build cache it peaks
# at about 235 MB in one compiler or linker process and 340 MB for the whole
# build on six cores (less with fewer), which a 1 GB host holds without swap.
build_infra_tool() {
    go -C "$1/backend" build -trimpath -o "$2" ./cmd/infra
}
