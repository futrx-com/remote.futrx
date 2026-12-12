package withclaude

import "time"

// family identifies the harnesses that run Claude Code against another
// vendor's models, familyLabel names their CLI, and shortLabel follows the
// vendor in each harness's label, as in "MiniMax (Claude)".
const (
	family      = "withclaude"
	familyLabel = "Claude Code"
	shortLabel  = "Claude"
)

// The variables that point Claude Code at a vendor: its endpoint and the
// key, sent as a bearer token.
const (
	baseURLVariable = "ANTHROPIC_BASE_URL"
	tokenVariable   = "ANTHROPIC_AUTH_TOKEN"
)

// The variables that choose Claude Code's models: the main model, the
// models its opus, sonnet, and haiku aliases stand for, the older name of
// the haiku one, the subagents' model, and the main model's context window,
// which Claude Code cannot know for another vendor's model.
const (
	modelVariable          = "ANTHROPIC_MODEL"
	opusModelVariable      = "ANTHROPIC_DEFAULT_OPUS_MODEL"
	sonnetModelVariable    = "ANTHROPIC_DEFAULT_SONNET_MODEL"
	haikuModelVariable     = "ANTHROPIC_DEFAULT_HAIKU_MODEL"
	smallFastModelVariable = "ANTHROPIC_SMALL_FAST_MODEL"
	subagentModelVariable  = "CLAUDE_CODE_SUBAGENT_MODEL"
	contextWindowVariable  = "CLAUDE_CODE_MAX_CONTEXT_TOKENS"
)

// nonessentialTrafficEnv keeps Claude Code from calling Anthropic for
// telemetry, error reports, and updates: a vendor's key is not Anthropic's.
const nonessentialTrafficEnv = "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"

// The sign-in: one api-key method, signInMethod, whose key reaches runs in
// tokenVariable.
const signInMethod = "api-key"

// Claude Code's home: the variable that moves it, the container user's
// home the harness's own home sits in, the skills folder in a home, and
// the project's skills folder in the workspace.
const (
	homeVariable       = "CLAUDE_CONFIG_DIR"
	containerUserHome  = "/root"
	skillsDir          = "skills"
	workspaceSkillsDir = ".claude/" + skillsDir
)

// statePrefix starts the names of a harness's home, persistent device, and
// host folder, which end with the vendor's ID.
const statePrefix = "withclaude-"

// A key check is one request to the vendor, given keyCheckTimeout, whose
// reply is read up to maxKeyCheckBytes.
const (
	keyCheckTimeout  = 10 * time.Second
	maxKeyCheckBytes = 64 << 10
)

// A MessagesCheck posts to messagesPath under the vendor's endpoint, with
// the Anthropic API version Claude Code sends in anthropicVersionHeader.
const (
	messagesPath           = "/v1/messages"
	anthropicVersionHeader = "anthropic-version"
	anthropicVersion       = "2023-06-01"
)
