package service

import (
	"encoding/json"
	"math"
	"strings"
	"time"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage"
)

// RunEvent is what the prompt service hands over when an agent run ends. It
// carries the raw provider usage blob so the ledger, not the prompt service,
// owns the token/cost vocabulary.
type RunEvent struct {
	At                   int64
	ChatID               string
	ProjectID            string
	RunID                string
	ParentRunID          string
	Kind                 string
	Status               string
	AccountID            string
	ReasoningEffort      string
	ServiceTier          string
	UserEmail            string
	ApplicationID        string
	ApplicationRequestID string
	Provider             string
	Model                string
	Usage                json.RawMessage
	Scheduled            bool
	legacySeq            int64
}

// RecordQuery pages the raw ledger, newest first.
type RecordQuery struct {
	RunIDs       []string
	USDPerCredit *float64
	From         int64
	To           int64
	ProjectID    string
	ChatID       string
	Limit        int
	Cursor       string
}

// RecordPage is one page of raw records, newest first.
type RecordPage struct {
	Records    []usage.Record `json:"records"`
	NextCursor string         `json:"nextCursor,omitempty"`
}

// runSelection matches each run or any of its separately accounted work once.
func runSelection(ids []string) func(usage.Record) bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			set[id] = true
		}
	}
	return func(r usage.Record) bool { return len(set) == 0 || set[r.RunID] || set[r.ParentRunID] }
}

// withSubscription allocates an explicitly supplied credit plan price.
// This is a query-time estimate, separate from the model's API price.
func withSubscription(r usage.Record, rate *float64) usage.Record {
	if rate != nil && r.CreditsUsed != nil {
		value := *rate * *r.CreditsUsed
		if !math.IsInf(value, 0) && !math.IsNaN(value) {
			r.EstimatedSubscriptionUSD = &value
		}
	}
	return r
}

// dayKey renders a UTC millisecond timestamp as the ISO date used for
// per-day buckets.
func dayKey(at int64) string {
	return time.UnixMilli(at).UTC().Format("2006-01-02")
}

// matchesFilter reports whether a record belongs to the requested project
// and chat; an empty filter matches everything.
func matchesFilter(record usage.Record, projectID, chatID string) bool {
	if projectID != "" && record.ProjectID != projectID {
		return false
	}
	if chatID != "" && record.ChatID != chatID {
		return false
	}
	return true
}

// record applies the same model selection, attribution, coverage and price
// rules to a live attempt and its replay.
func (e RunEvent) record(parsed harnessservice.Usage, slug string, prices usage.PriceTable) usage.Record {
	if e.Kind == "" {
		e.Kind = "prompt"
	}
	if e.Status == "" && e.Kind == "prompt" {
		e.Status = "succeeded"
	}
	if model := strings.TrimSpace(parsed.Model); model != "" {
		e.Model = model
	}
	r := usage.Record{
		At: e.At, ChatID: strings.TrimSpace(e.ChatID), RunID: strings.TrimSpace(e.RunID),
		ParentRunID: e.ParentRunID, Kind: e.Kind, Status: e.Status,
		ProjectID: strings.TrimSpace(e.ProjectID), ProjectSlug: slug,
		UserEmail:     strings.ToLower(strings.TrimSpace(e.UserEmail)),
		ApplicationID: e.ApplicationID, ApplicationRequestID: e.ApplicationRequestID,
		Scheduled: e.Scheduled && e.ApplicationID == "",
		AccountID: e.AccountID, ReasoningEffort: e.ReasoningEffort, ServiceTier: e.ServiceTier,
		Provider: strings.TrimSpace(e.Provider), Model: strings.TrimSpace(e.Model),
		InputTokens: parsed.InputTokens, OutputTokens: parsed.OutputTokens,
		CacheReadTokens: parsed.CacheReadTokens, CacheWriteTokens: parsed.CacheWriteTokens,
		ReasoningTokens: parsed.ReasoningTokens, CreditsUsed: parsed.CreditsUsed,
		DurationMs: parsed.DurationMs, Turns: parsed.Turns, CostUSD: parsed.CostUSD,
		TokensReported: parsed.HasTokens(), Partial: parsed.Partial || e.Status == "failed" || e.Status == "interrupted",
	}
	if r.CostUSD == nil {
		if price, ok := prices.Estimate(r.Model, r.InputTokens, r.OutputTokens, r.CacheReadTokens, r.CacheWriteTokens); ok {
			r.CostUSD, r.Estimated = &price, true
		}
	}
	return r
}
