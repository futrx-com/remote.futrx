#!/usr/bin/env bash
# Writes a placeholder Kimi Code login so a test installation can open its
# workspace without a real agent account.
#
# Until an administrator saves a Claude, Codex or Kimi login, Remote shows
# only "Connect an AI provider". Kimi is the one agent whose login Remote
# checks offline: a file in the Kimi home's credentials folder holding a
# token whose refresh token has not expired, and whose user_id claim names
# the account (describeAccount and accountIdentity in
# backend/internal/modules/harness/integration/kimi). The tour then saves it
# with "Save current login", as an administrator would save a real one.
#
# The tokens are unsigned and carry only {"user_id":"deploy-test",
# "sub":"deploy-test"}, with no expiry. Kimi's servers reject them, so a chat
# with Kimi fails; every other page works.
#
# Usage: connect-placeholder-agent.sh <kimi-home>
#   The installed service runs with HOME=/root, so its Kimi home is
#   /root/.kimi-code (run with sudo).
set -euo pipefail

kimi_home="${1:?usage: connect-placeholder-agent.sh <kimi-home>}"
install -d -m 0700 "$kimi_home" "$kimi_home/credentials"
umask 077
cat > "$kimi_home/credentials/kimi-code-placeholder.json" <<'EOF'
{
  "access_token": "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJ1c2VyX2lkIjoiZGVwbG95LXRlc3QiLCJzdWIiOiJkZXBsb3ktdGVzdCJ9.placeholder",
  "refresh_token": "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJ1c2VyX2lkIjoiZGVwbG95LXRlc3QiLCJzdWIiOiJkZXBsb3ktdGVzdCJ9.placeholder"
}
EOF
echo "Placeholder Kimi Code login written to $kimi_home/credentials"
