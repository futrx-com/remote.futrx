#!/bin/sh
# Remote 0.42.0 stops building applications into the server; they are published
# from the marketplace instead. Installed copies keep their records, settings and
# data, but would point at an application the catalog no longer has. Put back
# the exact version each one shipped as, from the signed marketplace index, so
# nothing is reinstalled and no container is touched. Applications nobody
# installed are left for an administrator to add from Marketplace releases.
set -eu

# Version each application had in the last release that built it in.
applications="browser:0.6.7 code-server:13 file-manager:6 hello-remote:14 scheduled-tasks:5 terminal:4"

releases=${REMOTE_MARKETPLACE_RELEASES:-https://github.com/futrx-com/remote-applications/releases/download}
store=$DATA_DIR/app-packages
records=$DATA_DIR/applications

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
key=${REMOTE_MARKETPLACE_KEY:-$work/index-signing.pub}
[ -n "${REMOTE_MARKETPLACE_KEY:-}" ] || cat >"$key" <<'KEY'
-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAtrX6JFSsLIs21OzoqTxCiZ8sxlPNDwQZuFZQa/JuYe8=
-----END PUBLIC KEY-----
KEY

fail() {
    echo "$*" >&2
    exit 1
}

installed() {
    for file in "$records/global.json" "$records"/projects/*.json; do
        [ -f "$file" ] || continue
        if jq -e --arg id "$1" 'any((. // {})[]; .applicationId == $id)' "$file" >/dev/null; then
            return 0
        else
            status=$?
            [ "$status" -eq 1 ] || fail "cannot read installed applications from $file"
        fi
    done
    return 1
}

index_verified=0
verify_index() {
    [ "$index_verified" = 0 ] || return 0
    curl -fsSL --retry 3 -o "$work/index.json" "$releases/index/index.json"
    curl -fsSL --retry 3 -o "$work/index.json.sig" "$releases/index/index.json.sig"
    base64 -d "$work/index.json.sig" >"$work/index.sig"
    openssl pkeyutl -verify -pubin -inkey "$key" -rawin \
        -in "$work/index.json" -sigfile "$work/index.sig" >/dev/null ||
        fail "the marketplace index does not match its signature"
    index_verified=1
}

restore() {
    id=$1 version=$2
    if [ -e "$store/applications/$id" ]; then
        echo "$id: already in the package store; leaving it as it is"
        return 0
    fi
    installed "$id" || return 0
    verify_index
    release=$(jq -ce --arg id "$id" --arg v "$version" \
        '[.applications[$id].versions[]? | select(.version == $v)] | first' "$work/index.json") ||
        fail "$id $version is not published in the marketplace"
    archive=$work/$id.zip
    curl -fsSL --retry 3 -o "$archive" "$(printf '%s' "$release" | jq -r .url)"
    sha256=$(printf '%s' "$release" | jq -r .sha256)
    echo "$sha256  $archive" | sha256sum -c --quiet - || fail "$id $version does not match the marketplace checksum"

    mkdir -p "$store/applications" "$store/meta" "$store/staging"
    chmod 700 "$store" "$store/applications" "$store/meta" "$store/staging"
    stage=$(mktemp -d "$store/staging/host-migration-XXXXXX")
    unzip -q "$archive" -d "$stage"
    manifest=$stage/$id/application.json
    [ -f "$manifest" ] && jq -e --arg id "$id" --arg v "$version" '.id == $id and .version == $v' "$manifest" >/dev/null ||
        fail "$id $version from the marketplace is not that application"
    chmod -R u=rwX,go= "$stage"
    jq -n --slurpfile app "$manifest" --arg file "$id-$version.zip" --arg sha256 "$sha256" \
        --argjson size "$(stat -c %s "$archive")" --argjson at "$(date +%s)" '
        {id: $app[0].id, name: $app[0].name, version: $app[0].version, scopes: $app[0].scopes,
         filename: $file, size: $size, sha256: $sha256, uploadedAt: $at,
         uploadedBy: "Remote 0.42.0 update"}' >"$store/meta/$id.json"
    chmod 600 "$store/meta/$id.json"
    mv "$stage/$id" "$store/applications/$id"
    rm -rf "$stage"
    echo "$id: restored version $version from the marketplace"
}

for application in $applications; do
    restore "${application%%:*}" "${application#*:}"
done
