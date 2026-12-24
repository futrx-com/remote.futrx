package harness

import "time"

const (
	// DefaultApprovalPolicy asks only when an operation requires escalation.
	DefaultApprovalPolicy = "on-request"
	// DefaultSandboxPolicy permits writes within the active workspace.
	DefaultSandboxPolicy = "workspaceWrite"
)

// StagedContextDelivery writes history on an isolated receiver thread before
// submitting the user's turn. A failed import cannot mutate the old thread.
const StagedContextDelivery = "native_context_staged"

// SignInBodyLimit is the most of a sign-in request's JSON body the transport
// reads: an authorization code, an API key, or an account label.
const SignInBodyLimit = 1 << 16

// APIKeysFile is the file in the data directory that keeps each provider's
// API key (mode 0600).
const APIKeysFile = "agent-api-keys.json"

// AccountsFile is the file in the data directory that keeps each provider's
// saved accounts and their credentials (mode 0600).
const AccountsFile = "agent-accounts.json"

// AccountsFileVersion is the version of AccountsFile this build reads and
// writes.
const AccountsFileVersion = 1

// QuotaFile is the file in the data directory that keeps the last
// plan-limit reading of each provider account (mode 0600).
const QuotaFile = "agent-quota.json"

// QuotaHistoryDir is the folder in the data directory that keeps every
// changed plan-limit reading, one JSONL file per UTC month (mode 0600).
const QuotaHistoryDir = "agent-quota-history"

// QuotaHistoryLineMax bounds one line read from the history, so a corrupt
// file cannot exhaust memory.
const QuotaHistoryLineMax = 1 << 16

// How long each kind of capability catalog is kept before it is read again,
// and the limits on reaching a provider's CLI outside a run.
const (
	// CapabilityCacheTTL keeps a fully live, warning-free catalog.
	CapabilityCacheTTL = 24 * time.Hour
	// DegradedCapabilityCacheTTL keeps a catalog read from a fallback, or one
	// with warnings, for less time than a healthy one.
	DegradedCapabilityCacheTTL = 2 * time.Hour
	// TransientCapabilityCacheTTL keeps, for only a moment, a catalog read
	// while a project's container was not running, such as during an update,
	// or by a probe that ran out of time.
	TransientCapabilityCacheTTL = 30 * time.Second
	// CredentialSyncTimeout bounds the best-effort copy of refreshed provider
	// credentials from a project container back to the host after a run.
	CredentialSyncTimeout = 30 * time.Second
	// HostCLIVersionTimeout bounds each version probe of a CLI installed on
	// the host.
	HostCLIVersionTimeout = 15 * time.Second
)

// OptionsDirectory contains one non-secret JSON document per harness.
const OptionsDirectory = "harness-options"
