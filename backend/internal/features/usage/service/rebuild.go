package service

import (
	"fmt"
	"strings"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/usage"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// RebuildResult reports what a ledger rebuild produced.
type RebuildResult struct {
	Chats           int      `json:"chats"`
	Records         int      `json:"records"`
	Months          []string `json:"months"`
	PreservedActors int      `json:"preservedActors"`
}

// recordFromChatEvent maps one persisted `complete` event onto a ledger
// record. Only completed runs are counted; a failed run bills nothing the
// platform can observe.
func recordFromChatEvent(
	chat chatservice.Meta,
	event chatservice.Event,
	slugs map[string]string,
	prices usage.PriceTable,
) (usage.Record, bool) {
	if event.Type != "complete" || event.T <= 0 {
		return usage.Record{}, false
	}
	provider := strings.TrimSpace(string(event.Provider))
	if provider == "" {
		provider = strings.TrimSpace(string(chatservice.NormalizeProvider(chat.Provider)))
	}
	parsed, hasUsage := harness.ParseUsage(event.Usage)
	// Before the normalized usage schema was versioned, Remote persisted
	// Codex's inclusive input_tokens beside cache_read_input_tokens. Convert
	// that legacy shape once during rebuild. This provider-specific branch is
	// migration code only; live adapters emit the provider-neutral contract.
	if provider == string(harness.ProviderCodex) && parsed.SchemaVersion < harness.UsageSchemaVersion {
		parsed = harness.NormalizeInclusiveInput(parsed)
	}
	model := strings.TrimSpace(parsed.Model)
	if model == "" {
		model = strings.TrimSpace(chat.Model)
	}

	record := usage.Record{
		At:                   event.T,
		ProjectID:            string(chat.ProjectID),
		ProjectSlug:          slugs[string(chat.ProjectID)],
		ChatID:               string(chat.ID),
		RunID:                fmt.Sprintf("%s-%d", chat.ID, event.Seq),
		UserEmail:            event.UserEmail,
		ApplicationID:        event.ApplicationID,
		ApplicationRequestID: event.ApplicationRequestID,
		Scheduled:            event.ApplicationID == "" && strings.TrimSpace(event.ScheduledTaskID) != "",
		Provider:             provider,
		Model:                model,
		InputTokens:          parsed.InputTokens,
		OutputTokens:         parsed.OutputTokens,
		CacheReadTokens:      parsed.CacheReadTokens,
		CacheWriteTokens:     parsed.CacheWriteTokens,
		DurationMs:           parsed.DurationMs,
		Turns:                parsed.Turns,
	}
	if event.TurnID != "" {
		record.RunID = event.TurnID
	}
	if !hasUsage && record.Provider == "" {
		return usage.Record{}, false
	}
	if parsed.CostUSD != nil {
		cost := *parsed.CostUSD
		record.CostUSD = &cost
	} else if estimate, ok := prices.Estimate(
		record.Model,
		record.InputTokens,
		record.OutputTokens,
		record.CacheReadTokens,
		record.CacheWriteTokens,
	); ok {
		record.CostUSD = &estimate
		record.Estimated = true
	}
	return record, true
}

// recordKey identifies a run by its chat and completion time, the pair
// both live and rebuilt records carry.
func recordKey(chatID string, at int64) string {
	return fmt.Sprintf("%s|%d", chatID, at)
}
