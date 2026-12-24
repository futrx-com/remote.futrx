package applications

import "encoding/json"

// AgentTurnProfile describes one stored turn, independent of transcript paging.
// Timestamps are Unix milliseconds. Status describes execution, never task quality.
type AgentTurnProfile struct {
	Performance     AgentPerformance `json:"performance"`
	Inferences      []AgentInference `json:"inferences,omitempty"`
	ChatID          string           `json:"chatId"`
	TurnID          string           `json:"turnId"`
	StartSeq        int64            `json:"startSeq"`
	EndSeq          int64            `json:"endSeq"`
	Provider        string           `json:"provider,omitempty"`
	AccountID       string           `json:"accountId,omitempty"`
	Model           string           `json:"model,omitempty"`
	ReportedModel   string           `json:"reportedModel,omitempty"`
	ReasoningEffort string           `json:"reasoningEffort,omitempty"`
	ServiceTier     string           `json:"serviceTier,omitempty"`
	Mode            string           `json:"mode,omitempty"`
	Status          string           `json:"status"`
	StartedAt       int64            `json:"startedAt,omitempty"`
	FirstTextAt     int64            `json:"firstTextAt,omitempty"`
	FinishedAt      int64            `json:"finishedAt,omitempty"`
	ToolCalls       int              `json:"toolCalls"`
	ToolErrors      int              `json:"toolErrors"`
	Usage           *AgentTurnUsage  `json:"usage,omitempty"`
}

// AgentPerformance records elapsed wall time and observed stream intervals.
// Only the provider can supply a literal model time to first token.
type AgentPerformance struct {
	ElapsedMs             int64    `json:"elapsedMs"`
	FirstDeltaAt          int64    `json:"firstDeltaAt,omitempty"`
	ToolMs                int64    `json:"toolMs"`
	ApprovalMs            int64    `json:"approvalMs"`
	InteractionMs         int64    `json:"interactionMs"`
	ReasoningStreamMs     int64    `json:"reasoningStreamMs"`
	OutputStreamMs        int64    `json:"outputStreamMs"`
	Retries               int      `json:"retries"`
	RetryWaitMs           int64    `json:"retryWaitMs"`
	OutputTokensPerSecond *float64 `json:"outputTokensPerSecond,omitempty"`
}

// AgentInference describes the change between consecutive provider observations.
// A single observation can cover several calls when the harness batches them.
type AgentInference struct {
	At               int64          `json:"at"`
	Model            string         `json:"model,omitempty"`
	Kind             string         `json:"kind"`
	Usage            AgentTurnUsage `json:"usage"`
	EstimatedCostUSD *float64       `json:"estimatedCostUsd,omitempty"`
}

// AgentTurnUsage is the latest reported snapshot. Reasoning tokens are
// informational and are not added to the four disjoint token buckets.
type AgentTurnUsage struct {
	TokensReported   bool     `json:"tokensReported"`
	Partial          bool     `json:"partial,omitempty"`
	FirstTokenMs     *int64   `json:"timeToFirstTokenMs,omitempty"`
	APIDurationMs    int64    `json:"apiDurationMs,omitempty"`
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

// GobEncode preserves explicit zero values in profile counters, timing
// and per-call costs across the default net/rpc transport.
func (p AgentTurnProfile) GobEncode() ([]byte, error) {
	return json.Marshal(p)
}

// GobDecode restores a profile received over net/rpc.
func (p *AgentTurnProfile) GobDecode(data []byte) error {
	return json.Unmarshal(data, p)
}
