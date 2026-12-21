#!/usr/bin/env bash
set -euo pipefail

TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" >/dev/null 2>&1 && pwd)"
REPO_ROOT="$(cd "$TESTS_DIR/../.." >/dev/null 2>&1 && pwd)"
INSTALLER="$TESTS_DIR/../install.sh"
PREREQUISITES="$TESTS_DIR/../steps/01-prerequisites.sh"

fail() {
    echo "FAIL: $*" >&2
    exit 1
}

bash -n "$INSTALLER"
bash -n "$PREREQUISITES"
# Host agents converge in `remote-infra install` (backend/cmd/infra) after it
# selects the release; the bootstrap only installs Go before handing over.
if grep -Fq 'install-host-agents' "$PREREQUISITES" || grep -Fq 'install-host-agents' "$INSTALLER"; then
    fail "the shell bootstrap installs host agents before the release is selected"
fi
prerequisites_line="$(grep -n 'step_01_prerequisites "$CHECKOUT_DIR"' "$INSTALLER" | tail -1 | cut -d: -f1)"
handoff_line="$(grep -n 'remote_replace_process "$CHECKOUT_DIR/backend/remote-infra"' "$INSTALLER" | tail -1 | cut -d: -f1)"
if [ -z "$prerequisites_line" ] || [ -z "$handoff_line" ] || [ "$prerequisites_line" -ge "$handoff_line" ]; then
    fail "prerequisites must be installed before the Go convergence hand-off"
fi
# The managed host CLI directory leads PATH in Go now
# (backend/cmd/infra/environment.go, pinned by update_test.go).

for stale_contract in \
    'ensure_agent_cli' \
    '@anthropic-ai/claude-code' \
    '@openai/codex' \
    '@moonshot-ai/kimi-code' \
    'CLAUDE_CODE_VERSION CODEX_CLI_VERSION KIMI_CODE_VERSION'; do
    if grep -Fq "$stale_contract" "$PREREQUISITES" || grep -Fq "$stale_contract" "$INSTALLER"; then
        fail "infrastructure bootstrap still hardcodes agent policy: $stale_contract"
    fi
done

# shellcheck source=../versions.env
. "$TESTS_DIR/../versions.env"
plan="$(cd "$REPO_ROOT/backend" && go run ./cmd/install-host-agents -plan)"
grep -Fxq $'claude\tclaude\t'"$CLAUDE_CODE_VERSION"$'\tnpm\t@anthropic-ai/claude-code' <<<"$plan" || \
    fail "host plan is missing Claude"
grep -Fxq $'codex\tcodex\t'"$CODEX_CLI_VERSION"$'\tnpm\t@openai/codex' <<<"$plan" || \
    fail "host plan is missing Codex"
grep -Fxq $'kimi\tkimi\t'"$KIMI_CODE_VERSION"$'\timage-repair\t@moonshot-ai/kimi-code' <<<"$plan" || \
    fail "host plan is missing Kimi"
grep -Fxq $'antigravity\tagy\t'"$ANTIGRAVITY_CLI_VERSION"$'\tscript\t-' <<<"$plan" || \
    fail "host plan is missing Antigravity"

grep -Fxq $'opencode\topencode\t'"$OPENCODE_VERSION"$'\tnpm\topencode-ai@npm:@opencode/cli' <<<"$plan" || \
    fail "host plan is missing OpenCode"

grep -Fxq $'pi\tpi\t'"$PI_CODING_AGENT_VERSION"$'\tnpm\t@earendil-works/pi-coding-agent' <<<"$plan" || \
    fail "host plan is missing Pi"

echo "host agent install tests passed"
