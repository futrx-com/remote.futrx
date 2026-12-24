package service

import (
	"sort"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/usage"
)

// Summary is the response of the summary endpoint: overall totals, one
// bucket per group, and the per-day series the chart draws.
type Summary struct {
	From     int64      `json:"from"`
	To       int64      `json:"to"`
	GroupBy  GroupBy    `json:"groupBy"`
	Totals   Totals     `json:"totals"`
	Projects int        `json:"projects"`
	Groups   []Group    `json:"groups"`
	Daily    []DayPoint `json:"daily"`
}

// Query selects the records an aggregation reads.
type Query struct {
	RunIDs       []string
	USDPerCredit *float64
	From         int64
	To           int64
	GroupBy      GroupBy
	ProjectID    string
	ChatID       string
}

// GroupBy names the dimension a summary is bucketed by.
type GroupBy string

// Totals is the aggregate of a set of records.
type Totals struct {
	ReasoningTokens          int64    `json:"reasoningTokens"`
	CreditsUsed              *float64 `json:"creditsUsed,omitempty"`
	EstimatedSubscriptionUSD *float64 `json:"estimatedSubscriptionUsd,omitempty"`
	MissingCreditRuns        int64    `json:"missingCreditRuns"`
	MissingTokenRuns         int64    `json:"missingTokenRuns"`
	PartialRuns              int64    `json:"partialRuns"`
	FailedRuns               int64    `json:"failedRuns"`
	InterruptedRuns          int64    `json:"interruptedRuns"`
	InputTokens              int64    `json:"inputTokens"`
	OutputTokens             int64    `json:"outputTokens"`
	CacheReadTokens          int64    `json:"cacheReadTokens"`
	CacheWriteTokens         int64    `json:"cacheWriteTokens"`
	TotalTokens              int64    `json:"totalTokens"`
	// CostUSD sums every record whose cost is known, exact or estimated.
	CostUSD float64 `json:"costUsd"`
	// EstimatedCostUSD is the part of CostUSD that came from the price table.
	EstimatedCostUSD float64 `json:"estimatedCostUsd"`
	Runs             int64   `json:"runs"`
	// UnpricedRuns counts runs whose cost could not be determined at all.
	UnpricedRuns int64 `json:"unpricedRuns"`
}

// Group is one bucket of a summary. Totals is embedded, so its fields are
// promoted into the group object on the wire.
type Group struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Totals
}

// DayPoint is one bar of the per-day chart. Day is an ISO date in UTC.
type DayPoint struct {
	Day string `json:"day"`
	Totals
}

// normalizeGroupBy collapses unknown values onto the default project view.
func normalizeGroupBy(value string) GroupBy {
	group := GroupBy(strings.ToLower(strings.TrimSpace(value)))
	switch group {
	case usage.GroupByAccount, usage.GroupByEffort, usage.GroupByTier, usage.GroupByTurn,
		usage.GroupByStatus, usage.GroupByKind, usage.GroupByUser, usage.GroupByProvider,
		usage.GroupByModel, usage.GroupByDay, usage.GroupByChat:
		return group
	default:
		return usage.GroupByProject
	}
}

// add counts one record into the totals.
func (t *Totals) add(record usage.Record) {
	t.ReasoningTokens += record.ReasoningTokens
	if record.CreditsUsed != nil {
		if t.CreditsUsed == nil {
			t.CreditsUsed = new(float64)
		}
		*t.CreditsUsed += *record.CreditsUsed
	} else {
		t.MissingCreditRuns++
	}
	if record.EstimatedSubscriptionUSD != nil {
		if t.EstimatedSubscriptionUSD == nil {
			t.EstimatedSubscriptionUSD = new(float64)
		}
		*t.EstimatedSubscriptionUSD += *record.EstimatedSubscriptionUSD
	}
	if !record.TokensReported && record.TotalTokens() == 0 {
		t.MissingTokenRuns++
	}
	if record.Partial {
		t.PartialRuns++
	}
	switch record.Status {
	case "failed":
		t.FailedRuns++
	case "interrupted":
		t.InterruptedRuns++
	}
	t.InputTokens += record.InputTokens
	t.OutputTokens += record.OutputTokens
	t.CacheReadTokens += record.CacheReadTokens
	t.CacheWriteTokens += record.CacheWriteTokens
	t.TotalTokens += record.TotalTokens()
	t.Runs++
	if record.CostUSD == nil {
		t.UnpricedRuns++
		return
	}
	t.CostUSD += *record.CostUSD
	if record.Estimated {
		t.EstimatedCostUSD += *record.CostUSD
	}
}

