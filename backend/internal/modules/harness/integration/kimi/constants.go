package kimi

import "time"

// binary is the Kimi Code CLI's command.
const binary = "kimi"

// homeDir is where Kimi Code keeps its login, config, and sessions,
// relative to the user's home, and homeVariable is the variable that moves
// it.
const (
	homeDir      = ".kimi-code"
	homeVariable = "KIMI_CODE_HOME"
)

// containerHome is the Kimi Code home inside a project container.
const containerHome = "/root/.kimi-code"

// credentialsDir is the folder, relative to the home, where Kimi Code keeps
// its OAuth login as an unknown set of files.
const credentialsDir = "credentials"

// globalLoginFile is Kimi's region key for globalOAuthHost and globalBaseURL.
// A stale file for another region must not mask expiry in the active one.
const globalLoginFile = credentialsDir + "/kimi-code-env-0e4f99c69cc27850.json"

// skillsDir is Kimi Code's skills folder in its home and in a project's
// .kimi-code folder.
const skillsDir = "skills"

// useSkills introduces the skills a run invokes. Kimi activates every
// /skill:<name> that follows whitespace, anywhere in the prompt, also in
// print mode.
const useSkills = "Use these skills:"

// configFile is Kimi Code's configuration, relative to the home, where
// `kimi login` records the provider it signed in to and its models. Without
// it Kimi cannot use the login: a run stops with "No model configured", or
// "Model … is not configured in config.toml" when a model is picked.
const configFile = "config.toml"

// signInMethod names the Kimi Code subscription sign-in, the only one Remote
// offers, and signInInstructions tell the user how it works.
const (
	signInMethod       = "subscription"
	signInInstructions = "Starts `kimi login` on the host. Sign in on kimi.ai with your Kimi Code subscription using the displayed device code."
)

// globalOAuthHost and globalBaseURL put every Kimi command in Kimi's global
// region: sign-in on kimi.ai and the API at api.kimi.ai. Without them Kimi
// falls back to its mainland-China region (kimi.com, which asks for a Chinese
// phone number), because a server's time zone and locale give it no other
// signal, and a project container has no config.toml or region marker to say
// otherwise. These variables come first in Kimi's own region order.
const (
	globalOAuthHost = "KIMI_CODE_OAUTH_HOST=https://auth.kimi.ai"
	globalBaseURL   = "KIMI_CODE_BASE_URL=https://api.kimi.ai/coding/v1"
)

// loginURLPattern and loginCodePattern match the link and the device code
// `kimi login` prints, such as
// https://www.kimi.ai/code/authorize_device?user_code=T906-Q0QV (or
// www.kimi.com for the mainland region).
const (
	loginURLPattern  = `https://www\.kimi\.(?:ai|com)/code/authorize_device\S*`
	loginCodePattern = `[A-Z0-9]{4}-[A-Z0-9]{4,6}`
)

// The device login's timing: the link and code must appear within
// loginReadyTimeout, the login ends after loginTimeout, and its code is
// shown as valid for loginCodeTTL (Kimi's own expires after 30 minutes).
const (
	loginReadyTimeout = 8 * time.Second
	loginTimeout      = 30 * time.Minute
	loginCodeTTL      = 29 * time.Minute
)

// projectAgentPath is the Kimi agent file carrying Remote's platform
// instructions in a project container, and projectAgentHashPath its
// content hash.
const (
	projectAgentPath     = containerHome + "/agents/remote-project.md"
	projectAgentHashPath = containerHome + "/agents/.remote-project.sha256"
)

// projectAgentHeader starts the project agent: its front matter, then
// Kimi's own base prompt. A custom SYSTEM.md can omit Kimi's workspace
// section, so projectAgentWorkspace ends it with Kimi's native variable
// after Remote's defaults, keeping the workspace text literal and last.
const (
	projectAgentHeader    = "---\nname: remote-project\ndescription: Remote project agent\n---\n\n${base_prompt}\n\n"
	projectAgentWorkspace = "\n\n# Project instruction files\n\n${agents_md}\n"
)

// largePromptBytes is the prompt size from which a run hands the prompt to
// Kimi on stdin, well before Linux's single-argument limit.
const largePromptBytes = 120 << 10

// printLauncher is the sh script a run with a large prompt starts: it finds
// the kimi entry point and runs it with Node, loading printModule first.
const printLauncher = `entry=$(command -v "$0") || exit 1
module=$1
shift
exec node --input-type=module -e "$module" "$entry" "$@"`

// printModule puts the prompt read from stdin back in Kimi's arguments as
// -p, since the pinned npm CLI reads its prompt only from process.argv,
// then starts Kimi.
const printModule = `import { readFileSync, realpathSync } from "node:fs";
import { pathToFileURL } from "node:url";
const entry = realpathSync(process.argv[1]);
process.argv = [process.execPath, entry, "-p", readFileSync(0, "utf8"), ...process.argv.slice(2)];
await import(pathToFileURL(entry).href);`

