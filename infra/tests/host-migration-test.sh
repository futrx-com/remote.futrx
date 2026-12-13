#!/usr/bin/env bash
set -euo pipefail

INFRA_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TEST_DIR="$(mktemp -d)"
trap 'rm -rf -- "$TEST_DIR"' EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }

# shellcheck source=../lib/host-migration.sh
. "$INFRA_DIR/lib/host-migration.sh"

mkdir -p "$TEST_DIR/source/backend"
# The fake toolchain "builds" a migrate command that records how it was run.
go() {
    [ "$1 $2" = "build -o" ] && [ "$4" = ./cmd/migrate ] || fail "unexpected go $*"
    [ "$PWD" = "$TEST_DIR/source/backend" ] || fail "built outside the source backend"
    printf '#!/bin/sh\nprintf "%%s|%%s\\n" "$DATA_DIR" "$*" > "%s"\nexit "${MIGRATE_STATUS:-0}"\n' \
        "$TEST_DIR/ran" > "$3"
    chmod 0755 "$3"
}

expect() {
    local version="$1" want="$2"
    rm -f "$TEST_DIR/ran"
    remote_run_host_migrations "$TEST_DIR/source" "$TEST_DIR/data" "$version" ||
        fail "$version: helper failed"
    [ "$(cat "$TEST_DIR/ran")" = "$TEST_DIR/data|$want" ] ||
        fail "$version: ran $(cat "$TEST_DIR/ran"), want $want"
}

expect 0.42.0 "--host --target-version=0.42.0"
expect v0.42.1 "--host --target-version=0.42.1"
expect dev "--host"
expect qa-0.41.1-0123456789ab "--host"
expect qa-0123456789ab "--host"

if MIGRATE_STATUS=3 remote_run_host_migrations "$TEST_DIR/source" "$TEST_DIR/data" 0.42.0; then
    fail "a failed migration was reported as success"
fi

echo "host migration tests passed"
