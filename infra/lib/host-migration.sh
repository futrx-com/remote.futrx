#!/usr/bin/env bash
# One-time host migrations from backend/cmd/migrate/releases/*/host.sh.
# This file is sourced by install and deploy scripts; do not enable shell options.

# remote_run_host_migrations SOURCE_DIR DATA_DIR VERSION [--offline]
# Builds the migrate command from SOURCE_DIR and applies pending host scripts
# before the new application starts. A numeric release VERSION applies scripts
# through that release. Any other build version — "dev" or a QA candidate such
# as "qa-0.41.1-0123456789ab" — applies every host script the checkout
# contains, because its binary already has every change they prepare for.
# Receipts under DATA_DIR/host-migrations make each script run once per server.
remote_run_host_migrations() {
    local source_dir="$1" data_dir="$2" version="$3" build_dir status=0
    local args=(--host)
    if [ "$#" -gt 3 ]; then args+=("$4"); fi
    if printf '%s' "$version" | grep -qE '^v?[0-9]+\.[0-9]+\.[0-9]+(\.[0-9]+)*$'; then
        args+=("--target-version=${version#v}")
    fi
    build_dir="$(mktemp -d)" || return 1
    (cd "$source_dir/backend" && go build -o "$build_dir/migrate" ./cmd/migrate &&
        DATA_DIR="$data_dir" "$build_dir/migrate" "${args[@]}") || status=$?
    rm -rf -- "$build_dir"
    return "$status"
}
