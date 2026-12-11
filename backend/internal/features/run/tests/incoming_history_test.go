package tests

import (
	"context"
	"encoding/json"
	"errors"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"slices"
	"strconv"
	"strings"
	"testing"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// fitIncoming offers rows, reduced, to a receiver that rejected them whole,
// and returns the candidate render accepted.
func fitIncoming(t *testing.T, rows json.RawMessage, render func(json.RawMessage) (string, string, error)) (string, string, error) {
	t.Helper()
	return newReduction(t, rows, harnesscompaction.Config{}, render).prepare()
}

// compactLargest offers rows to a receiver that compacts them itself, and
// returns the compacted session it resumes. probe sees each candidate.
func compactLargest(t *testing.T, rows json.RawMessage, probe func(json.RawMessage) (string, error)) (string, error) {
	t.Helper()
	cfg := harnesscompaction.Config{ProbeIncoming: func(_ context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
		history, _, ok := harnessservice.SplitHistoryInput(req.HistoryPrefix)
		if !ok || len(history.Records) != 1 || req.ContextOperation != harnessservice.CompactIncomingContext {
			t.Fatalf("probe without staged history: %+v", req)
		}
		session, err := probe(history.Records[0].Data)
		if err != nil {
			return err
		}
		emit(harnessservice.Event{Type: harnessservice.EventNativeContext, SessionID: session, Data: json.RawMessage(`[{"type":"compaction"}]`)})
		emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
		return nil
	}}
	r := newReduction(t, rows, cfg, func(json.RawMessage) (string, string, error) { return "", "", harnessservice.ErrContextLimit })
	_, _, err := r.prepare()
	return r.dst.ResumeID, err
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
			got, _, err := fitIncoming(t, json.RawMessage(tc.rows), func(items json.RawMessage) (string, string, error) { return string(items), "", nil })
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
		_, _, err := fitIncoming(t, rows, func(items json.RawMessage) (string, string, error) {
			delivered = nil
			if items != nil {
				if err := json.Unmarshal(items, &delivered); err != nil {
					return "", "", err
				}
			}
			if len(delivered) > tc.max {
				return "", "", harnessservice.ErrContextLimit
			}
			return "", "", nil
		})
		if tc.want == 0 {
			// Not even the newest group fits, and it has no text to excerpt.
			if !errors.Is(err, run.ErrNoHistoryFits) {
				t.Fatalf("budget 0: %v", err)
			}
			continue
		}
		if err != nil || len(delivered) != tc.want || string(delivered[len(delivered)-1]) != `{"text":"latest"}` {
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
			var candidate []record
			history := newReduction(t, raw, harnesscompaction.Config{}, func(raw json.RawMessage) (string, string, error) {
				if err := json.Unmarshal(raw, &candidate); err != nil {
					return "", "", err
				}
				if tc.canMeasure && len(candidate) > tc.fits {
					return "", "", harnessservice.ErrContextLimit
				}
				return "", "", nil
			})
			for i, want := range tc.wantAttempts {
				_, _, err := history.prepare()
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
	_, _, err := fitIncoming(t, json.RawMessage(`[{"role":"tool","content":"output"}]`), func(items json.RawMessage) (string, string, error) {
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
	text, _, err := harnessservice.PromptWithHistory(prior, "continue")
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := json.Marshal([]any{map[string]any{"message": map[string]any{"role": "user", "content": text}}})
	got, _, err := fitIncoming(t, rows, func(raw json.RawMessage) (string, string, error) { return string(raw), "", nil })
	if err != nil || strings.Contains(got, "inner secret") || strings.Contains(got, "old output") || strings.Count(got, "tool output omitted") != 2 || !strings.Contains(got, "old-call") || !strings.Contains(got, "continue") {
		t.Fatalf("nested import: %s, %v", got, err)
	}
}

func TestUnansweredToolCallDoesNotConsumeLaterHistory(t *testing.T) {
	rows := json.RawMessage(`[{"type":"function_call","call_id":"interrupted"},{"type":"message","role":"user","content":"latest user request"},{"type":"attachment","uuid":"tail"}]`)
	got, _, err := fitIncoming(t, rows, func(raw json.RawMessage) (string, string, error) {
		if strings.Contains(string(raw), "interrupted") {
			return "", "", harnessservice.ErrContextLimit
		}
		return string(raw), "", nil
	})
	if err != nil || !strings.Contains(got, "latest user request") || !strings.Contains(got, "tail") {
		t.Fatalf("lost retained suffix: %s, %v", got, err)
	}
}

func TestSplitStagedHistoryKeepsCurrentRequestAndAttachments(t *testing.T) {
	history := conversation.History{Records: []conversation.Record{{Kind: "tool_result", Output: "remove-this-result"}}}
	wrapped, _, err := harnessservice.PromptWithHistory(history, "keep this request")
	if err != nil {
		t.Fatal(err)
	}
	text := harnessservice.StagedHistoryPreamble + wrapped
	split := strings.Index(text, "remove-this-result") + 3
	for _, mixed := range []bool{false, true} {
		blocks := []map[string]string{{"type": "input_text", "text": text[:split]}, {"type": "input_text", "text": text[split:]}}
		if mixed {
			blocks = []map[string]string{{"type": "input_text", "text": text}, {"type": "input_image", "url": "keep this attachment"}}
		}
		rows, _ := json.Marshal([]any{map[string]any{"role": "user", "content": blocks}})
		got, _, err := fitIncoming(t, rows, func(raw json.RawMessage) (string, string, error) { return string(raw), "", nil })
		if err != nil || strings.Contains(got, "remove-this-result") || !strings.Contains(got, "tool output omitted") || !strings.Contains(got, "keep this request") || mixed && !strings.Contains(got, "keep this attachment") {
			t.Fatalf("mixed=%v: %s (%v)", mixed, got, err)
		}
	}
}

func TestNativeOverflowShrinksTheLastUnicodeExcerptAndTerminates(t *testing.T) {
	history := newReduction(t, json.RawMessage(`[{"role":"user","content":"你好🙂界"}]`), harnesscompaction.Config{}, func(raw json.RawMessage) (string, string, error) { return string(raw), "", nil })
	for _, want := range []string{"你好🙂界", "🙂界", "界"} {
		got, _, err := history.prepare()
		if err != nil || !strings.Contains(got, `"text":"`+want+`"`) {
			t.Fatalf("want %q, got %q: %v", want, got, err)
		}
		history.reject()
	}
	// Once even one character overflows, nothing is left to hand over.
	if _, _, err := history.prepare(); !errors.Is(err, run.ErrNoHistoryFits) {
		t.Fatalf("empty excerpt: %v", err)
	}
}

func TestNativeCompactionFindsLargestSuccessfulSuffix(t *testing.T) {
	const groups = 717
	rows := make([]map[string]any, groups)
	for i := range rows {
		rows[i] = map[string]any{"index": i}
	}
	rows[0]["role"], rows[0]["content"] = "tool", "large output"
	raw, _ := json.Marshal(rows)
	for _, limit := range []int{0, 1, 351, 500, groups - 1, groups} {
		var tested []int
		winner, err := compactLargest(t, raw, func(candidate json.RawMessage) (string, error) {
			var records []struct{ Index int }
			if err := json.Unmarshal(candidate, &records); err != nil {
				t.Fatal(err)
			}
			n := len(records)
			for i, row := range records {
				if row.Index != groups-n+i {
					t.Fatal("non-contiguous or reordered suffix")
				}
			}
			if len(tested) == 0 && !strings.Contains(string(candidate), "large output") ||
				len(tested) == 1 && !strings.Contains(string(candidate), "tool output omitted") {
				t.Fatal("incorrect full and stripped probe order")
			}
			tested = append(tested, n)
			if n > limit {
				return "", harnessservice.ErrContextLimit
			}
			return strconv.Itoa(n), nil
		})
		want, wantErr := strconv.Itoa(limit), error(nil)
		if limit == 0 {
			want, wantErr = "", run.ErrNoHistoryFits
		}
		if !errors.Is(err, wantErr) || winner != want || len(tested) > 12 ||
			limit < groups && (!slices.Contains(tested, limit+1) || len(tested) < 2 || tested[1] != groups) ||
			limit == groups && len(tested) != 1 {
			t.Fatalf("limit=%d winner=%q probes=%v err=%v", limit, winner, tested, err)
		}
		seen := map[int]bool{}
		for _, n := range tested[1:] {
			if seen[n] {
				t.Fatalf("repeated compact call for %d: %v", n, tested)
			}
			seen[n] = true
		}
	}
}

func TestNativeCompactionExcerptAndFatalError(t *testing.T) {
	raw := json.RawMessage(`[{"role":"user","content":"你好世界🙂"}]`)
	winner, err := compactLargest(t, raw, func(candidate json.RawMessage) (string, error) {
		if strings.Contains(string(candidate), `"text":"界🙂"`) || strings.Contains(string(candidate), `"text":"🙂"`) {
			return string(candidate), nil
		}
		return "", harnessservice.ErrContextLimit
	})
	if err != nil || !strings.Contains(winner, `"text":"界🙂"`) {
		t.Fatalf("winner %q err=%v", winner, err)
	}
	// Eight messages: the whole history overflows, the search over the
	// newest seven succeeds once, and then fails for another reason.
	var eight []map[string]string
	for range 8 {
		eight = append(eight, map[string]string{"role": "user", "content": "message"})
	}
	rows, _ := json.Marshal(eight)
	for _, fatal := range []error{harnessservice.ErrCompactionQuota, context.Canceled, errors.New("connection closed")} {
		probes := 0
		winner, err = compactLargest(t, rows, func(json.RawMessage) (string, error) {
			probes++
			switch probes {
			case 1:
				return "", harnessservice.ErrContextLimit
			case 2:
				return "first success", nil
			}
			return "", fatal
		})
		if winner != "" || err == nil || !strings.Contains(err.Error(), fatal.Error()) || probes != 3 ||
			errors.Is(fatal, harnessservice.ErrCompactionQuota) && !errors.Is(err, fatal) {
			t.Fatalf("masked failure: winner=%q probes=%d err=%v", winner, probes, err)
		}
	}
}
