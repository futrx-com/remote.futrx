package codex

import "time"

// A device-code login shows its code for deviceLoginTTL, and the login
// command may run deviceLoginTimeout; its link and code must show within
// deviceLoginReadyTimeout.
const (
	deviceLoginReadyTimeout = 8 * time.Second
	deviceLoginTimeout      = 16 * time.Minute
	deviceLoginTTL          = 15 * time.Minute
)

// containerCodexDir is the CLI home in a project container, kept across
// container replacements.
const containerCodexDir = "/root/.codex"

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
