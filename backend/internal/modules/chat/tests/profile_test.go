package tests

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/transport"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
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

func TestProfileMeasuresParallelToolsApprovalsStreamsRetriesAndCalls(t *testing.T) {
	ctx := context.Background()
	f := newChatRoutesFixture(t)
	const id = "c0ffee02"
	if _, err := f.store.Create(ctx, chat.Meta{ID: id, ProjectID: chatRoutesProject}); err != nil {
		t.Fatal(err)
	}
	for _, e := range []chat.Event{
		{T: 100, Type: "user", Provider: "claude", Model: "requested"},
		{T: 110, Type: "thinking"}, {T: 120, Type: "thinking"},
		{T: 130, Type: "tool_use_start", ID: "a"}, {T: 135, Type: "tool_use_start", ID: "b"},
		{T: 140, Type: "interaction_request", ID: "q", Status: "approval"},
		{T: 160, Type: "interaction_resolved", ID: "q"},
		{T: 165, Type: "tool_use_end", ID: "b"}, {T: 170, Type: "tool_use_end", ID: "a"},
		{T: 180, Type: "usage_update", Usage: json.RawMessage(`{"input_tokens":4,"output_tokens":2}`)},
		{T: 181, Type: "usage_update", Usage: json.RawMessage(`{"input_tokens":4,"output_tokens":2}`)},
		{T: 185, Type: "error", Status: "retrying"}, {T: 190, Type: "assistant_text"}, {T: 195, Type: "assistant_text"},
		{T: 196, Type: "usage_update", Usage: json.RawMessage(`{"input_tokens":7,"output_tokens":5}`)},
		{T: 197, Type: "usage_component", Subtype: "subagent", ID: "child", Usage: json.RawMessage(`{"input_tokens":30}`)},
		{T: 200, Type: "complete", Usage: json.RawMessage(`{"input_tokens":7,"output_tokens":5,"time_to_first_token_ms":8,"duration_api_ms":40}`)},
	} {
		e.TurnID = "abc"
		if _, err := f.store.AppendEvent(ctx, id, e); err != nil {
			t.Fatal(err)
		}
	}
	svc := service.New(f.store, f.projects, runningChats{}, service.WithTranscriptReader(f.store))
	p, err := svc.TurnProfile(ctx, id, "abc")
	if err != nil {
		t.Fatal(err)
	}
	m := p.Performance
	if m.ElapsedMs != 100 || m.FirstDeltaAt != 110 || p.FirstTextAt != 190 || m.ToolMs != 20 || m.ApprovalMs != 20 || m.InteractionMs != 20 ||
		m.ReasoningStreamMs != 10 || m.OutputStreamMs != 5 || m.Retries != 1 || m.RetryWaitMs != 5 || m.OutputTokensPerSecond == nil || *m.OutputTokensPerSecond != 50 {
		t.Fatalf("performance %+v", m)
	}
	if p.Usage.TotalTokens != 12 || p.Usage.FirstTokenMs == nil || *p.Usage.FirstTokenMs != 8 || p.Usage.APIDurationMs != 40 || len(p.Inferences) != 3 || p.Inferences[1].Usage.TotalTokens != 6 || p.Inferences[2].Kind != "subagent" {
		t.Fatalf("profile %+v", p)
	}
}
