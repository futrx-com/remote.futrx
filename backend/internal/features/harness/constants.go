package harness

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
