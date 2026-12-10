package service

import (
	"encoding/json"
	"time"
)

// Record is one completed agent run. Records are append-only; the file they
// live in is chosen by the UTC month of At.
type Record struct {
	At                   int64  `json:"at"`
	ProjectID            string `json:"projectId,omitempty"`
	ProjectSlug          string `json:"projectSlug,omitempty"`
	ChatID               string `json:"chatId"`
	RunID                string `json:"runId,omitempty"`
	UserEmail            string `json:"userEmail,omitempty"`
	ApplicationID        string `json:"applicationId,omitempty"`
	ApplicationRequestID string `json:"applicationRequestId,omitempty"`
	Provider             string `json:"provider"`
	Model                string `json:"model,omitempty"`

	// InputTokens is uncached input; all four token fields are disjoint.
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

// RunEvent is what the prompt service hands over when an agent run ends. It
// carries the raw provider usage blob so the ledger, not the prompt service,
// owns the token/cost vocabulary.
type RunEvent struct {
	At                   int64
	ChatID               string
	ProjectID            string
	RunID                string
	UserEmail            string
	ApplicationID        string
	ApplicationRequestID string
	Provider             string
	Model                string
	Usage                json.RawMessage
	Scheduled            bool
}

// RecordQuery pages the raw ledger, newest first.
type RecordQuery struct {
	From      int64
	To        int64
	ProjectID string
	ChatID    string
	Limit     int
	Cursor    string
}

// RecordPage is one page of raw records, newest first.
type RecordPage struct {
	Records    []Record `json:"records"`
	NextCursor string   `json:"nextCursor,omitempty"`
}

// MonthKey renders the YYYY-MM file suffix a record belongs to.
func MonthKey(at int64) string {
	return time.UnixMilli(at).UTC().Format("2006-01")
}

// TotalTokens is the billable token count across every bucket.
func (r Record) TotalTokens() int64 {
	return r.InputTokens + r.OutputTokens + r.CacheReadTokens + r.CacheWriteTokens
}

// dayKey renders a UTC millisecond timestamp as the ISO date used for
// per-day buckets.
func dayKey(at int64) string {
	return time.UnixMilli(at).UTC().Format("2006-01-02")
}

// matchesFilter reports whether a record belongs to the requested project
// and chat; an empty filter matches everything.
func matchesFilter(record Record, projectID, chatID string) bool {
	if projectID != "" && record.ProjectID != projectID {
		return false
	}
	if chatID != "" && record.ChatID != chatID {
		return false
	}
	return true
}
