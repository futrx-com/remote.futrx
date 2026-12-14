#!/usr/bin/env bash
# Tag selection used by checkout selection before Go is installed. The Go
# release package (backend/cmd/infra/internal/release) covers build versions,
# candidate baselines and update kinds, and must order tags the same way.
set -euo pipefail

TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" >/dev/null 2>&1 && pwd)"
# shellcheck source=../lib/release-version.sh
. "$TESTS_DIR/../lib/release-version.sh"

fail() {
    echo "FAIL: $*" >&2
    exit 1
}

[ "$(release_version_train 0.3.1)" = "0.3" ] || fail "release train of 0.3.1"
[ "$(release_version_train v1.9.5.2)" = "1.9" ] || fail "legacy four-component train"
if release_version_train 0.3 >/dev/null; then
    fail "accepted a legacy two-component version"
fi
if release_version_train candidate >/dev/null; then
    fail "accepted a non-numeric version"
fi

[ "$(printf '0.9.0\nv0.10.0\n0.10.0\nnext\n0.2\n' | release_highest_tag)" = "0.10.0" ] ||
    fail "unprefixed tag did not win an equal version"
if printf 'next\n0.2\n' | release_highest_tag >/dev/null; then
    fail "selected a release from tags with no complete release"
fi

REPOSITORY="$(mktemp -d)"
trap 'rm -rf -- "$REPOSITORY"' EXIT
git init --quiet "$REPOSITORY"
git -C "$REPOSITORY" config user.name Test
git -C "$REPOSITORY" config user.email test@example.com
git -C "$REPOSITORY" commit --quiet --allow-empty -m release
for tag in 1.2.3 1.3.0 1.10 v9.0.0 v10.0.0 latest; do
    git -C "$REPOSITORY" tag "$tag"
done
[ "$(release_latest_tag "$REPOSITORY")" = "v10.0.0" ] ||
    fail "mixed v-prefixed tags were not sorted by normalized numeric version"

echo "release version tests passed"
