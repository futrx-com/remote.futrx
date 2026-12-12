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
