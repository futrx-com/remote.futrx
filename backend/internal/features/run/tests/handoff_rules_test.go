package tests

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

// rulesWords returns n filler words.
func rulesWords(n int) string {
	return strings.TrimSpace(strings.Repeat("filler ", n))
}

// rulesHistory is a giver's history far larger than a 200-word receiver: a
// first message stating the codeword among 500 filler words, a tool call
// whose output is 300 words, and the newest turn.
func rulesHistory(t *testing.T) json.RawMessage {
	t.Helper()
	rows, err := json.Marshal([]map[string]string{
		{"role": "user", "content": "Remember codeword CRIMSON. " + rulesWords(500)},
		{"type": "function_call", "call_id": "c1", "name": "read_log"},
		{"type": "function_call_output", "call_id": "c1", "output": "LOGLINE " + rulesWords(300)},
		{"role": "user", "content": "newest turn"},
		{"role": "assistant", "content": "newest reply"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// rulesHandoff hands giver's history to a receiver outside a project with a
// 200-word window, counted word by word, following rules (the defaults when zero), and
// returns the receiver's input and delivery method.
func rulesHandoff(t *testing.T, giver *giverAgent, cfg harnesscompaction.Config) (string, string, error) {
	t.Helper()
	cfg.Tokenizer = func(string) harnesscompaction.TokenCounter { return wordCounter{} }
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{Windows: testModelWindow(200)}).NewHandoff(nil)
	dst := toReceiver()
	dst.ProjectID = ""
	return handoff.Prepare(context.Background(), fromGiver(giver), &dst, &receiverAgent{cfg: cfg})
}

// rulesWith returns the default rules changed by edit.
func rulesWith(edit func(*harnesscompaction.HandoffRules)) harnesscompaction.Rules {
	rules := harnesscompaction.DefaultRules()
	edit(&rules.Handoff)
	return rules
}

// A giver's history far larger than the receiver's window is compacted by
// the giver's CLI first, and the receiver gets the summary, not the history.
func TestHandoffTooLargeForTheReceiverIsCompactedByTheGiver(t *testing.T) {
	giver := &giverAgent{id: harnessservice.ProviderClaude, rows: rulesHistory(t), compacted: json.RawMessage(`[{"type":"compaction","summary":"codeword CRIMSON, newest turn"}]`)}
	input, method, err := rulesHandoff(t, giver, harnesscompaction.Config{})
	if err != nil || method != "native_context_v2" || !strings.Contains(input, "codeword CRIMSON, newest turn") || strings.Contains(input, "filler") {
		t.Fatalf("handoff = %q, %v: %.200q", method, err, input)
	}
	if len(giver.compacts) != 1 {
		t.Fatalf("giver compacted %d times", len(giver.compacts))
	}
}

// When the giver cannot compact, the oldest history is trimmed, whole turns
// at a time: the newest turn and the tool call survive, with the call's
// output dropped, while the first message, too large to keep, is lost. With
// tool output kept, the tool turn no longer fits either.
func TestHandoffTooLargeAGiverCannotCompactIsTrimmed(t *testing.T) {
	giver := &giverAgent{id: harnessservice.ProviderAntigravity, rows: rulesHistory(t), compactErr: harnessservice.ErrCompactionUnavailable}
	input, method, err := rulesHandoff(t, giver, harnesscompaction.Config{})
	if err != nil || method != "native_context_reduced" || !strings.Contains(input, "newest turn") || !strings.Contains(input, "read_log") ||
		strings.Contains(input, "LOGLINE") || strings.Contains(input, "CRIMSON") {
		t.Fatalf("trimmed handoff = %q, %v: %q", method, err, input)
	}
	keepOutput := rulesWith(func(h *harnesscompaction.HandoffRules) { h.OmitToolOutput = false })
	input, _, err = rulesHandoff(t, giver, harnesscompaction.Config{Rules: keepOutput})
	if err != nil || !strings.Contains(input, "newest turn") || strings.Contains(input, "read_log") || strings.Contains(input, "LOGLINE") {
		t.Fatalf("trim keeping tool output = %v: %q", err, input)
	}
}

// The receiver's rules order the fallbacks: with trimming alone the giver is
// never asked to compact; with only giver compaction, a summary that still
// does not fit is not handed over at all.
func TestHandoffFallbacksFollowTheReceiversRules(t *testing.T) {
	giver := &giverAgent{id: harnessservice.ProviderClaude, rows: rulesHistory(t), compacted: json.RawMessage(`[{"type":"compaction","summary":"short"}]`)}
	trimOnly := rulesWith(func(h *harnesscompaction.HandoffRules) {
		h.Fallbacks = []harnesscompaction.HandoffFallback{harnesscompaction.FallbackTrim}
	})
	if _, method, err := rulesHandoff(t, giver, harnesscompaction.Config{Rules: trimOnly}); err != nil || method != "native_context_reduced" || len(giver.compacts) != 0 {
		t.Fatalf("trim only = %q, %v after %d compactions", method, err, len(giver.compacts))
	}
	bloated := &giverAgent{id: harnessservice.ProviderClaude, rows: rulesHistory(t), compacted: json.RawMessage(`[{"type":"compaction","summary":"` + rulesWords(400) + `"}]`)}
	compactOnly := rulesWith(func(h *harnesscompaction.HandoffRules) {
		h.Fallbacks = []harnesscompaction.HandoffFallback{harnesscompaction.FallbackCompactGiver}
	})
	if _, _, err := rulesHandoff(t, bloated, harnesscompaction.Config{Rules: compactOnly}); !errors.Is(err, run.ErrNoHistoryFits) || len(bloated.compacts) != 1 {
		t.Fatalf("compact only with a summary too large = %v after %d compactions", err, len(bloated.compacts))
	}
}

// A newest message larger than the whole window is handed over as its end
// when the rules keep an excerpt, and not at all when they do not.
func TestHandoffExcerptOfAnOversizedNewestMessage(t *testing.T) {
	rows, err := json.Marshal([]map[string]string{{"role": "user", "content": rulesWords(400) + " TAIL-MARKER"}})
	if err != nil {
		t.Fatal(err)
	}
	giver := &giverAgent{id: harnessservice.ProviderAntigravity, rows: rows, compactErr: harnessservice.ErrCompactionUnavailable}
	input, _, err := rulesHandoff(t, giver, harnesscompaction.Config{})
	if err != nil || !strings.Contains(input, "history_excerpt") || !strings.Contains(input, "TAIL-MARKER") {
		t.Fatalf("excerpt = %v: %.200q", err, input)
	}
	noExcerpt := rulesWith(func(h *harnesscompaction.HandoffRules) { h.ExcerptNewest = false })
	if _, _, err := rulesHandoff(t, giver, harnesscompaction.Config{Rules: noExcerpt}); !errors.Is(err, run.ErrNoHistoryFits) {
		t.Fatalf("no excerpt = %v", err)
	}
}

// A receiver that compacts incoming history on a trial session, but finds
// none of it fits, falls through to trimming rather than failing.
func TestHandoffFallsThroughFromReceiverCompactionToTrimming(t *testing.T) {
	giver := &giverAgent{id: harnessservice.ProviderAntigravity, rows: rulesHistory(t), compactErr: harnessservice.ErrCompactionUnavailable}
	probes := 0
	probe := func(context.Context, harnessservice.RunRequest, func(harnessservice.Event)) error {
		probes++
		return harnessservice.ErrContextLimit
	}
	input, method, err := rulesHandoff(t, giver, harnesscompaction.Config{ProbeIncoming: probe})
	if err != nil || method != "native_context_reduced" || !strings.Contains(input, "newest turn") || probes == 0 {
		t.Fatalf("after %d failed receiver compactions = %q, %v", probes, method, err)
	}
}

// A receiver whose CLI takes at most so many bytes in one message, such as
// agy, gets history trimmed to fit, even when its window is unknown.
func TestHandoffOverTheReceiversMessageLimitIsTrimmed(t *testing.T) {
	giver := &giverAgent{id: harnessservice.ProviderClaude, rows: rulesHistory(t), compactErr: harnessservice.ErrCompactionUnavailable}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	dst := toReceiver()
	input, method, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, &receiverAgent{cfg: harnesscompaction.Config{MaxMessageBytes: 2000}})
	if err != nil || method != "native_context_reduced" || len(input) > 2000 || !strings.Contains(input, "newest turn") || strings.Contains(input, "CRIMSON") {
		t.Fatalf("handoff = %q, %v: %d bytes", method, err, len(input))
	}
}
