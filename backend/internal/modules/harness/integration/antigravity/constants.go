package antigravity

// printTimeout bounds one agy run. Runs are stopped by the app's own run
// lifecycle well before this backstop.
const printTimeout = "240m"

// maxMessageBytes is the most agy takes in one message: it keeps the first
// 192,000 bytes of a longer one and replaces the rest with
// "<truncated N bytes>", without an error (agy 1.5.29).
const maxMessageBytes = 192_000

// skillsDir is agy's skills folder in its home, in antigravity-cli, and in
// config, which it reads in that order before the workspace's.
const skillsDir = "skills"

// homeDir is where agy keeps its config, rules, plugins, and state, relative
// to the user's home.
const homeDir = ".gemini"

// stateDirUnderHome is where agy stores conversations and headless auth
// state, relative to the user's home.
const stateDirUnderHome = ".gemini/antigravity-cli"

// conversationsDir is where agy keeps each conversation, relative to its
// home, as <id> followed by conversationSuffix.
const (
	conversationsDir   = "antigravity-cli/conversations"
	conversationSuffix = ".db"
)

// releaseBaseURL contains version-addressed Antigravity CLI assets.
const releaseBaseURL = "https://github.com/google-antigravity/antigravity-cli/releases/download"

// signInMethod names the Google-account sign-in, the only one Remote offers.
const signInMethod = "google"

// signInInstructions tell the user how to sign agy in.
const signInInstructions = "Sign in with your Google account in Remote's harness settings: open the sign-in link, sign in, then paste the code Google shows."

// loginURLPattern matches the Google sign-in link `agy login --no-browser`
// prints.
const loginURLPattern = `https://accounts\.google\.com/o/oauth2/auth\?[^[:space:][:cntrl:]]+`

// The presence of the empty session marker selects the unified token.
// Earlier versions of agy only read the legacy path.
const (
	legacyLoginFile = "antigravity-cli/antigravity-oauth-token"
	loginFile       = legacyLoginFile + "-unified"
	sessionFile     = loginFile + "-session"
)

// fileLoginStorage keeps the login on disk so Remote can copy it into projects.
const fileLoginStorage = "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1"

// Option IDs of Antigravity's own controls.
const (
	optionPrintTimeout = "antigravity.print_timeout"
	optionSandbox      = "antigravity.sandbox"
	optionAgent        = "antigravity.agent"
	optionAddDirs      = "antigravity.add_dirs"
)

// inputAcceptedStatus marks the delivery evidence of agy's user_input step.
const inputAcceptedStatus = "antigravity_user_input_done"
