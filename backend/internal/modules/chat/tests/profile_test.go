package tests

import (
	"context"
	"encoding/json"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/transport"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
	"strings"
	"testing"
)

func TestTurnProfilesUseTheAccessibleBranchAndActualTurn(t *testing.T) {
	ctx := context.Background()
	f := newChatRoutesFixture(t)
	f.serve(service.New(f.store, f.projects, runningChats{}, service.WithTranscriptReader(f.store)), transport.Config{})
	const id = "c0ffee01"
	const path = "/api/chats/" + id + "/profile"
	if _, err := f.store.Create(ctx, chat.Meta{ID: id, ProjectID: chatRoutesProject, Model: "changed"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		email, method string
		code          int
	}{{"", "GET", 401}, {chatRoutesOutsider, "GET", 403}, {chatRoutesMember, "POST", 405}, {chatRoutesMember, "GET", 404}} {
		if got := f.do(t, tc.email, tc.method, path, ""); got.Code != tc.code {
			t.Fatalf("%+v => %v", tc, got)
		}
	}
	appendEvents := func(events ...chat.Event) {
		for _, e := range events {
			if _, err := f.store.AppendEvent(ctx, id, e); err != nil {
				t.Fatal(err)
			}
		}
	}
	read := func(query string) api.AgentTurnProfile {
		got := f.do(t, chatRoutesMember, "GET", path+query, "")
		var p api.AgentTurnProfile
		if got.Code != 200 || json.Unmarshal(got.Body.Bytes(), &p) != nil || strings.Contains(got.Body.String(), "private") || got.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("profile %v", got)
		}
		return p
	}
	usage := json.RawMessage(`{"schema_version":1,"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":3,"cache_creation_input_tokens":1,"reasoning_output_tokens":2,"total_cost_usd":0.012,"credits_used":0,"model":"actual"}`)
	appendEvents(chat.Event{T: 10, Type: "user", TurnID: "one", Provider: "codex", Model: "chosen", ReasoningEffort: "high", AccountID: "a", Text: "private"},
		chat.Event{T: 11, Type: "tool_use_start", TurnID: "one", ID: "test"},
		chat.Event{T: 12, Type: "tool_use_end", TurnID: "one", ID: "test", Output: "private", IsError: true},
		chat.Event{T: 20, Type: "assistant_text", TurnID: "one", Text: "private"},
		chat.Event{T: 22, Type: "usage_update", TurnID: "one", Usage: usage})
	p := read("")
	if p.Status != "running" || p.ToolCalls != 1 || p.ToolErrors != 1 || p.StartedAt != 10 || p.FirstTextAt != 20 || p.Usage == nil || p.Usage.TotalTokens != 19 {
		t.Fatalf("live %+v", p)
	}
	appendEvents(chat.Event{T: 30, Type: "complete", TurnID: "one", Usage: usage}, chat.Event{T: 40, Type: "user", TurnID: "two", Provider: "claude"})
	p = read("?turnId=one")
	if p.StartSeq != 1 || p.EndSeq != 6 || p.Status != "succeeded" || p.FinishedAt != 30 || p.Model != "chosen" || p.ReportedModel != "actual" || p.ReasoningEffort != "high" || p.AccountID != "a" || p.Usage == nil || p.Usage.TotalTokens != 19 || p.Usage.ReasoningTokens != 2 || p.Usage.CreditsUsed == nil || *p.Usage.CreditsUsed != 0 || p.Usage.CostUSD == nil {
		t.Fatalf("complete %+v", p)
	}
	if p = read(""); p.TurnID != "two" || p.Usage != nil || p.FirstTextAt != 0 {
		t.Fatalf("latest %+v", p)
	}
	appendEvents(chat.Event{T: 50, Type: "error", TurnID: "two", Usage: json.RawMessage(`{"input_tokens":7}`)})
	if p = read(""); p.Status != "failed" || p.Usage == nil || p.Usage.CreditsUsed != nil {
		t.Fatalf("failed %+v", p)
	}
	if err := f.store.RewindBranch(ctx, id, 40); err != nil {
		t.Fatal(err)
	}
	if got := f.do(t, chatRoutesAdmin, "GET", path+"?turnId=two", ""); got.Code != 404 {
		t.Fatal(got)
	}
	if p = read(""); p.TurnID != "one" {
		t.Fatalf("wrong ancestor %+v", p)
	}
}
