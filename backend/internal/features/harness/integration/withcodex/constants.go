package withcodex

// family identifies the harnesses that run Codex against another vendor's
// models, familyLabel names their CLI, and shortLabel follows the vendor in
// each harness's label, as in "DeepSeek (Codex)".
const (
	family      = "withcodex"
	familyLabel = "Codex"
	shortLabel  = "Codex"
)

// imageLabel is the Codex CLI's label in the container image, shared with
// the Codex harness.
const imageLabel = "codex"

// wireAPI is the only API Codex speaks to a model provider: OpenAI's
// Responses API.
const wireAPI = "responses"

// The sign-in: one api-key method, signInMethod, whose key reaches runs in
// the vendor's variable. openAIKeyVariable would point Codex at OpenAI
// instead.
const (
	signInMethod      = "api-key"
	openAIKeyVariable = "OPENAI_API_KEY"
)

// Codex's home: the variable that moves it, the container user's home the
// harness's own home sits in, and the skills folder in a home.
const (
	homeVariable      = "CODEX_HOME"
	containerUserHome = "/root"
	skillsDir         = "skills"
)

// statePrefix starts the names of a harness's home, persistent device, and
// host folder, which end with the vendor's ID.
const statePrefix = "withcodex-"
