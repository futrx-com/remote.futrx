package codexharness

import "time"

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
