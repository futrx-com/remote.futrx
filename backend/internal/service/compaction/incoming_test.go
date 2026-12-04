package compaction

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

func fitIncoming(ctx context.Context, rows json.RawMessage, render renderHistory) (string, string, error) {
	h, err := newIncomingHistory(ctx, rows)
	if err != nil {
		return "", "", err
	}
	return h.fit(ctx, render)
}

func TestFitIncomingOmitsOnlyToolResults(t *testing.T) {
	tests := []struct{ name, rows string }{
		{"claude", `[{"message":{"content":[{"type":"tool_use","id":"call","name":"Read","input":{"path":"keep"}}]}},{"toolUseResult":{"stdout":"discard"},"message":{"content":[{"type":"text","text":"keep this too"},{"type":"tool_result","tool_use_id":"call","is_error":true,"content":[{"type":"text","text":"discard"}]}]}}]`},
		{"codex", `[{"type":"function_call","call_id":"call","arguments":"keep"},{"type":"function_call_output","call_id":"call","output":"discard"}]`},
		{"custom tool", `[{"type":"custom_tool_call","call_id":"call","input":"keep"},{"type":"custom_tool_call_output","call_id":"call","output":[{"type":"image","data":"discard"}]}]`},
		{"kimi", `[{"role":"assistant","tool_calls":[{"id":"call","function":{"arguments":"keep"}}]},{"role":"tool","tool_call_id":"call","content":"discard"}]`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := fitIncoming(context.Background(), json.RawMessage(tc.rows), func(items json.RawMessage) (string, string, error) { return string(items), "", nil })
			if err != nil || !strings.Contains(got, "tool output omitted") || strings.Contains(got, "discard") || !strings.Contains(got, "keep") || strings.Count(got, `"call"`) != 2 {
				t.Fatalf("incorrect reduced history: %s, %v", got, err)
			}
		})
	}
}

func TestFitIncomingKeepsLargestNewestSuffixOfWholeToolGroups(t *testing.T) {
	rows := json.RawMessage(`[{"text":"old"},{"type":"function_call","call_id":"a"},{"text":"interleaved"},{"type":"function_call_output","call_id":"a","output":"discard"},{"text":"latest"}]`)
	for _, tc := range []struct{ max, want int }{{4, 4}, {3, 1}, {1, 1}, {0, 0}} {
		var delivered []json.RawMessage
		_, _, err := fitIncoming(context.Background(), rows, func(items json.RawMessage) (string, string, error) {
			delivered = nil
			if items != nil {
				if err := json.Unmarshal(items, &delivered); err != nil {
					return "", "", err
				}
			}
			if len(delivered) > tc.max {
				return "", "", harness.ErrContextLimit
			}
			return "", "", nil
		})
		if err != nil || len(delivered) != tc.want || len(delivered) > 0 && string(delivered[len(delivered)-1]) != `{"text":"latest"}` {
			t.Fatalf("budget %d: %s, %v", tc.max, delivered, err)
		}
	}
}

func TestLargeHandoffSelectsNewestHistory(t *testing.T) {
	const groups = 717
	type record struct {
		Index   int    `json:"index"`
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	for _, tc := range []struct {
		name          string
		hasToolOutput bool
		canMeasure    bool
		fits          int
		wantAttempts  []int
	}{
		{"receiver rejects until one group fits", true, false, 1, []int{717, 359, 180, 90, 45, 23, 12, 6, 3, 2, 1}},
		{"unchanged full input already rejected", false, false, 100, []int{359, 180, 90}},
		{"local count selects the cutoff before delivery", false, true, 650, []int{650}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := make([]record, groups)
			for i := range rows {
				rows[i] = record{Index: i, Role: "user", Content: "message"}
			}
			if tc.hasToolOutput {
				rows[0].Role = "tool"
			}
			raw, err := json.Marshal(rows)
			if err != nil {
				t.Fatal(err)
			}
			ctx := context.Background()
			history, err := newIncomingHistory(ctx, raw)
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range tc.wantAttempts {
				var candidate []record
				_, _, err := history.fit(ctx, func(raw json.RawMessage) (string, string, error) {
					if err := json.Unmarshal(raw, &candidate); err != nil {
						return "", "", err
					}
					if tc.canMeasure && len(candidate) > tc.fits {
						return "", "", harness.ErrContextLimit
					}
					return "", "", nil
				})
				if err != nil || len(candidate) != want {
					t.Fatalf("attempt %d: got %d groups, want %d: %v", i+1, len(candidate), want, err)
				}
				for j, row := range candidate {
					if row.Index != groups-want+j {
						t.Fatalf("attempt %d did not preserve the newest groups in order", i+1)
					}
				}
				if len(candidate) > tc.fits {
					history.reject()
				}
			}
		})
	}
}

