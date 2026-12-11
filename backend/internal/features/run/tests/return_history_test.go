package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// unseenNativeContext hands items, a giver's native export, to recipient's
// account on the branch of history, whose first unseen prompt is first, and
// returns the native context the recipient is offered.
func unseenNativeContext(t *testing.T, items json.RawMessage, history conversation.History, recipient harnessservice.ProviderID, account, first string) json.RawMessage {
	t.Helper()
	giver := &giverAgent{id: harnessservice.ProviderKimi, rows: items}
	prepared := fromGiver(giver)
	prepared.History, prepared.FirstUnseenPrompt = history, first
	receiver := &receiverAgent{}
	dst := harnessservice.RunRequest{Provider: recipient, AccountID: account, Prompt: first}
	if _, _, err := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil).Prepare(context.Background(), prepared, &dst, receiver); err != nil {
		t.Fatal(err)
	}
	return handoffData(receiver.offered[1])
}

func TestReturnHistoryElidesOnlyVerifiedReceiverPrefix(t *testing.T) {
	old := conversation.History{BranchID: "branch", ThroughSeq: 22, Records: []conversation.Record{{Kind: "handoff_context", Provider: "codex", Data: json.RawMessage(`[{"role":"user","content":"previously delivered"}]`)}}}
	wrapped, _, err := harnessservice.PromptWithHistory(old, "/scheduled-tasks\n\ndelete task")
	if err != nil {
		t.Fatal(err)
	}
	after := conversation.History{BranchID: "branch", AfterSeq: 22, ThroughSeq: 35}
	for _, row := range []any{
		map[string]any{"message": map[string]any{"role": "user", "content": wrapped}},
		map[string]any{"role": "user", "content": []any{map[string]string{"type": "input_text", "text": wrapped}, map[string]string{"type": "image", "url": "attachment"}}},
	} {
		items, _ := json.Marshal([]any{map[string]string{"role": "assistant", "content": "previously delivered"}, row, map[string]string{"role": "assistant", "content": "404"}})
		result := unseenNativeContext(t, items, after, harnessservice.ProviderCodex, "", "delete task")
		if bytes.Contains(result, []byte("previously delivered")) || bytes.Count(result, []byte("delete task")) != 1 || !bytes.Contains(result, []byte("404")) {
			t.Fatal("lost unseen content or repeated the prefix")
		}
		if bytes.Contains(items, []byte("image")) && !bytes.Contains(result, []byte("attachment")) {
			t.Fatal("dropped attachment from new user input")
		}
		for _, history := range []conversation.History{{BranchID: "branch"}, {BranchID: "other", AfterSeq: 22}, {BranchID: "branch", AfterSeq: 21}} {
			if !bytes.Equal(unseenNativeContext(t, items, history, harnessservice.ProviderCodex, "", "delete task"), items) {
				t.Fatal("unverified overlap removed")
			}
		}
		if !bytes.Equal(unseenNativeContext(t, items, after, harnessservice.ProviderClaude, "", "delete task"), items) || !bytes.Equal(unseenNativeContext(t, items, after, harnessservice.ProviderCodex, "", "other question"), items) {
			t.Fatal("unverified sender or user input")
		}
	}
}

func TestReturningReceiverRecognizesStagedHistory(t *testing.T) {
	prior := conversation.History{BranchID: "branch", ThroughSeq: 22, Records: []conversation.Record{{Kind: "handoff_context", Provider: "claude", AccountID: "original", Data: json.RawMessage(`[{"role":"user","content":"old prefix"}]`)}}}
	envelope, _, err := harnessservice.PromptWithHistory(prior, "")
	if err != nil {
		t.Fatal(err)
	}
	text := harnessservice.StagedHistoryPreamble + envelope
	textBlocks := []map[string]string{{"type": "input_text", "text": text[:len(text)/2]}, {"type": "input_text", "text": text[len(text)/2:]}}
	after := conversation.History{BranchID: "branch", AfterSeq: 22, ThroughSeq: 40}
	user := map[string]any{"type": "message", "role": "user", "content": []map[string]string{{"type": "input_text", "text": "actual turn"}, {"type": "input_image", "image_url": "retained-image"}}}
	for _, content := range []any{text, textBlocks} {
		stage := map[string]any{"type": "message", "role": "user", "content": content}
		items, _ := json.Marshal([]any{map[string]string{"role": "developer", "content": "giver instructions"}, stage, map[string]string{"role": "developer", "content": "turn setup"}, user, map[string]string{"role": "assistant", "content": "new answer"}})
		got := unseenNativeContext(t, items, after, harnessservice.ProviderClaude, "original", "actual turn")
		if bytes.Contains(got, []byte("old prefix")) || !bytes.Contains(got, []byte("retained-image")) || !bytes.Contains(got, []byte("new answer")) || !bytes.Contains(got, []byte("turn setup")) || !bytes.Contains(got, []byte("giver instructions")) || bytes.Count(got, []byte("actual turn")) != 1 {
			t.Fatalf("wrong staged return: %s", got)
		}
		for _, mutation := range []struct {
			history        conversation.History
			account, first string
		}{
			{after, "other", "actual turn"}, {after, "original", "different turn"}, {conversation.History{BranchID: "fork", AfterSeq: 22}, "original", "actual turn"}, {conversation.History{BranchID: "branch", AfterSeq: 23}, "original", "actual turn"},
		} {
			if !bytes.Equal(unseenNativeContext(t, items, mutation.history, harnessservice.ProviderClaude, mutation.account, mutation.first), items) {
				t.Fatal("stripped an unverified staged prefix")
			}
		}
		withWork, _ := json.Marshal([]any{stage, map[string]string{"type": "function_call", "name": "intervening"}, user})
		if !bytes.Equal(unseenNativeContext(t, withWork, after, harnessservice.ProviderClaude, "original", "actual turn"), withWork) {
			t.Fatal("stripped intervening work")
		}
	}
}
