package service

import (
	"context"
	"encoding/json"

	harness "github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// ProviderID is the stable identifier of a harness provider, such as
// ProviderClaude or ProviderCodex; see harness.ProviderID.
type ProviderID = harness.ProviderID

// EventType names the kind of a normalized harness Event, such as
// EventRunStarted or EventAssistantTextDelta.
type EventType string

// ItemKind classifies the conversation item an Event belongs to: a message,
// reasoning, a tool call, or a system item.
type ItemKind string

// ReasoningEffort is a provider-specific reasoning-effort value chosen by the
// user. Empty means the provider's default.
type ReasoningEffort string

// ServiceTier is a provider-specific service-tier (speed) value chosen by the
// user. Empty means the provider's default.
type ServiceTier string

// RunMode selects how a provider runs a turn: RunModeDefault for its normal
// agent behavior or RunModePlan for its native planning mode.
type RunMode string

// RunPreferences contains provider-neutral launch preferences. Each provider
// adapter decides which preferences to forward and how to translate them.
type RunPreferences struct {
	ReasoningEffort ReasoningEffort
	ServiceTier     ServiceTier
	ApprovalPolicy  string
	SandboxPolicy   string
}

// InteractionResponse is an explicit client answer to a server-initiated
// provider request. ID is a stable JSON representation of the upstream
// JSON-RPC request ID, so string and numeric IDs remain distinct and the
// provider can answer the exact pending request.
type InteractionResponse struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

// NativeEnvelope is a provider's own protocol data; see
// harness.NativeEnvelope.
type NativeEnvelope = harness.NativeEnvelope

// ContextOperation is empty for normal prompts.
type ContextOperation string

// RunRequest is provider-neutral. Provider adapters translate it into the
// concrete CLI flags and runtime setup required by Claude Code, Codex, etc.
type RunRequest struct {
	// Overrides starts a fresh, app-configured turn without ambient tools.
	Overrides        *api.AgentOverrides
	ContextOperation ContextOperation
	// HistoryPrefix is quoted historical context for native import before the
	// current prompt. A compact-only run can import it into an isolated thread.
	HistoryPrefix string
	// RestoreCompactedSession reopens an archived receiver trial for the real turn.
	// ResumeID is the isolated thread whose native compaction succeeded.
	RestoreCompactedSession bool
	// TrackInputAcceptance asks the adapter for evidence the native run consumed input.
	TrackInputAcceptance bool
	// RequireAccountHome permits a resume only inside the selected account's isolated CLI home.
	RequireAccountHome bool
	Provider           ProviderID
	// AccountID selects a saved provider account for this run. An empty value
	// keeps the provider's current active account for backwards compatibility.
	AccountID      string
	ConversationID string
	Prompt         string
	Cwd            string
	Model          string
	Mode           RunMode
	ResumeID       string
	ProjectID      string
	Fork           bool
	// NativeCheckpoint is an adapter-owned exact history cursor. With Fork it
	// constrains the new native session to this boundary before accepting input.
	NativeCheckpoint string
	// NativeConversationID identifies the chat whose account-scoped native home
	// owns this session. A fork keeps that home while receiving a new session ID.
	NativeConversationID string
	Preferences          RunPreferences
	// RuntimeEnv carries short-lived, backend-issued capabilities into a run.
	// Provider adapters must not persist these values in project configuration.
	RuntimeEnv map[string]string
	// SecretEnv carries the variables of the project's protected secrets for
	// this run. They follow the rules of plain project secrets: a variable the
	// CLI signs in with stays the adapter's.
	SecretEnv map[string]string
	// InteractionResponses carries UI answers back to server-initiated
	// requests while the provider turn remains active.
	InteractionResponses <-chan InteractionResponse
	// Instructions contains the two layers of project guidance for this run.
	Instructions ProjectInstructions
	// Skills are the skills the user selected for this run, by the name the
	// CLI invokes them by. The harness invokes them its CLI's way.
	Skills []string
}

// Event is the normalized backend event shape emitted by headless harness
// providers. Transport-specific chat events are derived from this at the edge.
type Event struct {
	// ParentToolUseID identifies the delegation that invoked a tool.
	ParentToolUseID string `json:"parentToolUseId,omitempty"`
	// AgentID ties a delegation result to the harness's background task.
	AgentID        string          `json:"agentId,omitempty"`
	T              int64           `json:"t"`
	Type           EventType       `json:"type"`
	Provider       ProviderID      `json:"provider,omitempty"`
	ConversationID string          `json:"conversationId,omitempty"`
	RunID          string          `json:"runId,omitempty"`
	SessionID      string          `json:"sessionId,omitempty"`
	MessageID      string          `json:"messageId,omitempty"`
	ItemID         string          `json:"itemId,omitempty"`
	ItemKind       ItemKind        `json:"itemKind,omitempty"`
	Role           string          `json:"role,omitempty"`
	Text           string          `json:"text,omitempty"`
	Message        string          `json:"message,omitempty"`
	Subtype        string          `json:"subtype,omitempty"`
	Model          string          `json:"model,omitempty"`
	ToolName       string          `json:"toolName,omitempty"`
	Input          json.RawMessage `json:"input,omitempty"`
	Output         string          `json:"output,omitempty"`
	IsError        bool            `json:"isError,omitempty"`
	Data           json.RawMessage `json:"data,omitempty"`
	Usage          json.RawMessage `json:"usage,omitempty"`
	Raw            json.RawMessage `json:"raw,omitempty"`
	Native         *NativeEnvelope `json:"native,omitempty"`
	InteractionID  string          `json:"interactionId,omitempty"`
	Status         string          `json:"status,omitempty"`

	// AccountID is the saved provider account a run used. Provider adapters
	// set it on every event of a saved-account run and leave it empty when
	// the run used the provider's host login.
	AccountID string `json:"accountId,omitempty"`

	// Quota is set only on EventQuotaUpdated. It describes the plan of the
	// provider account named by Provider and AccountID.
	Quota *Quota `json:"quota,omitempty"`

	// NotificationSummary is an internal completion hint, never provider input.
	NotificationSummary string `json:"-"`
	// ContextTokens is the size of the latest main-thread inference, including
	// cached input and generated output. It excludes cumulative billing totals.
	ContextTokens int64 `json:"-"`
	// NativeCheckpoint is reported only with successful completion. Its format
	// belongs to the provider and must support exact native branching.
	NativeCheckpoint string `json:"-"`
}

// CapabilityProvider is the part of a harness provider that identifies it and
// reports its capability catalog (models, controls, modes, auth) for the
// execution target named in a CapabilityRequest.
type CapabilityProvider interface {
	ID() ProviderID
	Capabilities(ctx context.Context, req CapabilityRequest) (Capabilities, error)
}

// Provider is a harness integration that, beyond capability discovery, runs
// one turn for a RunRequest. Run blocks until the turn ends, reporting
// progress by calling emit with normalized Events.
type Provider interface {
	CapabilityProvider
	Run(ctx context.Context, req RunRequest, emit func(Event)) error
}

// ExportsContext reports whether the request is a context operation (reading
// or compacting native context) rather than a normal prompt.
func (r RunRequest) ExportsContext() bool { return r.ContextOperation != "" }