// groupKey returns the bucket key and display label of a record for one
// grouping dimension.
func groupKey(record usage.Record, groupBy GroupBy) (string, string) {
	switch groupBy {
	case usage.GroupByAccount:
		key := record.Provider + "/" + record.AccountID
		if record.AccountID == "" {
			return key, record.Provider + " (host or unknown)"
		}
		return key, key
	case usage.GroupByTurn:
		if record.ParentRunID != "" {
			return record.ParentRunID, record.ParentRunID
		}
		return record.RunID, record.RunID
	case usage.GroupByEffort, usage.GroupByTier, usage.GroupByStatus, usage.GroupByKind:
		key := record.ReasoningEffort
		switch groupBy {
		case usage.GroupByTier:
			key = record.ServiceTier
		case usage.GroupByStatus:
			key = record.Status
		case usage.GroupByKind:
			key = record.Kind
		}
		if key == "" {
			return "", "Unknown"
		}
		return key, key
	case usage.GroupByUser:
		if record.UserEmail == "" {
			return "", "Unattributed"
		}
		return record.UserEmail, record.UserEmail
	case usage.GroupByProvider:
		if record.Provider == "" {
			return "", "Unknown provider"
		}
		return record.Provider, record.Provider
	case usage.GroupByModel:
		if record.Model == "" {
			return "", "Unknown model"
		}
		return record.Model, record.Model
	case usage.GroupByDay:
		day := dayKey(record.At)
		return day, day
	case usage.GroupByChat:
		return record.ChatID, record.ChatID
	default:
		if record.ProjectID == "" {
			return "", "No project"
		}
		label := record.ProjectSlug
		if label == "" {
			label = record.ProjectID
		}
		return record.ProjectID, label
	}
}

// sortedGroups orders the buckets by cost, then tokens, then key.
func sortedGroups(groups map[string]*Group) []Group {
	out := make([]Group, 0, len(groups))
	for _, group := range groups {
		out = append(out, *group)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CostUSD != out[j].CostUSD {
			return out[i].CostUSD > out[j].CostUSD
		}
		if out[i].TotalTokens != out[j].TotalTokens {
			return out[i].TotalTokens > out[j].TotalTokens
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// fillDays returns one point per UTC day in the window so the chart has a
// continuous x-axis even on days with no runs.
func fillDays(days map[string]*DayPoint, from, to int64) []DayPoint {
	const maxDays = 400
	start := time.UnixMilli(from).UTC().Truncate(24 * time.Hour)
	end := time.UnixMilli(to).UTC().Truncate(24 * time.Hour)
	out := make([]DayPoint, 0, len(days)+1)
	for day, count := start, 0; !day.After(end) && count < maxDays; day, count = day.AddDate(0, 0, 1), count+1 {
		key := day.Format("2006-01-02")
		if point, ok := days[key]; ok {
			out = append(out, *point)
			continue
		}
		out = append(out, DayPoint{Day: key})
	}
	return out
}

// normalizeWindow defaults an open range to the last 30 days and rejects an
// inverted one.
func normalizeWindow(from, to int64) (int64, int64, error) {
	if to <= 0 {
		to = time.Now().UnixMilli()
	}
	if from <= 0 {
		from = time.UnixMilli(to).UTC().AddDate(0, 0, -30).UnixMilli()
	}
	if from > to {
		return 0, 0, usage.ErrInvalidTime
	}
	return from, to, nil
}
