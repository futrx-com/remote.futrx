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

// modelListPageSize is how many models one model/list page asks for.
const modelListPageSize = 100

// limitResetNote is when OpenAI accepts a reset and what else one changes
// (https://help.openai.com/en/articles/20001498-how-banked-codex-resets-work).
const limitResetNote = "OpenAI normally accepts a reset only when a limit is below 80% remaining. Using one can change the date your limits next refresh."

const (
	appServerInitializeRequestID appServerRequestID = iota + 1
	appServerThreadRequestID
	appServerTurnRequestID
	appServerInterruptRequestID
	appServerCheckpointRequestID
	appServerCompactRequestID
	appServerArchiveRequestID
	appServerInjectRequestID
	appServerUnarchiveRequestID
	appServerTerminalsRequestID
)

// An Exchange's handshake has the first request ID, and its calls the
// ones after it.
const (
	exchangeInitializeID = 1
	exchangeFirstCallID  = 2
)

// An export's compaction checkpoint is read for up to
// compactionReadTimeout after the compaction completed, every
// compactionPollInterval; then the server has exportCloseGrace to exit.
const (
	compactionReadTimeout  = 5 * time.Second
	compactionPollInterval = 100 * time.Millisecond
	exportCloseGrace       = 5 * time.Second
)

const localOpenAIProvider = "openai_local_compact"

// The pinned app-server enforces this character count across all text items
// in turn/start, independently of the chosen model's token window.
const maxTurnInputChars = 1 << 20

const (
	CodexHarnessBinary         = "codex"
	CodexHarnessPackage        = "@openai/codex"
	CodexHarnessVersionPin     = "CODEX_CLI_VERSION"
	CodexHarnessVersionFlag    = "--version"
	CodexHarnessInstallTimeout = 5 * time.Minute
	CodexHarnessWaitTimeout    = 2 * time.Minute
	CodexHarnessAppServer      = "app-server"
)

// useSkills introduces the skills a turn invokes, each as a $<name> mention,
// which Codex resolves anywhere in the message.
const useSkills = "Use these skills for this request:"

// A runtime model catalog is published as catalogFile in the CLI home,
// beside catalogHashFile, the hash of its content.
const (
	catalogFile     = "model-catalog.json"
	catalogHashFile = ".model-catalog.sha256"
)
