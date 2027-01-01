package claude

import "time"

// binary is the Claude Code CLI's command.
const binary = "claude"

// DisableAutoUpdater keeps Claude Code on Remote's pin across subscription and vendor runs.
const DisableAutoUpdater = "DISABLE_AUTOUPDATER=1"

// homeDir is where Claude Code keeps its state, relative to the user's
// home, and homeVariable is the variable that moves it. containerHome is
// that home inside a project container.
const (
	homeDir       = ".claude"
	homeVariable  = "CLAUDE_CONFIG_DIR"
	containerHome = "/root/.claude"
)

// The login's files: credentialsFile, in the home, holds the OAuth tokens,
// and globalConfigFile holds the account's profile (oauthAccount). The CLI
// keeps globalConfigFile beside its default home, and inside the home once
// CLAUDE_CONFIG_DIR moves it. legacyCredentialsFile is where older CLIs
// kept the tokens.
const (
	credentialsFile       = ".credentials.json"
	globalConfigFile      = ".claude.json"
	legacyCredentialsFile = "credentials.json"
)

// The JSON keys of one account's login: its OAuth tokens and organization
// in credentialsFile, and its profile in globalConfigFile.
const (
	oauthKey        = "claudeAiOauth"
	organizationKey = "organizationUuid"
	profileKey      = "oauthAccount"
)

// signInMethod names the Claude subscription sign-in, the only one Remote
// offers, signInLabel shows it, and signInInstructions tell the user how
// it works.
const (
	signInMethod       = "subscription"
	signInLabel        = "Claude subscription"
	signInInstructions = "Starts `claude auth login --claudeai` on the host. Sign in with your Anthropic subscription; credentials are shared with project containers."
)

// loginURLPattern matches the sign-in link `claude auth login` prints. The
// CLI prints it as an OSC 8 terminal hyperlink, so the match stops at the
// ESC and BEL bytes around it; otherwise they end up in the OAuth state.
const loginURLPattern = `https://(?:claude\.ai|claude\.com/cai)/oauth/authorize\?[^[:space:][:cntrl:]]+`

// fullSignInLinkEnv makes newer CLIs print the full authorization URL that
// loginURLPattern matches instead of the short claude.ai link.
const fullSignInLinkEnv = "CLAUDE_CODE_FULL_SIGN_IN_LINK=1"

// The sign-in's timing: the link must appear within loginReadyTimeout, and
// the whole login ends after loginTimeout.
const (
	loginReadyTimeout = 15 * time.Second
	loginTimeout      = 10 * time.Minute
)

// skillsDir is Claude Code's skills folder, in its home and in a project's
// .claude folder, and syncedSkillsDir, in its home, holds the account's
// skills synced from claude.ai, which Claude Code keeps wherever the login
// runs.
const (
	skillsDir       = "skills"
	syncedSkillsDir = "skills/synced"
)

// alsoUseSkills introduces the skills after the first: `claude -p` runs only
// the slash command that starts the message, and a skill named later lets
// Claude load it itself.
const alsoUseSkills = "Also use these skills:"

// sandboxEnv lets `claude --dangerously-skip-permissions` run as root. The
// box is single-user and Remote approves every tool.
const sandboxEnv = "IS_SANDBOX=1"

// How a run passes its auto compaction rules to Claude Code:
// disableAutoCompactEnv turns its own compaction off, leaving a manual
// /compact (as a handoff export runs) working, and
// autoCompactPercentVariable sets the share of the context window, 1-100,
// at which it compacts.
const (
	disableAutoCompactEnv      = "DISABLE_AUTO_COMPACT=1"
	autoCompactPercentVariable = "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE"
)

// fastServiceTier is the service tier that turns on Claude's Fast mode, and
// fastModeSettings the settings that do it.
const (
	fastServiceTier  = "fast"
	fastModeSettings = `{"fastMode":true}`
)

// ultracodeEffort is Claude Code's session setting layered on xhigh effort.
const ultracodeEffort = "ultracode"

// modelResolutionWorkers bounds the /model probes resolving selections at
// once.
const modelResolutionWorkers = 4

// instructionsFile is the temporary file that carries project instructions
// too large for one argument, or holding a NUL byte, and
// maxInlineInstructionsBytes is the most that travels as an argument.
const (
	instructionsFile           = "instructions.md"
	maxInlineInstructionsBytes = 120 << 10
)

// usageRequestID names the one control request a plan-usage read sends.
const usageRequestID = "remote-plan-usage"

// compactCommand is what a compaction sends the forked session, and
// receiptFile is where its PostCompact hook records the summary.
const (
	compactCommand = "/compact\n"
	receiptFile    = "post-compact.json"
)

// forkCleanupTimeout bounds deleting a compaction's fork after the export.
const forkCleanupTimeout = 3 * time.Second

// inputAcceptedStatus marks the input-acceptance event an assistant message
// produces.
const inputAcceptedStatus = "claude_assistant_message"

// What Claude Code says when it fails: the error codes on an assistant
// message, and the messages of a missing resumed session, a missing or
// unsupported fork checkpoint, a missing login, and a compaction error.
const (
	promptTooLongError      = "prompt_too_long"
	authenticationError     = "authentication_failed"
	rateLimitError          = "rate_limit"
	promptTooLongMessage    = "Prompt is too long"
	missingSessionPrefix    = "No conversation found with session ID: "
	missingCheckpointPrefix = "No message found with message.uuid of: "
	unsupportedCheckpoint   = "unknown option '--resume-session-at"
	notSignedInPrefix       = "Not logged in"
	compactionErrorPrefix   = "Error during compaction:"
	compactFailed           = "failed"
	genericFailureMessage   = "Claude returned an error"
)

// Where a Claude plan's limit resets are used.
const (
	limitResetNote  = "Use limit resets on claude.ai, signed in with this account."
	limitResetURL   = "https://claude.ai/settings/usage"
	limitResetLabel = "Check for resets"
)

// claudeAIAuthMethod is how `claude auth status` names a subscription login.
const claudeAIAuthMethod = "claude.ai"

// The context windows Anthropic publishes for Claude models, which
// publishedContextWindow chooses between.
const (
	longContextWindow     = 1_000_000
	standardContextWindow = 200_000
)

const (
	optionFallbackModel  = "claude.fallback_model"
	backgroundWaitSuffix = ".background_wait_ms"
)
