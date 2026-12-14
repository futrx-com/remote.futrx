#!/usr/bin/env bash
# Release-tag selection for checkout selection in install.sh (steps/00) and
# update.sh, which run before the release's Go toolchain is installed. Build
# versions, candidate baselines and update kinds live in Go
# (backend/cmd/infra/internal/release), which must order tags the same way.
# This file is sourced by install/update scripts; do not enable shell options.

# release_version_train VERSION
# Prints MAJOR.MINOR for a version with at least major, minor, and patch
# components. A leading "v" and legacy fourth components are accepted.
release_version_train() {
    local version="${1#v}"
    if ! printf '%s' "$version" | grep -qE '^[0-9]+\.[0-9]+\.[0-9]+(\.[0-9]+)*$'; then
        return 1
    fi
    local major minor remainder
    IFS=. read -r major minor remainder <<EOF
$version
EOF
    printf '%s.%s\n' "$major" "$minor"
}

# release_highest_tag
# Reads tag names from standard input and prints the highest complete numeric
# release. The optional "v" prefix is removed only for ordering, so mixed
# prefixed/unprefixed tags compare by their numeric version rather than by raw
# refname. For an equal version, the unprefixed spelling wins deterministically.
release_highest_tag() {
    local ranked tag
    ranked="$(
        while IFS= read -r tag; do
            if release_version_train "$tag" >/dev/null; then
                printf '%s\t%s\n' "${tag#v}" "$tag"
            fi
        done | LC_ALL=C sort -t $'\t' -k1,1Vr -k2,2 | sed -n '1p'
    )"
    [ -n "$ranked" ] || return 1
    printf '%s\n' "${ranked#*$'\t'}"
}

# release_latest_tag REPOSITORY
# Prints the highest complete numeric release tag available in a checkout.
# Non-release tags and legacy two-component tags are ignored.
release_latest_tag() {
    local repository="$1"
    git -C "$repository" tag --list '[0-9]*' 'v[0-9]*' |
        release_highest_tag
}
