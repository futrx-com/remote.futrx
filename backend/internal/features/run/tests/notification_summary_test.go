package tests

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// streamAnswer runs a provider that streams chunks and, unless open is set,
// completes. It returns the assistant text the chat stored and the
// notification summary its live completion carried.
func streamAnswer(t *testing.T, chunks []string, open bool) (string, string, []servicechat.Event) {
	t.Helper()
	events := make([]harnessservice.Event, 0, len(chunks)+1)
	for _, chunk := range chunks {
		events = append(events, harnessservice.Event{Type: harnessservice.EventAssistantTextDelta, Text: chunk})
	}
	if !open {
		events = append(events, harnessservice.Event{Type: harnessservice.EventRunCompleted})
	}
	provider := &scriptedProvider{id: harnessservice.ProviderCodex, events: events}
	store := newMemoryChats()
	meta, err := store.Create(context.Background(), servicechat.Meta{ID: "abcdef12", Provider: servicechat.ProviderCodex})
	if err != nil {
		t.Fatal(err)
	}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	hub := service.NewHub(store)
	sub, err := hub.Subscribe(context.Background(), meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	handle, err := service.New(store, nil, hub, registry).Start(service.StartInput{ChatID: meta.ID, Prompt: "fix routes"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitIdle(t, handle)
	sub.Close()
	var summary string
	for ev := range sub.Events() {
		if ev.Type == "complete" {
			summary = ev.NotificationSummary
		}
	}
	stored, err := store.ReadEvents(context.Background(), meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	var visible string
	for _, ev := range stored {
		if ev.Type == "assistant_text" {
			visible += ev.Text
		}
		if ev.NotificationSummary != "" {
			t.Fatal("summary was persisted")
		}
	}
	return visible, summary, stored
}

func TestNotificationSummaryIsRemovedAcrossStreamingBoundaries(t *testing.T) {
	visible, summary, _ := streamAnswer(t, []string{
		"Implemented the route.\n<notifi",
		"cation_summary>Added stable ",
		"chat links and fixed refresh.</notifi",
		"cation_summary>\n",
	}, false)
	if visible != "Implemented the route.\n\n" {
		t.Fatalf("visible output = %q", visible)
	}
	if summary != "Added stable chat links and fixed refresh." {
		t.Fatalf("summary = %q", summary)
	}
}

func TestIncompleteNotificationSummaryIsNotPublished(t *testing.T) {
	for _, open := range []bool{false, true} {
		visible, summary, _ := streamAnswer(t, []string{"Answer. <notification_summary>private unfinished text"}, open)
		if visible != "Answer. " || summary != "" {
			t.Fatalf("open=%v: visible = %q, summary = %q", open, visible, summary)
		}
	}
	// A partial opening marker at the end of the answer is private too.
	if visible, _, _ := streamAnswer(t, []string{"Answer. <notif"}, false); visible != "Answer. " {
		t.Fatalf("partial marker: %q", visible)
	}
}

func TestNotificationSummaryIsByteBoundedAndValidUTF8(t *testing.T) {
	_, summary, _ := streamAnswer(t, []string{"Done.", run.NotificationSummaryOpen + strings.Repeat("🌍", 200), "more" + run.NotificationSummaryClose}, false)
	if len(summary) > run.MaxNotificationSummaryBytes || !utf8.ValidString(summary) || summary == "" {
		t.Fatalf("summary has %d bytes, valid UTF-8 = %v", len(summary), utf8.ValidString(summary))
	}
}

func TestStripNotificationSummaryFromCompleteMessage(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"trailer at end", "Fixed the route. <notification_summary>Chat links survive refresh.</notification_summary>", "Fixed the route. "},
		{"unclosed trailer", "Answer. <notification_summary>private unfinished text", "Answer. "},
		{"text after trailer", "Before <notification_summary>private.</notification_summary>After", "Before After"},
		{"no trailer", "Plain reply", "Plain reply"},
	}
	for _, tc := range cases {
		data, _ := json.Marshal(map[string]any{"agentsStates": map[string]any{"child": map[string]any{"message": tc.in}}})
		provider := &scriptedProvider{id: harnessservice.ProviderCodex, events: []harnessservice.Event{{Type: harnessservice.EventCollaboration, Data: data}, {Type: harnessservice.EventRunCompleted}}}
		events, _, _ := runScripted(t, provider)
		var payload struct {
			AgentsStates map[string]struct{ Message string } `json:"agentsStates"`
		}
		if err := json.Unmarshal(events[0].Data, &payload); err != nil {
			t.Fatal(err)
		}
		if got := payload.AgentsStates["child"].Message; got != tc.want {
			t.Fatalf("%s: message %q = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestPromptPersistsOnlyVisibleAnswerAndCompletionSummary(t *testing.T) {
	visible, summary, _ := streamAnswer(t, []string{
		"Fixed the route. <notifi",
		"cation_summary>Chat links survive refresh.</notification_",
		"summary>",
	}, false)
	if visible != "Fixed the route. " || summary != "Chat links survive refresh." {
		t.Fatalf("visible = %q, summary = %q", visible, summary)
	}
	if strings.Contains(visible, "notification_summary") {
		t.Fatal("private marker reached chat history")
	}
}
