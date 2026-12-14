#!/usr/bin/env bash
# Pre-rename installation helpers that run before the Go host tool is built:
# install.sh and update.sh move the checkout first, and update.sh reads the
# hostname from the installed unit. The legacy service hand-off during the
# restart lives in Go (backend/cmd/infra/internal/systemd).

# Moves the pre-rename checkout to its canonical path without copying or
# overwriting data. A compatibility symlink keeps the legacy systemd unit
# runnable until the new unit has passed its health check.
migrate_legacy_install_dir() {
    local canonical_dir="$1" legacy_dir="$2"
    local canonical_target legacy_target

    FUTRX_INSTALL_PATH_MIGRATED=0

    if [ -L "$legacy_dir" ]; then
        canonical_target="$(readlink -f -- "$canonical_dir" 2>/dev/null || true)"
        legacy_target="$(readlink -f -- "$legacy_dir" 2>/dev/null || true)"
        if [ -n "$canonical_target" ] && [ "$legacy_target" = "$canonical_target" ]; then
            return 0
        fi
        echo "$legacy_dir is a symlink to an unexpected target; refusing to replace it" >&2
        return 1
    fi

    if [ ! -e "$legacy_dir" ]; then
        return 0
    fi
    if [ ! -d "$legacy_dir/.git" ]; then
        echo "$legacy_dir exists but is not an installed git checkout; refusing to move it" >&2
        return 1
    fi
    if [ -e "$canonical_dir" ]; then
        if [ -d "$canonical_dir" ] && [ -z "$(ls -A "$canonical_dir" 2>/dev/null)" ]; then
            rmdir -- "$canonical_dir"
        else
            echo "both $legacy_dir and $canonical_dir exist; refusing to overwrite either install" >&2
            return 1
        fi
    fi

    echo "==> Migrating installation from $legacy_dir to $canonical_dir"
    if ! mv -- "$legacy_dir" "$canonical_dir"; then
        echo "could not move the legacy installation to $canonical_dir" >&2
        return 1
    fi
    if ! ln -s -- "$canonical_dir" "$legacy_dir"; then
        echo "could not create the compatibility link; rolling the installation back" >&2
        if ! mv -- "$canonical_dir" "$legacy_dir"; then
            echo "rollback failed; installation remains at $canonical_dir" >&2
        fi
        return 1
    fi
    FUTRX_INSTALL_PATH_MIGRATED=1
}

installed_hostname_from_units() {
    local unit hostname
    for unit in "$@"; do
        [ -r "$unit" ] || continue
        hostname="$(sed -n 's|^Environment=BASE_URL=https://||p' "$unit" | head -1)"
        if [ -n "$hostname" ]; then
            printf '%s\n' "$hostname"
            return 0
        fi
    done
    return 1
}
