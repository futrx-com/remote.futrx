package applications

import (
	"encoding/json"
	"errors"
)

var (
	ErrAgentAccess         = errors.New("application agent access denied")
	ErrAgentBusy           = errors.New("agent execution is busy")
	ErrAgentTurnNotFound   = errors.New("application agent turn not found")
	ErrAgentRequestChanged = errors.New("agent request ID was reused with different input")
	ErrAgentUnavailable    = errors.New("application agent runtime unavailable")
)

// AgentTurns is a host-owned capability bound to one installed application.
// Backend code supplies the owner captured from Request.Caller. Remote derives
// that owner's current authority and fences project installations to their project.
type AgentTurns interface {
	Start(AgentTurnRequest) (AgentTurn, error)
	Read(AgentTurnQuery) (AgentTurn, error)
	Forget(requestID string) error
}

// AgentTurnRequest identifies one logical operation. Retrying identical input
// with the same RequestID returns the accepted turn. Context is application-
// owned data made available to that turn's scoped application tools.
// Project apps may omit ChatID to start a private conversation. Reuse the
// returned ChatID for follow-ups. A Remote chat ID seeds settings only.
type AgentTurnRequest struct {
	AgentSelection
	// ProjectID selects a project for a global app starting a new conversation.
	ProjectID  string          `json:"projectId,omitempty"`
	RequestID  string          `json:"requestId"`
	ChatID     string          `json:"chatId"`
	OwnerEmail string          `json:"ownerEmail"`
	Prompt     string          `json:"prompt"`
	Context    json.RawMessage `json:"context,omitempty"`
}

type AgentTurnQuery struct {
	RequestID string `json:"requestId"`
	BeforeSeq int64  `json:"beforeSeq,omitempty"`
	Limit     int    `json:"limit,omitempty"`
}

// AgentTurn reports execution state and a page of the existing chat transcript.
// Status is running, succeeded, failed, or interrupted. Interrupted work may be
// started again with the same request ID after a host restart (at least once).
type AgentTurn struct {
	RequestID  string            `json:"requestId"`
	ChatID     string            `json:"chatId"`
	TurnID     string            `json:"turnId,omitempty"`
	Status     string            `json:"status"`
	Output     string            `json:"output,omitempty"`
	Error      string            `json:"error,omitempty"`
	Events     []json.RawMessage `json:"events,omitempty"`
	NextBefore int64             `json:"nextBefore,omitempty"`
	HasMore    bool              `json:"hasMore,omitempty"`
}

// AgentContext is stamped by Remote on capability-authenticated application
// calls. Applications own the interpretation of Context and Background.
type AgentContext struct {
	ChatID     string          `json:"chatId"`
	Background bool            `json:"background,omitempty"`
	RequestID  string          `json:"requestId,omitempty"`
	Context    json.RawMessage `json:"context,omitempty"`
}

// AgentSelection overrides the saved chat settings for a single turn.
type AgentSelection struct {
	Harness         string `json:"harness,omitempty"`
	Model           string `json:"model,omitempty"`
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
	AccountID       string `json:"accountId,omitempty"`
}

// AgentCatalog is an optional extension of AgentTurns for discovery.
type AgentCatalog interface {
	Catalog(chatID, ownerEmail string) ([]AgentHarness, error)
}

// AgentHarness lists the caller's choices for one CLI.
type AgentHarness struct {
	Harness  string         `json:"harness"`
	Label    string         `json:"label"`
	Models   []AgentModel   `json:"models"`
	Accounts []AgentAccount `json:"accounts"`
}

// AgentModel lists the reasoning settings supported by one model.
type AgentModel struct {
	ID                     string   `json:"id"`
	Label                  string   `json:"label"`
	ReasoningEfforts       []string `json:"reasoningEfforts"`
	DefaultReasoningEffort string   `json:"defaultReasoningEffort,omitempty"`
}

// AgentAccount identifies a permitted login without credentials.
type AgentAccount struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}
