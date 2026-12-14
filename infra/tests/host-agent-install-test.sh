#!/usr/bin/env bash
set -euo pipefail

TESTS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" >/dev/null 2>&1 && pwd)"
REPO_ROOT="$(cd "$TESTS_DIR/../.." >/dev/null 2>&1 && pwd)"
INSTALLER="$TESTS_DIR/../install.sh"
CHECKOUT_STEP="$TESTS_DIR/../steps/00-checkout.sh"
PREREQUISITES="$TESTS_DIR/../steps/01-prerequisites.sh"

fail() {
    echo "FAIL: $*" >&2
    exit 1
}

bash -n "$INSTALLER"
bash -n "$CHECKOUT_STEP"
bash -n "$PREREQUISITES"
# Host agents converge in `remote-infra install` (backend/cmd/infra), which
# only runs from the selected checkout; its Go tests pin the command line.
if grep -Fq 'install-host-agents' "$PREREQUISITES"; then
    fail "host installer runs before the selected application checkout is available"
fi
checkout_source_line="$(grep -n 'steps/00-checkout.sh' "$INSTALLER" | tail -1 | cut -d: -f1)"
prerequisites_source_line="$(grep -n 'steps/01-prerequisites.sh' "$INSTALLER" | tail -1 | cut -d: -f1)"
handoff_line="$(grep -n 'remote_replace_process "$INSTALL_DIR/backend/remote-infra"' "$INSTALLER" | tail -1 | cut -d: -f1)"
if [ -z "$checkout_source_line" ] || [ -z "$prerequisites_source_line" ] || [ -z "$handoff_line" ] || \
   [ "$checkout_source_line" -ge "$prerequisites_source_line" ] || \
   [ "$prerequisites_source_line" -ge "$handoff_line" ]; then
    fail "target checkout must be selected before prerequisites and the Go convergence hand-off"
fi
grep -Fq 'remote_exec_selected_installer "$INSTALL_DIR/infra/install.sh" "$@"' "$CHECKOUT_STEP" || \
    fail "checkout selection does not re-execute the selected installer"
grep -Fq 'HOST_CLI_PREFIX="$INSTALL_DIR/data/host-clis"' "$INSTALLER" || \
    fail "installer does not define an application-owned host CLI prefix"
grep -Fq 'PATH="$HOST_CLI_BIN_DIR:/usr/local/sbin:/usr/local/bin:' "$INSTALLER" || \
    fail "installer does not put the managed host CLI directory first on PATH"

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

echo "host agent install tests passed"
