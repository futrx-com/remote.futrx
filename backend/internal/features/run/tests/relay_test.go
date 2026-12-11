package tests

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type collaborationPromptProvider struct {
	events []harnessservice.Event
}

func (*collaborationPromptProvider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return harnessservice.PromptWithHistory(history, prompt)
}

func (p *collaborationPromptProvider) ID() harnessservice.ProviderID {
	return harnessservice.ProviderCodex
}

func (p *collaborationPromptProvider) Parser(harnessservice.RunRequest) harnessservice.LineParser {
	return nil
}

func (p *collaborationPromptProvider) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{Provider: harnessservice.ProviderCodex}, nil
}

func (p *collaborationPromptProvider) Run(
	_ context.Context,
	_ harnessservice.RunRequest,
	emit func(harnessservice.Event),
) error {
	for _, ev := range p.events {
		emit(ev)
	}
	return nil
}

// capturedEvents is an event log that keeps exactly what the hub writes.
type capturedEvents struct{ events []servicechat.Event }

func (c *capturedEvents) ReadEvents(context.Context, servicechat.ID) ([]servicechat.Event, error) {
	return nil, nil
}
func (c *capturedEvents) ReadEventsAfter(context.Context, servicechat.ID, int64) ([]servicechat.Event, error) {
	return nil, nil
}
func (c *capturedEvents) AppendEvent(_ context.Context, _ servicechat.ID, ev servicechat.Event) (servicechat.Event, error) {
	c.events = append(c.events, ev)
	return ev, nil
}