func TestFitIncomingPreservesRenderErrors(t *testing.T) {
	problem := errors.New("unavailable receiver")
	var calls []string
	_, _, err := fitIncoming(context.Background(), json.RawMessage(`[{"role":"tool","content":"output"}]`), func(items json.RawMessage) (string, string, error) {
		if items == nil {
			return "", "", nil
		}
		calls = append(calls, string(items))
		return "", "", problem
	})
	if !errors.Is(err, problem) || !slices.Equal(calls, []string{`[{"content":"tool output omitted","role":"tool"}]`}) {
		t.Fatalf("%v: %v", calls, err)
	}
}

func TestIncomingOmitsResultsInsidePriorHandoff(t *testing.T) {
	prior := conversation.History{BranchID: "old", Records: []conversation.Record{
		{Kind: "tool_result", ToolCallID: "old-call", Output: "inner secret"},
		{Kind: "handoff_context", Data: json.RawMessage(`[{"type":"function_call_output","call_id":"nested","output":"old output"}]`)},
	}}
	text, _, err := harness.PromptWithHistory(prior, "continue")
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := json.Marshal([]any{map[string]any{"message": map[string]any{"role": "user", "content": text}}})
	got, _, err := fitIncoming(context.Background(), rows, func(raw json.RawMessage) (string, string, error) { return string(raw), "", nil })
	if err != nil || strings.Contains(got, "inner secret") || strings.Contains(got, "old output") || strings.Count(got, "tool output omitted") != 2 || !strings.Contains(got, "old-call") || !strings.Contains(got, "continue") {
		t.Fatalf("nested import: %s, %v", got, err)
	}
}

func TestUnansweredToolCallDoesNotConsumeLaterHistory(t *testing.T) {
	rows := json.RawMessage(`[{"type":"function_call","call_id":"interrupted"},{"type":"message","role":"user","content":"latest user request"},{"type":"attachment","uuid":"tail"}]`)
	got, _, err := fitIncoming(context.Background(), rows, func(raw json.RawMessage) (string, string, error) {
		if strings.Contains(string(raw), "interrupted") {
			return "", "", harness.ErrContextLimit
		}
		return string(raw), "", nil
	})
	if err != nil || !strings.Contains(got, "latest user request") || !strings.Contains(got, "tail") {
		t.Fatalf("lost retained suffix: %s, %v", got, err)
	}
}

func TestSplitStagedHistoryKeepsCurrentRequestAndAttachments(t *testing.T) {
	history := conversation.History{Records: []conversation.Record{{Kind: "tool_result", Output: "remove-this-result"}}}
	wrapped, _, err := harness.PromptWithHistory(history, "keep this request")
	if err != nil {
		t.Fatal(err)
	}
	text := harness.StagedHistoryPreamble + wrapped
	split := strings.Index(text, "remove-this-result") + 3
	for _, mixed := range []bool{false, true} {
		blocks := []map[string]string{{"type": "input_text", "text": text[:split]}, {"type": "input_text", "text": text[split:]}}
		if mixed {
			blocks = []map[string]string{{"type": "input_text", "text": text}, {"type": "input_image", "url": "keep this attachment"}}
		}
		rows, _ := json.Marshal([]any{map[string]any{"role": "user", "content": blocks}})
		got, _, err := fitIncoming(context.Background(), rows, func(raw json.RawMessage) (string, string, error) { return string(raw), "", nil })
		if err != nil || strings.Contains(got, "remove-this-result") || !strings.Contains(got, "tool output omitted") || !strings.Contains(got, "keep this request") || mixed && !strings.Contains(got, "keep this attachment") {
			t.Fatalf("mixed=%v: %s (%v)", mixed, got, err)
		}
	}
}

func TestNativeOverflowShrinksTheLastUnicodeExcerptAndTerminates(t *testing.T) {
	ctx := context.Background()
	history, err := newIncomingHistory(ctx, json.RawMessage(`[{"role":"user","content":"你好🙂界"}]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"你好🙂界", "🙂界", "界", ""} {
		got, _, err := history.fit(ctx, func(raw json.RawMessage) (string, string, error) { return string(raw), "", nil })
		if err != nil || history.hasHistory() != (want != "") || (want == "" && got != "") || (want != "" && !strings.Contains(got, `"text":"`+want+`"`)) {
			t.Fatalf("want %q, got %q: %v", want, got, err)
		}
		history.reject()
	}
}
