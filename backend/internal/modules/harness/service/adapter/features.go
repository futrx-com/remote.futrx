package adapter

import "fmt"

// Features declares what the CLI supports, in four groups: its native
// sessions, what can happen during a turn, how it takes part in handoffs
// between harnesses, and what Remote layers on top. The platform and UI read
// these flags instead of guessing. Validate checks each flag that needs an
// optional interface against the adapter, and the Lifecycle rejects events
// for a turn feature the manifest does not claim.
type Features struct {
	Sessions SessionFeatures
	Turns    TurnFeatures
	Handoff  HandoffFeatures
	Platform PlatformFeatures
}

// SessionFeatures are the native session operations the CLI supports.
type SessionFeatures struct {
	// Resume continues a saved native session.
	Resume bool
	// Fork starts a new native session from a saved one. It needs Resume.
	Fork bool
	// ForkAtCheckpoint forks at a completed turn's Checkpoint instead of
	// the session's end. It needs Fork.
	ForkAtCheckpoint bool
	// BindsInstructions fixes the project instructions when a session is
	// created, so later changes need a new session.
	BindsInstructions bool
}

// TurnFeatures are what can happen during a turn.
type TurnFeatures struct {
	// PlanMode runs service.RunModePlan natively.
	PlanMode bool
	// ExecutionPolicies applies the user's approval and sandbox policies
	// from service.RunPreferences.
	ExecutionPolicies bool
	// Steering takes InputSteer while a turn is in progress.
	Steering bool
	// BackgroundJobs reports jobs that outlive their turn and may start
	// agent turns when they finish.
	BackgroundJobs bool
	// Interactions asks for approvals or answers during a turn.
	Interactions bool
}

// HandoffFeatures are how the CLI takes part when a chat moves between
// harnesses.
type HandoffFeatures struct {
	// NativeCompaction reads or compacts the CLI's own session for a
	// handoff; the adapter implements ContextExporter.
	NativeCompaction bool
	// NativeHistoryImport writes incoming history into an isolated native
	// session before the user's turn, instead of quoting it in the prompt.
	NativeHistoryImport bool
	// ProbeIncoming compacts incoming history on an isolated receiver to
	// check that it fits. It needs NativeCompaction.
	ProbeIncoming bool
}

// PlatformFeatures are what Remote layers on top of the CLI.
type PlatformFeatures struct {
	// ApplicationTools exposes the project's application tools to the CLI.
	ApplicationTools bool
	// AppOverrides replaces instructions and removes ambient tools.
	AppOverrides bool
	// CustomTools permits app-supplied functions in an overridden turn.
	CustomTools bool
	// Streaming is how a reply is revealed; empty means StreamTokens.
	Streaming StreamingStyle
	// Quota reads plan limits on demand; the adapter implements QuotaReader.
	Quota bool
	// LimitResets lists and uses the usage-limit resets saved up on a plan;
	// the adapter implements LimitResetter. It needs Quota.
	LimitResets bool
}

// StreamingStyle names how a reply is revealed while it streams, such as
// StreamBlocks.
type StreamingStyle string

// problems returns the flags f sets without the flag they need, and an
// unknown streaming style.
func (f Features) problems() []string {
	var problems []string
	if f.Sessions.Fork && !f.Sessions.Resume {
		problems = append(problems, "Sessions.Fork needs Sessions.Resume")
	}
	if f.Sessions.ForkAtCheckpoint && !f.Sessions.Fork {
		problems = append(problems, "Sessions.ForkAtCheckpoint needs Sessions.Fork")
	}
	if f.Handoff.ProbeIncoming && !f.Handoff.NativeCompaction {
		problems = append(problems, "Handoff.ProbeIncoming needs Handoff.NativeCompaction")
	}
	if f.Platform.LimitResets && !f.Platform.Quota {
		problems = append(problems, "Platform.LimitResets needs Platform.Quota")
	}
	if !f.Platform.Streaming.valid() {
		problems = append(problems, fmt.Sprintf("unknown Platform.Streaming %q", f.Platform.Streaming))
	}
	return problems
}

// valid reports whether s is empty, StreamTokens, or StreamBlocks.
func (s StreamingStyle) valid() bool {
	return s == "" || s == StreamTokens || s == StreamBlocks
}
