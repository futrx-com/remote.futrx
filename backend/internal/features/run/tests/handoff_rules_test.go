package tests

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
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

// A send retried after its receiver failed (out of quota, signed out) reuses
// the giver's compaction of the same state instead of compacting, and
// spending the giver's quota, again; a giver whose state changed, or
// another chat, is compacted anew.
func TestHandoffReusesTheGiversCompactionOnTheNextSend(t *testing.T) {
	giver := &giverAgent{id: harnessservice.ProviderClaude, rows: rulesHistory(t), compacted: json.RawMessage(`[{"type":"compaction","summary":"codeword CRIMSON"}]`)}
	compaction := newGiverCompaction(t, giver, service.CompactionDependencies{Windows: testModelWindow(200)})
	send := func(prepared chat.PreparedRun) {
		t.Helper()
		dst := toReceiver()
		dst.ProjectID = ""
		receiver := &receiverAgent{cfg: harnesscompaction.Config{Tokenizer: func(string) harnesscompaction.TokenCounter { return wordCounter{} }}}
		input, method, err := compaction.NewHandoff(nil).Prepare(context.Background(), prepared, &dst, receiver)
		if err != nil || method != "native_context_v2" || !strings.Contains(input, "codeword CRIMSON") {
			t.Fatalf("handoff = %q, %v", method, err)
		}
	}
	first := fromGiver(giver)
	send(first)
	send(first)
	if len(giver.compacts) != 1 {
		t.Fatalf("the same giver state was compacted %d times", len(giver.compacts))
	}
	later := fromGiver(giver)
	later.Source.Checkpoint = "after another turn"
	send(later)
	other := fromGiver(giver)
	other.ChatID = "other-chat"
	send(other)
	if len(giver.compacts) != 3 {
		t.Fatalf("a changed giver or another chat reused a compaction: %d compactions", len(giver.compacts))
	}
}

// Encoded media in a giver's history reaches the receiver as a note of its
// type and size, not as base64 text that would fill its window: Anthropic
// image blocks, OpenAI data URLs, and Google inline data. Short data and
// everything else are left as they are.
func TestHandoffReplacesInlineMediaWithANote(t *testing.T) {
	image := strings.Repeat("iVBORw0KGgo", 30000)
	rows, err := json.Marshal([]any{
		map[string]any{"role": "user", "content": []any{
			map[string]any{"type": "text", "text": "look at this screenshot"},
			map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": image}},
		}},
		map[string]any{"type": "function_call_output", "call_id": "c1", "output": []any{map[string]any{"type": "input_image", "image_url": "data:image/jpeg;base64," + image}}},
		map[string]any{"role": "user", "parts": []any{map[string]any{"inlineData": map[string]any{"mimeType": "application/pdf", "data": image}}}},
		map[string]any{"role": "assistant", "content": "a short one stays: data:image/png;base64,AAAA", "seq": 9007199254740993},
	})
	if err != nil {
		t.Fatal(err)
	}
	giver := &giverAgent{id: harnessservice.ProviderClaude, rows: rows}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	dst := toReceiver()
	input, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, &receiverAgent{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"look at this screenshot", "[image/png omitted from the handoff: 241 KB]", "[image/jpeg omitted from the handoff: 241 KB]",
		"[application/pdf omitted from the handoff: 241 KB]", "a short one stays: data:image/png;base64,AAAA", "9007199254740993"} {
		if !strings.Contains(input, want) {
			t.Errorf("the handoff lacks %q", want)
		}
	}
	if strings.Contains(input, "iVBORw0KGgo") || len(input) > 10_000 {
		t.Fatalf("encoded media reached the receiver: %d bytes", len(input))
	}
}

