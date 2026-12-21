#!/usr/bin/env bash
# cli-diff.sh — show what changes for Remote between two releases of an agent
# CLI, before the pin in versions.env moves. See README.md in this folder.
#
#   .development/updates/cli-diff.sh <claude|codex|kimi|opencode|pi|deepseek|antigravity> [old] [new]
#
# old defaults to the version pinned in versions.env and new to the vendor's
# latest release. The script installs both into a scratch folder, never into
# the system, and prints:
#   - the engines (Node versions) each release declares;
#   - a diff of the help of every command Remote runs;
#   - for Codex, the app-server protocol changes in the methods Remote calls
#     and handles, and whether the -c overrides Remote passes still apply;
#   - for Claude Code, a diff of its tool input types (sdk-tools.d.ts);
#   - for Antigravity, the SHA-512 of both release archives, for the pins.
# Set CLI_DIFF_KEEP=1 to keep the scratch folder.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo="$(cd "$here/../.." && pwd)"
versions="$repo/backend/internal/modules/harness/service/provisioning/versions.env"
integration="$repo/backend/internal/modules/harness/integration"

usage() {
    sed -n '3,4p' "$0" | sed 's/^# \{0,1\}//' >&2
    exit 2
}

pin() { sed -n "s/^$1=//p" "$versions"; }

[ $# -ge 1 ] || usage
cli="$1"
# Each CLI: its npm package (empty for a release archive), its binary, its pin,
# and the commands, after the binary, whose help Remote depends on.
launch=("")
case "$cli" in
    claude)
        package="@anthropic-ai/claude-code" binary="claude" pin_name="CLAUDE_CODE_VERSION"
        commands=("" "auth" "auth login" "auth status")
        ;;
    codex)
        package="@openai/codex" binary="codex" pin_name="CODEX_CLI_VERSION"
        launch=("app-server")
        commands=("" "app-server" "login")
        ;;
    kimi)
        package="@moonshot-ai/kimi-code" binary="kimi" pin_name="KIMI_CODE_VERSION"
        commands=("" "login" "session" "session list" "acp" "fork" "export" "provider" "vis")
        ;;
    opencode)
        package="@opencode/cli" binary="opencode" pin_name="OPENCODE_VERSION"
        launch=("acp")
        commands=("" "acp" "models")
        ;;
    pi)
        package="@earendil-works/pi-coding-agent" binary="pi" pin_name="PI_CODING_AGENT_VERSION"
        commands=("")
        ;;
    deepseek)
        package="@deepseek-ai/dsh" binary="dsh" pin_name="DEEPSEEK_HARNESS_VERSION"
        # --patch belongs to dsh itself, --json and --session-id to the profile.
        launch=("" "--profile headless")
        commands=("${launch[@]}")
        ;;
    antigravity)
        package="" binary="agy" pin_name="ANTIGRAVITY_CLI_VERSION"
        commands=("" "login" "models" "plugin" "plugin list" "plugin install")
        ;;
    *) usage ;;
esac

if [ "${CLI_DIFF_FLAGS_ONLY:-0}" = 1 ]; then commands=("${launch[@]}"); fi

latest() {
    if [ -n "$package" ]; then
        npm view "$package" version
    else
        curl -fsSL "https://api.github.com/repos/google-antigravity/antigravity-cli/releases/latest" |
            node -e 'let s="";process.stdin.on("data",d=>s+=d).on("end",()=>console.log(JSON.parse(s).tag_name))'
    fi
}

old="${2:-$(pin "$pin_name")}"
new="${3:-$(latest)}"
[ -n "$old" ] && [ -n "$new" ] || { echo "cli-diff: cannot resolve the versions to compare" >&2; exit 1; }

work="$(mktemp -d "${TMPDIR:-/tmp}/cli-diff.XXXXXX")"
if [ "${CLI_DIFF_KEEP:-0}" = 1 ]; then
    echo "scratch folder: $work" >&2
else
    trap 'rm -rf "$work"' EXIT
fi

# OpenCode changed package names at v2.
package_for() {
    if [[ "$cli" = opencode && "$1" = 1.* ]]; then
        echo opencode-ai
    else
        echo "$package"
    fi
}

# install VERSION prints the path of VERSION's binary, installed under $work.
install() {
    local version="$1" dir="$work/$1"
    mkdir -p "$dir"
    if [ -n "$package" ]; then
        npm install --silent --no-audit --no-fund --prefix "$dir" "$(package_for "$version")@$version" >"$dir/npm.log" 2>&1 ||
            { cat "$dir/npm.log" >&2; return 1; }
        echo "$dir/node_modules/.bin/$binary"
        return
    fi
    local base="https://github.com/google-antigravity/antigravity-cli/releases/download/$version" arch
    for arch in x64 arm64; do
        curl -fsSL "$base/agy_cli_linux_$arch.tar.gz" -o "$dir/agy_cli_linux_$arch.tar.gz"
    done
    tar -xzf "$dir/agy_cli_linux_x64.tar.gz" -C "$dir" antigravity
    echo "$dir/antigravity"
}

