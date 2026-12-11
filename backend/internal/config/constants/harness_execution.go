// Package constants holds configuration values shared by the harness
// integrations and services that have not moved into a feature yet.
package constants

const (
	// DefaultHarnessApprovalPolicy asks only when an operation requires escalation.
	DefaultHarnessApprovalPolicy = "on-request"
	// DefaultHarnessSandboxPolicy permits writes within the active workspace.
	DefaultHarnessSandboxPolicy = "workspaceWrite"
)
