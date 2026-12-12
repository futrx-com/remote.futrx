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

// The family's persistent folder, which every vendor's harness declares
// alike so it is mounted once: its device, its host folder, and its path
// in the container, under which each vendor's home is a folder named after
// the vendor. Adding a vendor adds no mount.
const (
	stateDevice        = "withcodex-home"
	stateHostDirectory = "withcodex"
	stateDir           = ".withcodex"
)
