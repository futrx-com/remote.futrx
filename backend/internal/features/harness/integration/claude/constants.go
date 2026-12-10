package claude

import "time"

const (
	containerClaudeHome  = "/root/.claude"
	claudeAccountCommand = `set -eu
run_home=$1
shared_home=$2
shift 2
for name in CLAUDE.md settings.json settings.local.json commands skills plugins; do
  target="$shared_home/$name"
  link="$run_home/$name"
  if { [ -e "$target" ] || [ -L "$target" ]; } && [ ! -e "$link" ] && [ ! -L "$link" ]; then
    ln -s "$target" "$link"
  fi
done
exec "$@"`
)

const (
	claudeLoginTimeout = 10 * time.Minute
	claudeURLReadWait  = 15 * time.Second
	claudeExitWait     = 30 * time.Second
)

// claudeFullSignInLinkEnv makes newer CLIs print the full authorization URL
// that claudeAuthURLRE matches instead of the short claude.ai link.
const claudeFullSignInLinkEnv = "CLAUDE_CODE_FULL_SIGN_IN_LINK=1"

const fastServiceTier = "fast"

const ultracodeEffort = "ultracode"

const modelResolutionWorkers = 4

// claudeUsageRequestID names the one control request a usage read sends.
const claudeUsageRequestID = "remote-plan-usage"

// planUsageExitGrace lets Claude exit after answering a plan-usage read before its
// process group is stopped.
const planUsageExitGrace = 2 * time.Second
