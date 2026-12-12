package tests

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

func TestAllReceiversPreserveNativeContext(t *testing.T) {
	items := json.RawMessage(`[{"type":"additional_tools","tools":[{"name":"inspect"}]},{"role":"developer","content":"project rules"},{"role":"user","content":[{"type":"image","data":"abc"}]},{"role":"user","content":"native summary"}]`)
	history := conversation.History{ThroughSeq: 12, Records: []conversation.Record{{Kind: "handoff_context", Provider: "codex", Seq: 12, Data: items}}}
	// Antigravity, Claude, and Kimi run through the adapter bridge, so their
	// receivers are the providers the catalog builds.
	runtime := buildRuntime(t, true)
	claudeReceiver, ok := runtime.Lookup(service.ProviderClaude).(service.HistoryInputAdapter)
	if !ok {
		t.Fatal("claude takes no history")
	}
	antigravity, ok := runtime.Lookup(service.ProviderAntigravity).(service.HistoryInputAdapter)
	if !ok {
		t.Fatal("antigravity takes no history")
	}
	kimi, ok := runtime.Lookup(service.ProviderKimi).(service.HistoryInputAdapter)
	if !ok {
		t.Fatal("kimi takes no history")
	}
	codexReceiver, ok := runtime.Lookup(service.ProviderCodex).(service.HistoryInputAdapter)
	if !ok {
		t.Fatal("codex takes no history")
	}
	withCodexReceiver, ok := runtime.Lookup("withcodex-minimax").(service.HistoryInputAdapter)
	if !ok {
		t.Fatal("withcodex-minimax takes no history")
	}
	receivers := map[string]service.HistoryInputAdapter{"codex": codexReceiver, "claude": claudeReceiver, "kimi": kimi, "withcodex-minimax": withCodexReceiver, "antigravity": antigravity}
	for name, receiver := range receivers {
		t.Run(name, func(t *testing.T) {
			input, _, err := receiver.HistoryInput(history, "new question")
			if err != nil {
				t.Fatal(err)
			}
			_, rest, ok := strings.Cut(input, "BEGIN_REMOTE_HISTORY\n")
			encoded, question, end := strings.Cut(rest, "\nEND_REMOTE_HISTORY\n\nCurrent user request:\n")
			var got conversation.History
			if !ok || !end || question != "new question" || json.Unmarshal([]byte(encoded), &got) != nil || len(got.Records) != 1 {
				t.Fatal("incorrect input boundary")
			}
			if got.Records[0].Provider != "codex" || !bytes.Equal(got.Records[0].Data, items) {
				t.Fatal("native items were lost or reordered")
			}
		})
	}
}