# capture BINARY VERSION writes what Remote depends on into $work/VERSION.out.
capture() {
    local bin="$1" version="$2" out="$work/$2.out" command home="$work/$2/home"
    mkdir -p "$out" "$home/.codex" "$home/.claude"
    # A scratch home, so nothing reads or writes the user's own CLI state.
    for command in "${commands[@]}"; do
        # shellcheck disable=SC2086 # command is a list of words
        HOME="$home" CODEX_HOME="$home/.codex" CLAUDE_CONFIG_DIR="$home/.claude" \
            timeout 60 "$bin" $command --help 2>&1 </dev/null | sed "s|$work/$version|<scratch>|g" >"$out/help ${command:-(top level)}.txt" || true
    done
    if [ "${CLI_DIFF_FLAGS_ONLY:-0}" = 1 ]; then return; fi
    case "$cli" in
        codex)
            HOME="$home" CODEX_HOME="$home/.codex" timeout 120 "$bin" app-server generate-json-schema --out "$out/schema" >/dev/null 2>&1 ||
                echo "codex $version could not generate its app-server schema" >&2
            ;;
        claude)
            cp "$work/$version/node_modules/$package/sdk-tools.d.ts" "$out/sdk-tools.d.ts" 2>/dev/null || true
            ;;
    esac
}

engines() {
    [ -n "$package" ] || { echo "(release archive: a standalone binary, no Node requirement)"; return; }
    local requirement
    requirement="$(npm view "$(package_for "$1")@$1" engines.node)"
    printf '%s: %s\n' "$1" "${requirement:-none}"
}

echo "# $cli: $old -> $new"
echo
echo "## Node requirement"
engines "$old"
engines "$new"
echo "Pinned Node major: $(pin NODE_MAJOR) (minimum $(pin NODE_MIN_VERSION))"

old_bin="$(install "$old")"
new_bin="$(install "$new")"
# Keep each installed release fixed while taking its measurements.
export DISABLE_AUTOUPDATER=1 KIMI_CODE_NO_AUTO_UPDATE=1 AGY_CLI_DISABLE_AUTO_UPDATE=true
export OPENCODE_DISABLE_AUTOUPDATE=1 PI_OFFLINE=1 DSH_TELEMETRY_DISABLED=1
capture "$old_bin" "$old"
capture "$new_bin" "$new"
echo
echo "## Versions reported"
echo "$old: $(HOME="$work/$old/home" "$old_bin" --version 2>&1 | tail -1)"
echo "$new: $(HOME="$work/$new/home" "$new_bin" --version 2>&1 | tail -1)"

echo
for command in "${launch[@]}"; do
    name="help ${command:-(top level)}.txt"
    if [ "${#launch[@]}" -gt 1 ]; then echo "Comparing \`$binary${command:+ $command}\`"; fi
    node "$here/launch-flags.mjs" "$work/$old.out/$name" "$work/$new.out/$name"
done
if [ "${CLI_DIFF_FLAGS_ONLY:-0}" = 1 ]; then exit 0; fi
echo
echo "## Help of the commands Remote runs"
for command in "${commands[@]}"; do
    name="help ${command:-(top level)}.txt"
    if diff -q "$work/$old.out/$name" "$work/$new.out/$name" >/dev/null; then
        echo "- \`$binary${command:+ $command}\`: unchanged"
    else
        echo "- \`$binary${command:+ $command}\`: CHANGED"
        echo '```diff'
        diff -u --label "$old" --label "$new" "$work/$old.out/$name" "$work/$new.out/$name" || true
        echo '```'
    fi
done

case "$cli" in
    codex)
        echo
        echo "## App-server protocol, in the methods Remote uses"
        node "$here/codex-schema-diff.mjs" "$work/$old.out/schema" "$work/$new.out/schema" \
            "$integration/codex" "$integration/withcodex"
        echo
        echo "## Configuration overrides (-c)"
        for version in "$old" "$new"; do
            printf -- '- %s: ' "$version"
            HOME="$work/$version/home" node "$here/codex-config-probe.mjs" "$work/$version/node_modules/.bin/codex" "$work/$version/home/probe"
        done
        ;;
    claude)
        echo
        echo "## Tool input types (sdk-tools.d.ts)"
        if diff -q "$work/$old.out/sdk-tools.d.ts" "$work/$new.out/sdk-tools.d.ts" >/dev/null 2>&1; then
            echo "unchanged"
        else
            echo '```diff'
            diff -u --label "$old" --label "$new" "$work/$old.out/sdk-tools.d.ts" "$work/$new.out/sdk-tools.d.ts" || true
            echo '```'
        fi
        ;;
    antigravity)
        echo
        echo "## SHA-512 pins for $new"
        echo "ANTIGRAVITY_LINUX_X64_SHA512=$(sha512sum "$work/$new/agy_cli_linux_x64.tar.gz" | cut -d' ' -f1)"
        echo "ANTIGRAVITY_LINUX_ARM64_SHA512=$(sha512sum "$work/$new/agy_cli_linux_arm64.tar.gz" | cut -d' ' -f1)"
        ;;
esac
