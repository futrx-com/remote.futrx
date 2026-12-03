package compaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

type handoffTestProvider struct {
	harness.Provider
	cfg Config
}

func (p handoffTestProvider) CompactionConfig() Config { return p.cfg }
func (p handoffTestProvider) HistoryInput(h conversation.History, prompt string) (string, string, error) {
	return harness.PromptWithHistory(h, prompt)
}

type handoffTestRegistry struct{ giver handoffTestProvider }

func (r handoffTestRegistry) Lookup(harness.ProviderID) harness.Provider { return r.giver }

type handoffByteCounter struct{}

func (handoffByteCounter) Count(s string) (int, error) { return len(s), nil }

func TestReceiverCompactsOldestPrefixOnlyAfterGiverQuota(t *testing.T) {
	rows := make([]map[string]string, 12)
	for i := range rows {
		rows[i] = map[string]string{"text": fmt.Sprintf("source-row-%02d %s", i, strings.Repeat("x", 740))}
	}
	direct, _ := json.Marshal(rows)
	for _, tc := range []struct {
		name         string
		failure      error
		wantFallback bool
	}{
		{"quota", harness.ErrCompactionQuota, true}, {"unrelated error", errors.New("broken transcript"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sourceReads, sourceCompacts, folds int
			giver := handoffTestProvider{cfg: Config{NewCompactor: NativeSession(func(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
				if req.ContextOperation == harness.CompactContext {
					sourceCompacts++
					return tc.failure
				}
				sourceReads++
				emit(harness.Event{Type: harness.EventNativeContext, Data: direct})
				emit(harness.Event{Type: harness.EventRunCompleted})
				return nil
			})}}
			dst := harness.RunRequest{Provider: harness.ProviderCodex, AccountID: "receiver", ResumeID: "receiver-checkpoint", Prompt: "latest question"}
			source := chat.NativeSource{Provider: harness.ProviderClaude, AccountID: "giver", SessionID: "giver-checkpoint"}
			run := chat.PreparedRun{Source: &source, History: conversation.History{BranchID: "branch", ThroughSeq: 45}}
			cfg := Config{Tokenizer: func(string) TokenCounter { return handoffByteCounter{} }, ImportHistory: func(ctx context.Context, r harness.RunRequest, emit func(harness.Event)) error {
				if r.ResumeID != "" || r.NativeCheckpoint != "" || r.Prompt != "" || r.AccountID != "receiver" || r.ContextOperation != harness.CompactContext || strings.Contains(r.HistoryPrefix, "latest question") {
					t.Fatal("compaction included the live request or resumed the receiver")
				}
				if folds == 0 && !strings.Contains(r.HistoryPrefix, "source-row-00") {
					t.Fatal("oldest row was not loaded first")
				}
				if folds > 0 && !strings.Contains(r.HistoryPrefix, "previous compact") {
					t.Fatal("lost earlier native compact")
				}
				if strings.Contains(r.HistoryPrefix, "source-row-11") {
					t.Fatal("compacted the most recent row unnecessarily")
				}
				folds++
				emit(harness.Event{Type: harness.EventNativeContext, Data: json.RawMessage(`[{"text":"previous compact"}]`)})
				emit(harness.Event{Type: harness.EventRunCompleted})
				return nil
			}}
			s := New(Dependencies{Providers: handoffTestRegistry{giver}, Windows: testModelWindow(4400)})
			text, _, err := s.NewHandoff(nil).Prepare(context.Background(), run, &dst, handoffTestProvider{cfg: cfg})
			if sourceReads != 1 || sourceCompacts != 1 {
				t.Fatalf("source reads %d, compacts %d", sourceReads, sourceCompacts)
			}
			if !tc.wantFallback {
				if err == nil || folds != 0 {
					t.Fatalf("err=%v folds=%d", err, folds)
				}
				return
			}
			if err != nil || folds < 2 || !strings.Contains(text, rows[len(rows)-1]["text"]) || strings.Contains(text, "source-row-00") || strings.Count(text, dst.Prompt) != 1 || len(text) > 4400 {
				t.Fatalf("err=%v folds=%d outgoing bytes=%d", err, folds, len(text))
			}
		})
	}
}

func TestIncomingToolGroupAndOversizedRecord(t *testing.T) {
	var rows []json.RawMessage
	err := json.Unmarshal([]byte(`[{"message":{"content":[{"type":"tool_use","id":"a"},{"type":"tool_use","id":"b"}]}},{"message":{"content":[{"type":"tool_result","tool_use_id":"a"}]}},{"type":"attachment"},{"message":{"content":[{"type":"tool_result","tool_use_id":"b"}]}},{"type":"user"}]`), &rows)
	if err != nil || !slices.Equal(toolGroupEnds(rows), []int{4, 5}) {
		t.Fatal("split parallel calls from their results")
	}
	row := json.RawMessage(`{"type":"user","message":"🧬🧬🧬"}`)
	parts, ok := splitRecord(row)
	if !ok {
		t.Fatal("missing pieces")
	}
	var whole strings.Builder
	for _, p := range parts {
		var f struct {
			Text string `json:"remoteHistoryFragment"`
		}
		if err := json.Unmarshal(p, &f); err != nil {
			t.Fatal(err)
		}
		whole.WriteString(f.Text)
	}
	if whole.String() != string(row) {
		t.Fatal("split changed retained text")
	}
}
