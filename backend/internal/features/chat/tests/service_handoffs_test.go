package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"strings"
	"testing"
)

func TestConversationRecordsAssemblesTextWithoutChangingBytes(t *testing.T) {
	fragments := []string{"a partial wo", "rd\n", "λ", " and trailing spaces  "}
	var events []service.Event
	for index, fragment := range fragments {
		events = append(events, service.Event{Seq: int64(index + 1), TurnID: "turn", Type: "assistant_text", Provider: chat.ProviderClaude, AccountID: "account", MessageID: "message", Text: fragment})
	}
	records := service.ConversationRecords(events)
	if len(records) != 1 {
		t.Fatalf("records=%#v", records)
	}
	record := records[0]
	if record.Text != strings.Join(fragments, "") || record.Seq != 1 || record.EndSeq != 4 {
		t.Fatalf("assembled record=%#v", record)
	}
	if record.Provider != "claude" || record.AccountID != "account" || record.TurnID != "turn" || record.MessageID != "message" {
		t.Fatal("provenance changed")
	}
}

func TestConversationRecordsDoesNotMergeAcrossIdentityOrToolBoundaries(t *testing.T) {
	base := service.Event{Type: "assistant_text", TurnID: "turn", Provider: chat.ProviderClaude, AccountID: "account", MessageID: "message", Text: "text"}
	for _, change := range []struct {
		name  string
		apply func(*service.Event)
	}{
		{"turn", func(e *service.Event) { e.TurnID = "other" }},
		{"provider", func(e *service.Event) { e.Provider = chat.ProviderCodex }},
		{"account", func(e *service.Event) { e.AccountID = "other" }},
		{"message", func(e *service.Event) { e.MessageID = "other" }},
	} {
		t.Run(change.name, func(t *testing.T) {
			other := base
			change.apply(&other)
			records := service.ConversationRecords([]service.Event{base, other})
			if len(records) != 2 {
				t.Fatalf("different provenance merged: %#v", records)
			}
		})
	}
	for _, kind := range []string{"user", "tool_use_start", "tool_use_end", "attachment"} {
		t.Run(kind, func(t *testing.T) {
			records := service.ConversationRecords([]service.Event{base, {Type: kind, Text: "boundary", ID: "tool"}, base})
			if len(records) != 3 || records[0].Text != "text" || records[2].Text != "text" {
				t.Fatalf("crossed %s boundary: %#v", kind, records)
			}
		})
	}
}
