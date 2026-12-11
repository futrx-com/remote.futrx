package antigravity

// printTimeout bounds one agy run. Runs are stopped by the app's own run
// lifecycle well before this backstop.
const printTimeout = "240m"

// homeDir is where agy keeps its config, rules, plugins, and state, relative
// to the user's home.
const homeDir = ".gemini"

// stateDirUnderHome is where agy stores conversations and headless auth
// state, relative to the user's home.
const stateDirUnderHome = ".gemini/antigravity-cli"

// releaseBaseURL contains version-addressed Antigravity CLI assets.
const releaseBaseURL = "https://github.com/google-antigravity/antigravity-cli/releases/download"

// signInMethod names the Google-account sign-in, the only one Remote offers.
const signInMethod = "google"

// signInInstructions tell the user how to sign agy in.
const signInInstructions = "Open the project's Terminal application, run `agy`, and complete its sign-in flow."

// Option IDs of Antigravity's own controls.
const (
	optionSandbox = "antigravity.sandbox"
	optionAgent   = "antigravity.agent"
	optionAddDirs = "antigravity.add_dirs"
)

// inputAcceptedStatus marks the delivery evidence of agy's user_input step.
const inputAcceptedStatus = "antigravity_user_input_done"
