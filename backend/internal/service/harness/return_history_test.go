package harness

import (
	"bytes"
	"encoding/json"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"testing"
)

func TestReturnHistoryElidesOnlyVerifiedReceiverPrefix(t *testing.T) {
	old := conversation.History{BranchID: "branch", ThroughSeq: 22, Records: []conversation.Record{{Kind: "handoff_context", Provider: "codex", Data: json.RawMessage(`[{"role":"user","content":"previously delivered"}]`)}}}
	wrapped, _, err := PromptWithHistory(old, "/scheduled-tasks\n\ndelete task")
	if err != nil {
		t.Fatal(err)
	}
	after := conversation.History{BranchID: "branch", AfterSeq: 22, ThroughSeq: 35}
	for _, row := range []any{
		map[string]any{"message": map[string]any{"role": "user", "content": wrapped}},
		map[string]any{"role": "user", "content": []any{map[string]string{"type": "input_text", "text": wrapped}, map[string]string{"type": "image", "url": "attachment"}}},
	} {
		items, _ := json.Marshal([]any{map[string]string{"role": "assistant", "content": "previously delivered"}, row, map[string]string{"role": "assistant", "content": "404"}})
		result := UnseenNativeContext(items, after, ProviderCodex, "delete task")
		if bytes.Contains(result, []byte("previously delivered")) || bytes.Count(result, []byte("delete task")) != 1 || !bytes.Contains(result, []byte("404")) {
			t.Fatal("lost unseen content or repeated the prefix")
		}
		if bytes.Contains(items, []byte("image")) && !bytes.Contains(result, []byte("attachment")) {
			t.Fatal("dropped attachment from new user input")
		}
		for _, history := range []conversation.History{{BranchID: "branch"}, {BranchID: "other", AfterSeq: 22}, {BranchID: "branch", AfterSeq: 21}} {
			if !bytes.Equal(UnseenNativeContext(items, history, ProviderCodex, "delete task"), items) {
				t.Fatal("unverified overlap removed")
			}
		}
		if !bytes.Equal(UnseenNativeContext(items, after, ProviderClaude, "delete task"), items) || !bytes.Equal(UnseenNativeContext(items, after, ProviderCodex, "other question"), items) {
			t.Fatal("unverified sender or user input")
		}
	}
}