// A receiver that rejects every smaller handoff as too long, down to none of
// the history, is reported as such, since the message alone may be what
// does not fit; history that only Remote's own count leaves out is not.
func TestHandoffReportsAReceiverThatKeptRejectingIt(t *testing.T) {
	rows, err := json.Marshal([]map[string]string{{"role": "user", "content": "first"}, {"role": "assistant", "content": "second"}, {"role": "user", "content": "third"}})
	if err != nil {
		t.Fatal(err)
	}
	history := newReduction(t, rows, harnesscompaction.Config{Rules: rulesWith(func(h *harnesscompaction.HandoffRules) { h.ExcerptNewest = false })},
		func(json.RawMessage) (string, string, error) { return "", "", nil })
	for range 10 {
		if _, _, err = history.prepare(); err != nil {
			break
		}
		history.reject()
	}
	if !errors.Is(err, run.ErrHandoffKeptOverflowing) || !errors.Is(err, run.ErrNoHistoryFits) {
		t.Fatalf("after the receiver rejected every candidate: %v", err)
	}
	giver := &giverAgent{id: harnessservice.ProviderAntigravity, rows: rows, compactErr: harnessservice.ErrCompactionUnavailable}
	tight := rulesWith(func(h *harnesscompaction.HandoffRules) { h.ExcerptNewest = false })
	if _, _, err := rulesHandoff(t, giver, harnesscompaction.Config{Rules: tight, MaxMessageBytes: 1}); errors.Is(err, run.ErrHandoffKeptOverflowing) {
		t.Fatalf("a locally measured overflow blamed the receiver: %v", err)
	}
}

// recordedMedia keeps the files a handoff saves for a chat, failing when
// broken.
type recordedMedia struct {
	saved  map[string][]byte
	broken bool
}

// SaveChatFile records data under name and returns where the agent opens it.
func (m *recordedMedia) SaveChatFile(_ context.Context, chatID, name string, data []byte) (string, error) {
	if m.broken {
		return "", errors.New("disk full")
	}
	m.saved[chatID+"/"+name] = data
	return "/workspace/.uploads/" + name, nil
}

// An image taken out of handed-over history is saved in the chat's uploads
// folder, decoded and named after its content, and the note says where, so
// the receiver opens it with its own tool; the same image twice is saved
// once. When it cannot be saved, the note only says what was left out.
func TestHandoffSavesInlineMediaWhereTheReceiverOpensIt(t *testing.T) {
	png := bytes.Repeat([]byte{0x89, 'P', 'N', 'G', 1, 2, 3}, 500)
	encoded := base64.StdEncoding.EncodeToString(png)
	rows, err := json.Marshal([]any{
		map[string]any{"role": "user", "content": []any{map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": encoded}}}},
		map[string]any{"type": "function_call_output", "call_id": "c1", "output": []any{map[string]any{"type": "input_image", "image_url": "data:image/png;base64," + encoded}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(png)
	name := "handoff-" + hex.EncodeToString(sum[:8]) + ".png"
	for _, broken := range []bool{false, true} {
		media := &recordedMedia{saved: map[string][]byte{}, broken: broken}
		giver := &giverAgent{id: harnessservice.ProviderClaude, rows: rows}
		handoff := newGiverCompaction(t, giver, service.CompactionDependencies{Media: media}).NewHandoff(nil)
		dst := toReceiver()
		input, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, &receiverAgent{})
		if err != nil || strings.Contains(input, encoded[:64]) {
			t.Fatalf("broken=%v: %v, or encoded media reached the receiver", broken, err)
		}
		if broken {
			if !strings.Contains(input, "[image/png omitted from the handoff: 3 KB]") || len(media.saved) != 0 {
				t.Fatalf("an unsaved image: %q", input)
			}
			continue
		}
		note := "[image/png, 3 KB, moved out of the handoff to /workspace/.uploads/" + name + "; open that file to see it]"
		if strings.Count(input, note) != 2 || len(media.saved) != 1 || !bytes.Equal(media.saved["abcd/"+name], png) {
			t.Fatalf("saved %d files; input %q", len(media.saved), input)
		}
	}
}

// A receiving model that cannot view images, such as a text-only MiniMax
// model, is given no image files: the note says the image was left out and
// why.
func TestHandoffGivesNoImageFilesToAModelThatCannotViewThem(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1, 2, 3}, 1000))
	rows, err := json.Marshal([]any{map[string]any{"role": "user", "content": []any{map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": encoded}}}}})
	if err != nil {
		t.Fatal(err)
	}
	media := &recordedMedia{saved: map[string][]byte{}}
	giver := &giverAgent{id: harnessservice.ProviderClaude, rows: rows}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{Media: media}).NewHandoff(nil)
	dst := toReceiver()
	dst.Model = "MiniMax-M2.7"
	receiver := &receiverAgent{cfg: harnesscompaction.Config{ViewsImages: func(model string) bool { return model != "MiniMax-M2.7" }}}
	input, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver)
	if err != nil || len(media.saved) != 0 || !strings.Contains(input, "[image/png omitted from the handoff: 2 KB; the receiving model cannot view images]") {
		t.Fatalf("handoff to a text-only model = %v, saved %d: %q", err, len(media.saved), input)
	}
}