// stripSubagentNotificationSummaries relays a collaboration event carrying
// data and returns the data the run emitted.
func stripSubagentNotificationSummaries(t *testing.T, data json.RawMessage) json.RawMessage {
	t.Helper()
	store := newMemoryChats()
	meta, err := store.Create(context.Background(), servicechat.Meta{ID: "abcdef12", Provider: servicechat.ProviderCodex})
	if err != nil {
		t.Fatal(err)
	}
	provider := &collaborationPromptProvider{events: []harnessservice.Event{{Type: harnessservice.EventCollaboration, Data: data}, {Type: harnessservice.EventRunCompleted}}}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	captured := &capturedEvents{}
	handle, err := service.New(store, nil, service.NewHub(captured), registry).Start(service.StartInput{ChatID: meta.ID, Prompt: "go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitIdle(t, handle)
	for _, ev := range captured.events {
		if ev.Type == "collaboration" {
			return ev.Data
		}
	}
	t.Fatal("no collaboration event was emitted")
	return nil
}

func TestStripSubagentNotificationSummariesLeavesCleanPayloadBytes(t *testing.T) {
	clean := json.RawMessage(`{"type":"subagentThread","agentsStates":{"child-1":{"status":"completed","message":"Clean reply"}},"toolCount":1}`)
	if got := stripSubagentNotificationSummaries(t, clean); string(got) != string(clean) {
		t.Fatalf("clean payload was rewritten: %s", got)
	}
}

func TestStripSubagentNotificationSummariesRemovesTrailerFromEveryMessage(t *testing.T) {
	dirty := json.RawMessage(`{"type":"subagentThread",
		"receiverThreadIds":["child-1","child-2"],
		"agentsStates":{
			"child-1":{"status":"completed","message":"Fixed the route. <notification_summary>Chat links survive refresh.</notification_summary>"},
			"child-2":{"status":"completed","message":"Second reply <notification_summary>private</notification_summary>"},
			"child-3":{"status":"inProgress"}
		},
		"toolCount":2,"failedToolCount":0}`)
	cleaned := stripSubagentNotificationSummaries(t, dirty)
	if string(cleaned) == string(dirty) {
		t.Fatal("dirty payload came back unchanged")
	}
	var payload struct {
		ReceiverThreadIDs []string `json:"receiverThreadIds"`
		ToolCount         int      `json:"toolCount"`
		AgentsStates      map[string]struct {
			Status  string  `json:"status"`
			Message *string `json:"message"`
		} `json:"agentsStates"`
	}
	if err := json.Unmarshal(cleaned, &payload); err != nil {
		t.Fatalf("cleaned payload is not valid JSON: %v", err)
	}
	wantMessage := "Fixed the route. "
	if payload.AgentsStates["child-1"].Message == nil || *payload.AgentsStates["child-1"].Message != wantMessage {
		t.Fatalf("child-1 message = %v, want %q", payload.AgentsStates["child-1"].Message, wantMessage)
	}
	if payload.AgentsStates["child-2"].Message == nil || *payload.AgentsStates["child-2"].Message != "Second reply " {
		t.Fatalf("child-2 message = %v", *payload.AgentsStates["child-2"].Message)
	}
	if payload.AgentsStates["child-3"].Message != nil || payload.AgentsStates["child-3"].Status != "inProgress" {
		t.Fatalf("child-3 state = %+v, want no message and status inProgress", payload.AgentsStates["child-3"])
	}
	if len(payload.ReceiverThreadIDs) != 2 || payload.ToolCount != 2 {
		t.Fatalf("sibling fields changed: receiverThreadIds = %v, toolCount = %d", payload.ReceiverThreadIDs, payload.ToolCount)
	}
}

func TestStripSubagentNotificationSummariesHandlesEscapedMarkers(t *testing.T) {
	// The harness serializes collaboration data with json.Marshal, which
	// escapes the marker's angle brackets in the event payload.
	dirty, err := json.Marshal(map[string]any{
		"type": "subagentThread",
		"agentsStates": map[string]any{
			"child-1": map[string]any{
				"status":  "completed",
				"message": "Fixed the route. <notification_summary>Chat links survive refresh.</notification_summary>",
			},
		},
		"toolCount": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(dirty), "<notification_summary>") {
		t.Fatal("fixture does not exercise the escaped marker")
	}
	cleaned := stripSubagentNotificationSummaries(t, dirty)
	var payload struct {
		AgentsStates map[string]struct {
			Message string `json:"message"`
		} `json:"agentsStates"`
	}
	if err := json.Unmarshal(cleaned, &payload); err != nil {
		t.Fatalf("cleaned payload is not valid JSON: %v", err)
	}
	if want := "Fixed the route. "; payload.AgentsStates["child-1"].Message != want {
		t.Fatalf("subagent message = %q, want %q", payload.AgentsStates["child-1"].Message, want)
	}
}

func TestStripSubagentNotificationSummariesPreservesSiblingNumbers(t *testing.T) {
	dirty := json.RawMessage(`{"agentsStates":{"child-1":{"message":"Report <notification_summary>private</notification_summary>","messageBytes":9007199254740993}}}`)
	cleaned := stripSubagentNotificationSummaries(t, dirty)
	var payload struct {
		AgentsStates map[string]map[string]json.RawMessage `json:"agentsStates"`
	}
	if err := json.Unmarshal(cleaned, &payload); err != nil {
		t.Fatalf("cleaned payload is not valid JSON: %v", err)
	}
	if got := string(payload.AgentsStates["child-1"]["messageBytes"]); got != "9007199254740993" {
		t.Fatalf("sibling number was not preserved byte-exactly: %s", got)
	}
}

func TestStripSubagentNotificationSummariesIgnoresPayloadsWithoutAgentStates(t *testing.T) {
	other := json.RawMessage(`{"detail":"<notification_summary>not a subagent payload</notification_summary>"}`)
	if got := stripSubagentNotificationSummaries(t, other); string(got) != string(other) {
		t.Fatalf("payload without agentsStates was rewritten: %s", got)
	}
}

func TestStripSubagentNotificationSummariesKeepsMalformedPayloadBytes(t *testing.T) {
	malformed := json.RawMessage(`{"agentsStates":{"child-1":{"message":"<notification_summary>"`) // truncated JSON
	if got := stripSubagentNotificationSummaries(t, malformed); string(got) != string(malformed) {
		t.Fatalf("malformed payload was rewritten: %s", got)
	}
}

func TestRelayStripsNotificationSummaryFromSubagentMessages(t *testing.T) {
	ctx := context.Background()
	store := newMemoryChats()
	chat, err := store.Create(ctx, servicechat.Meta{ID: "abcdef12", Provider: servicechat.ProviderCodex})
	if err != nil {
		t.Fatal(err)
	}
	provider := &collaborationPromptProvider{events: []harnessservice.Event{
		{
			Type:     harnessservice.EventCollaboration,
			ItemID:   "subagent:child-1",
			ItemKind: harnessservice.ItemToolCall,
			ToolName: "Researcher",
			Status:   "completed",
			Data:     marshalSubagentThread(t),
		},
		{Type: harnessservice.EventRunCompleted},
	}}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	hub := service.NewHub(store)
	sub, err := hub.Subscribe(ctx, chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := service.New(store, nil, hub, registry).Start(service.StartInput{ChatID: chat.ID, Prompt: "fix routes"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := awaitIdle(t, handle); result.Err != nil {
		t.Fatal(result.Err)
	}
	sub.Close()
	var live []servicechat.Event
	for event := range sub.Events() {
		live = append(live, event)
	}
	events, err := store.ReadEvents(ctx, chat.ID)
	if err != nil {
		t.Fatal(err)
	}
	var persisted []servicechat.Event
	for _, event := range events {
		if event.Type == "collaboration" {
			persisted = append(persisted, event)
		}
	}
	assertCleanCollaboration(t, persisted)
	assertCleanCollaboration(t, live)
}

// marshalSubagentThread builds the dirty collaboration payload the way the
// codexharness does, with json.Marshal escaping the marker.
func marshalSubagentThread(t *testing.T) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"type":              "subagentThread",
		"receiverThreadIds": []string{"child-1"},
		"agentsStates": map[string]any{
			"child-1": map[string]any{
				"status":  "completed",
				"message": "Fixed the route. <notification_summary>Chat links survive refresh.</notification_summary>",
			},
		},
		"toolCount":       1,
		"failedToolCount": 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func assertCleanCollaboration(t *testing.T, events []servicechat.Event) {
	t.Helper()
	var found int
	for _, event := range events {
		if event.Type != "collaboration" {
			continue
		}
		found++
		if strings.Contains(string(event.Data), "notification_summary") {
			t.Fatalf("private marker reached chat history: %s", event.Data)
		}
		var payload struct {
			AgentsStates map[string]struct {
				Message string `json:"message"`
			} `json:"agentsStates"`
		}
		if err := json.Unmarshal(event.Data, &payload); err != nil {
			t.Fatalf("collaboration data is not valid JSON: %v", err)
		}
		if want := "Fixed the route. "; payload.AgentsStates["child-1"].Message != want {
			t.Fatalf("subagent message = %q, want %q", payload.AgentsStates["child-1"].Message, want)
		}
	}
	if found == 0 {
		t.Fatal("no collaboration event was emitted")
	}
}
