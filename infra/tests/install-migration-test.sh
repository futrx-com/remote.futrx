#!/usr/bin/env bash
set -euo pipefail

TEST_DIR="$(mktemp -d)"
trap 'command rm -rf -- "$TEST_DIR"' EXIT

# shellcheck source=../lib/install-migration.sh
. "$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/lib/install-migration.sh"

fail() {
    echo "FAIL: $*" >&2
    exit 1
}

CANONICAL_DIR="$TEST_DIR/remote.futrx"
LEGACY_DIR="$TEST_DIR/remote.futrx.dev"
mkdir -p "$LEGACY_DIR/.git" "$LEGACY_DIR/data"
printf 'preserved\n' > "$LEGACY_DIR/data/state"

migrate_legacy_install_dir "$CANONICAL_DIR" "$LEGACY_DIR"
[ "$FUTRX_INSTALL_PATH_MIGRATED" -eq 1 ] || fail "migration was not reported to the caller"
[ -d "$CANONICAL_DIR/.git" ] || fail "canonical checkout was not created"
[ "$(cat "$CANONICAL_DIR/data/state")" = "preserved" ] || fail "data was not preserved"
[ -L "$LEGACY_DIR" ] || fail "legacy compatibility link was not created"
[ "$(readlink -f "$LEGACY_DIR")" = "$(readlink -f "$CANONICAL_DIR")" ] || \
    fail "legacy compatibility link points at the wrong path"
migrate_legacy_install_dir "$CANONICAL_DIR" "$LEGACY_DIR"

mkdir -p "$TEST_DIR/conflict-new/.git" "$TEST_DIR/conflict-old/.git"
if migrate_legacy_install_dir "$TEST_DIR/conflict-new" "$TEST_DIR/conflict-old" 2>/dev/null; then
    fail "conflicting installations were accepted"
fi

CANONICAL_UNIT="$TEST_DIR/remote.futrx.service"
LEGACY_UNIT="$TEST_DIR/remote.futrx.dev.service"
printf 'Environment=BASE_URL=https://new.example.com\n' > "$CANONICAL_UNIT"
printf 'Environment=BASE_URL=https://old.example.com\n' > "$LEGACY_UNIT"
[ "$(installed_hostname_from_units "$CANONICAL_UNIT" "$LEGACY_UNIT")" = "new.example.com" ] || \
    fail "canonical unit hostname was not preferred"
rm -f -- "$CANONICAL_UNIT"
[ "$(installed_hostname_from_units "$CANONICAL_UNIT" "$LEGACY_UNIT")" = "old.example.com" ] || \
    fail "legacy unit hostname was not detected"

echo 'install migration tests passed'
