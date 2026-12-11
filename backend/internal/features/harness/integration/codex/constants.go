package codex

import "time"

const codexAccountCommand = `set -eu
run_home=$1
shared_home=$2
shift 2
for name in AGENTS.md config.toml skills; do
  target="$shared_home/$name"
  link="$run_home/$name"
  if { [ -e "$target" ] || [ -L "$target" ]; } && [ ! -e "$link" ] && [ ! -L "$link" ]; then
    ln -s "$target" "$link"
  fi
done
exec "$@"`

const (
	deviceLoginReadyTimeout = 8 * time.Second
	deviceLoginTimeout      = 16 * time.Minute
	deviceLoginTTL          = 15 * time.Minute
)

const (
	hostCodexDir  = "/root/.codex"
	hostCodexAuth = "/root/.codex/auth.json"

	containerCodexDir    = "/root/.codex"
	containerCodexAuth   = "/root/.codex/auth.json"
	workspaceCodexHome   = "/workspace/.codex"
	containerCodexSkills = "/root/.codex/skills"
)

// planUsageExitGrace lets Codex exit after answering a plan-usage read before its
// process group is stopped.
const planUsageExitGrace = time.Second
