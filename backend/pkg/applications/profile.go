package applications

import "encoding/json"

// AgentTurnProfile describes one stored turn, independent of transcript paging.
// Timestamps are Unix milliseconds. Status describes execution, never task quality.
type AgentTurnProfile struct {
	ChatID          string          `json:"chatId"`
	TurnID          string          `json:"turnId"`
	StartSeq        int64           `json:"startSeq"`
	EndSeq          int64           `json:"endSeq"`
	Provider        string          `json:"provider,omitempty"`
	AccountID       string          `json:"accountId,omitempty"`
	Model           string          `json:"model,omitempty"`
	ReportedModel   string          `json:"reportedModel,omitempty"`
	ReasoningEffort string          `json:"reasoningEffort,omitempty"`
	ServiceTier     string          `json:"serviceTier,omitempty"`
	Mode            string          `json:"mode,omitempty"`
	Status          string          `json:"status"`
	StartedAt       int64           `json:"startedAt,omitempty"`
	FirstTextAt     int64           `json:"firstTextAt,omitempty"`
	FinishedAt      int64           `json:"finishedAt,omitempty"`
	ToolCalls       int             `json:"toolCalls"`
	ToolErrors      int             `json:"toolErrors"`
	Usage           *AgentTurnUsage `json:"usage,omitempty"`
}

// AgentTurnUsage is the latest reported snapshot. Reasoning tokens are
// informational and are not added to the four disjoint token buckets.
type AgentTurnUsage struct {
	InputTokens      int64    `json:"inputTokens"`
	OutputTokens     int64    `json:"outputTokens"`
	CacheReadTokens  int64    `json:"cacheReadTokens"`
	CacheWriteTokens int64    `json:"cacheWriteTokens"`
	ReasoningTokens  int64    `json:"reasoningTokens,omitempty"`
	TotalTokens      int64    `json:"totalTokens"`
	CostUSD          *float64 `json:"costUsd,omitempty"`
	CreditsUsed      *float64 `json:"creditsUsed,omitempty"`
	DurationMs       int64    `json:"durationMs,omitempty"`
	Turns            int64    `json:"turns,omitempty"`
}

// GobEncode keeps an explicit zero distinguishable from an absent price or
// credit count. The default net/rpc encoding flattens pointers to zero.
func (u AgentTurnUsage) GobEncode() ([]byte, error) {
	return json.Marshal(u)
}

// GobDecode restores the nullable counters sent by GobEncode.
func (u *AgentTurnUsage) GobDecode(data []byte) error {
	return json.Unmarshal(data, u)
}
