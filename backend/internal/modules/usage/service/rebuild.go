package service

import (
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage"
)

// RebuildResult reports what a ledger rebuild produced.
type RebuildResult struct {
	Chats           int      `json:"chats"`
	Records         int      `json:"records"`
	Months          []string `json:"months"`
	PreservedActors int      `json:"preservedActors"`
}

// accountingEvents applies the same reducer as the live relay. Older
// transcripts lack turn IDs so only explicit completions can be attributed.
func accountingEvents(events []chat.Event) []RunEvent {
	var rows []RunEvent
	var a TurnAccounting
	for _, e := range events {
		if e.TurnID != a.main.TurnID {
			rows = append(rows, a.Entries()...)
			a = TurnAccounting{}
			a.main.TurnID = e.TurnID
		}
		if e.TurnID == "" {
			if e.Type == "complete" {
				rows = append(rows, RunEvent{legacySeq: e.Seq, At: e.T, Provider: string(e.Provider),
					Model: e.Model, Usage: e.Usage, UserEmail: e.UserEmail, Status: e.Status,
					ApplicationID: e.ApplicationID, ApplicationRequestID: e.ApplicationRequestID,
					Scheduled: e.ScheduledTaskID != ""})
			}
			continue
		}
		a.Observe(e)
	}
	return append(rows, a.Entries()...)
}

// rebuildRecord fills gaps in historical metadata and converts legacy Codex
// input counts, which included cached tokens before usage schema version 1.
func rebuildRecord(meta chat.Meta, e RunEvent, slugs map[string]string, prices usage.PriceTable) (usage.Record, bool) {
	if e.At <= 0 {
		return usage.Record{}, false
	}
	e.ProjectID, e.ChatID = string(meta.ProjectID), string(meta.ID)
	if e.RunID == "" {
		e.RunID = fmt.Sprintf("%s-%d", meta.ID, e.legacySeq)
	}
	if e.Provider == "" {
		e.Provider = string(chat.NormalizeProvider(meta.Provider))
	}
	if e.Model == "" && e.Kind != "subagent" {
		e.Model = meta.Model
	}
	parsed, ok := harnessservice.ParseUsage(e.Usage)
	if !ok && e.Provider == "" {
		return usage.Record{}, false
	}
	if e.Provider == string(harnessservice.ProviderCodex) && parsed.SchemaVersion < harnessservice.UsageSchemaVersion {
		parsed = harnessservice.NormalizeInclusiveInput(parsed)
	}
	return e.record(parsed, slugs[e.ProjectID], prices), true
}

// recordKey identifies a run by its chat and completion time, the pair
// both live and rebuilt records carry.
func recordKey(chatID string, at int64) string {
	return fmt.Sprintf("%s|%d", chatID, at)
}