// inputAcceptedStatus marks the delivery evidence of a Kimi run: the
// assistant replied and Kimi named the session it saved.
const inputAcceptedStatus = "kimi_assistant_and_resume_hint"

// fallbackToolName names a tool call Kimi left unnamed.
const fallbackToolName = "KimiTool"

// autoModelLabel labels the model choice that leaves the model to Kimi.
const autoModelLabel = "Kimi default"

// maxModelBytes is the longest model alias passed to Kimi.
const maxModelBytes = 256

// The prefixes of Kimi's diagnostics on stderr that a failure is
// classified by. A plain error reads "error: failed to run prompt: ..."; one
// of Kimi's own errors reads "error: <title>", a blank line, "message:", and
// the message.
const (
	diagnosticPrefix        = "error: "
	promptFailurePrefix     = "error: failed to run prompt: "
	compactionFailurePrefix = "compaction.failed: "
	contextOverflowPrefix   = "APIContextOverflowError:"
	contextOverflowTitle    = "error: Context window overflow"
	missingSessionPrefix    = `Session "`
	missingSessionSuffix    = `" not found.`
	missingSessionTitle     = "error: Session not found"
	noModelPrefix           = "No model configured."
	loginRequiredTitle      = "error: Login required"
	providerAuthTitle       = "error: Provider authentication error"
	rateLimitTitle          = "error: Provider rate limit"
	kimiErrorMessageHeading = "message:"
)

// maxDiagnosticBytes is how much of Kimi's diagnostic a failure keeps.
const maxDiagnosticBytes = 500

// Kimi's error codes the platform handles; see codedFailure.
const (
	contextOverflowCode = "context.overflow"
	rateLimitCode       = "provider.rate_limit"
	authErrorCode       = "provider.auth_error"
)

// Reading why a turn failed from Kimi's session record. Kimi 2.10.0's print
// mode drops the error of a failed turn and prints only the reason
// unexplainedTurnFailure. `kimi session list --json` names the session's
// folder, and the main agent's wire record there ends the turn with a
// turn.ended record holding the error.
const (
	unexplainedTurnFailure = promptFailurePrefix + "Prompt turn ended with reason: failed"
	sessionListLimit       = "10"
	failedTurnReason       = "failed"
	sessionWireRecord      = "agents/main/wire.jsonl"
	turnEndedRecord        = "turn.ended"
)

// The JSON-RPC methods and request IDs of a context export over `kimi acp`.
const (
	acpInitialize = "initialize"
	acpFork       = "session/fork"
	acpPrompt     = "session/prompt"
	acpDelete     = "session/delete"
	acpUpdate     = "session/update"

	acpInitializeID = 1
	acpForkID       = 2
	acpPromptID     = 3
	acpDeleteID     = 4
)

// acpInvalidParams is the JSON-RPC code Kimi answers a fork of a missing
// session with, and acpLegacyMissingSession the value an older Kimi put in
// the error's data.
const (
	acpInvalidParams        = -32602
	acpLegacyMissingSession = "Session not found"
)

// The ACP messages a context export reads: the receipt of a manual
// compaction, and the notices Kimi sends when one completes or is
// cancelled.
const (
	acpMessageChunk           = "agent_message_chunk"
	compactionStartedReceipt  = "Context compaction started"
	compactionCompletedNotice = "Compaction completed."
	compactionCancelledNotice = "Compaction cancelled."
	compactCommand            = "/compact"
	acpEndTurn                = "end_turn"
)

// The records of a fork's main-agent journal that end a compaction.
const (
	journalCancel   = "full_compaction.cancel"
	journalApply    = "context.apply_compaction"
	journalComplete = "full_compaction.complete"
)

// acpExitTimeout is how long `kimi acp` gets to exit after its input
// closes, and acpCleanupTimeout bounds deleting the fork once the export
// ends, even after the request was cancelled.
const (
	acpExitTimeout    = 3 * time.Second
	acpCleanupTimeout = 10 * time.Second
)

// compactionPollInterval is how often an export reads the fork's journal
// while it waits for a compaction, and compactionSettleInterval how often
// once Kimi said the compaction ended, until the journal shows it.
const (
	compactionPollInterval   = 5 * time.Second
	compactionSettleInterval = 100 * time.Millisecond
)

// visAuthVariable carries the one-time token `kimi vis` checks,
// visSessionBucket is the sessions folder that holds the link to the fork in
// the view's private home, and visModelContextPath is the model view of a
// session's main agent.
const (
	visAuthVariable     = "VIS_AUTH_TOKEN"
	visSessionBucket    = "fork"
	visModelContextPath = "/context?agent=main&history=model"
)

// compactionSummarySource marks the compaction summary in Kimi's model view.
const compactionSummarySource = "compaction_summary"

// visAttempts is how many times an export starts `kimi vis` to read the
// model view, and visExitCheck how long it waits, after a failed read, to
// learn whether the view exited and why.
const (
	visAttempts  = 2
	visExitCheck = time.Second
)

const optionDefaultModel = "kimi.default_model"
