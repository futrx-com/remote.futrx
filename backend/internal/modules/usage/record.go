package usage

import "time"

// Record is one agent run, however it ended. Records are append-only; the
// file they live in is chosen by the UTC month of At.
type Record struct {
	At int64 `json:"at"`
	// Status is how the run ended. The counts of a failed or interrupted run
	// are what the provider had reported by then.
	Status      string `json:"status,omitempty"`
	ProjectID   string `json:"projectId,omitempty"`
	ProjectSlug string `json:"projectSlug,omitempty"`
	ChatID      string `json:"chatId"`
	RunID       string `json:"runId,omitempty"`
	// ParentRunID is the run that needed this one: a handoff's compaction
	// runs on the account and model the chat is leaving.
	ParentRunID          string `json:"parentRunId,omitempty"`
	UserEmail            string `json:"userEmail,omitempty"`
	ApplicationID        string `json:"applicationId,omitempty"`
	ApplicationRequestID string `json:"applicationRequestId,omitempty"`
	Provider             string `json:"provider"`
	Model                string `json:"model,omitempty"`
	AccountID            string `json:"accountId,omitempty"`

	// TokensReported says the provider sent token counts. Without it the zero
	// counts below are an unavailable measurement, not a zero one.
	TokensReported bool `json:"tokensReported"`
	// InputTokens is uncached input; all four token fields are disjoint.
	// Reasoning tokens are part of OutputTokens.
	InputTokens      int64 `json:"inputTokens"`
	OutputTokens     int64 `json:"outputTokens"`
	CacheReadTokens  int64 `json:"cacheReadTokens"`
	CacheWriteTokens int64 `json:"cacheWriteTokens"`

	// CostUSD is nil when the cost of the run is unknown: the provider did
	// not price it and no price-table entry matched its model.
	CostUSD *float64 `json:"costUsd,omitempty"`
	// Estimated marks a CostUSD that came from the price table rather than
	// from the provider.
	Estimated bool `json:"estimated,omitempty"`

	DurationMs int64 `json:"durationMs,omitempty"`
	Turns      int64 `json:"turns,omitempty"`
	// Scheduled is retained for legacy usage recorded by the retired core scheduler.
	Scheduled bool `json:"scheduled,omitempty"`
}

// MonthKey renders the YYYY-MM file suffix a record belongs to.
func MonthKey(at int64) string {
	return time.UnixMilli(at).UTC().Format("2006-01")
}

// TotalTokens is the billable token count across every bucket.
func (r Record) TotalTokens() int64 {
	return r.InputTokens + r.OutputTokens + r.CacheReadTokens + r.CacheWriteTokens
}
