package compaction

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

func TestIncomingFoldKeepsRecentToolGroupExact(t *testing.T) {
	rows := []json.RawMessage{
		json.RawMessage(`{"text":"oldest"}`), json.RawMessage(`{"text":"another old message"}`),
		json.RawMessage(`{"message":{"content":[{"type":"tool_use","id":"x"}]}}`),
		json.RawMessage(`{"type":"attachment"}`),
		json.RawMessage(`{"message":{"content":[{"type":"tool_result","tool_use_id":"x"}]}}`),
	}
	raw, _ := json.Marshal(rows)
	groups := historyGroups(rows)
	if len(groups) != 3 {
		t.Fatalf("tool pair split into %d groups", len(groups))
	}
	rules := harness.ProjectInstructions{Platform: "Remote defaults", Workspace: "Project conventions"}
	var calls int
	h := New(Dependencies{}).NewHandoff(nil)
	h.receiver.NewCompactor = NativeSession(func(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
		calls++
		if req.Instructions != rules {
			t.Fatalf("scratch instructions = %#v, want %#v", req.Instructions, rules)
		}
		if !strings.Contains(req.HistoryPrefix, "oldest") || strings.Contains(req.HistoryPrefix, "tool_use") || req.Prompt != "" || req.ResumeID != "" || req.AccountID != "receiver" || req.ContextOperation != harness.CompactContext {
			t.Fatal("wrong scratch input")
		}
		emit(harness.Event{Type: harness.EventNativeContext, Data: json.RawMessage(`[{"text":"summary"}]`)})
		emit(harness.Event{Type: harness.EventRunCompleted})
		return nil
	})
	dst := harness.RunRequest{Provider: harness.ProviderCodex, AccountID: "receiver", Prompt: "continue", ResumeID: "saved", Instructions: rules}
	err := h.compactIncoming(context.Background(), chat.PreparedRun{}, &dst, raw, receiverCapacity{window: 1000})
	if err != nil || calls != 1 || !strings.Contains(dst.HistoryPrefix, "summary") || !strings.HasSuffix(dst.HistoryPrefix, groups[2]) || strings.Contains(dst.HistoryPrefix, "oldest") {
		t.Fatalf("compaction result: %v %s", err, dst.HistoryPrefix)
	}
}

func TestIncomingFoldPreservesEveryByteAcrossNativeOverflows(t *testing.T) {
	old := `{"text":"` + strings.Repeat("🍋", 600) + `"}`
	const newest = `{"text":"latest"}`
	const summary = `[{"text":"summary"}]`
	var seen strings.Builder
	var compacted, rejected int
	h := New(Dependencies{}).NewHandoff(nil)
	h.receiver.NewCompactor = NativeSession(func(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
		if !utf8.ValidString(req.HistoryPrefix) {
			t.Fatal("native compact received a partial UTF-8 character")
		}
		if len(req.HistoryPrefix) > 200 {
			rejected++
			return harness.ErrContextLimit
		}
		compacted++
		seen.WriteString(strings.TrimPrefix(req.HistoryPrefix, summary+"\n"))
		emit(harness.Event{Type: harness.EventNativeContext, Data: json.RawMessage(summary)})
		emit(harness.Event{Type: harness.EventRunCompleted})
		return nil
	})
	dst := harness.RunRequest{Prompt: "continue"}
	if err := h.compactIncoming(context.Background(), chat.PreparedRun{}, &dst, json.RawMessage("["+old+","+newest+"]"), receiverCapacity{window: 500}); err != nil {
		t.Fatal(err)
	}
	seen.WriteString(strings.TrimPrefix(dst.HistoryPrefix, summary+"\n"))
	if rejected == 0 || compacted < 2 || !strings.HasSuffix(dst.HistoryPrefix, newest+"\n") || seen.String() != old+"\n"+newest+"\n" {
		t.Fatalf("history lost or reordered across %d compactions and %d overflows", compacted, rejected)
	}
}
