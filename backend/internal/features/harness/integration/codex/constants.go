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

// Codex's identity and sign-in, as the manifest declares them.
const (
	label              = "Codex"
	signInMethod       = "chatgpt"
	signInLabel        = "ChatGPT"
	signInInstructions = "Starts `codex login --device-auth` on the host. Sign in with ChatGPT so Codex uses subscription limits instead of API-key billing."
	// deviceURLPattern and deviceCodePattern find the link and the code
	// `codex login --device-auth` prints.
	deviceURLPattern  = `https://auth\.openai\.com/codex/device`
	deviceCodePattern = `[A-Z0-9]{4}-[A-Z0-9]{5}`
	// credentialFile is the login in the CLI home; apiKeyVariable would
	// bill an API key instead of the subscription.
	credentialFile = "auth.json"
	apiKeyVariable = "OPENAI_API_KEY"
	// homeDir is the CLI home in the user's home, homeVariable the variable
	// that moves it, and skillsDir the skills folder in it.
	homeDir      = ".codex"
	homeVariable = "CODEX_HOME"
	skillsDir    = "skills"
)

// appServerCommand starts the app server, through which Codex runs, lists
// its models, describes its login, and reads its plan limits.
const appServerCommand = "app-server"

// modelListPageSize is how many models one model/list page asks for.
const modelListPageSize = 100
