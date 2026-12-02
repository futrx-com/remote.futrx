package compaction

import (
	"encoding/json"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// unseenNativeContext removes an embedded Remote handoff only when its branch,
// exact receiver bookmark, original provider and actual next user input match.
// Otherwise the complete native snapshot is delivered. Never strip compacted context.
func unseenNativeContext(items json.RawMessage, h conversation.History, recipient harness.ProviderID, first string) json.RawMessage {
	if h.AfterSeq == 0 || first == "" {
		return items
	}
	var rows []json.RawMessage
	if json.Unmarshal(items, &rows) != nil {
		return items
	}
	for i, raw := range rows {
		var row map[string]json.RawMessage
		if json.Unmarshal(raw, &row) != nil {
			continue
		}
		message := row
		if rawMessage, ok := row["message"]; ok {
			message = nil
			if json.Unmarshal(rawMessage, &message) != nil {
				continue
			}
		}
		if string(message["role"]) != `"user"` {
			continue
		}
		content := message["content"]
		var text string
		var blocks []map[string]json.RawMessage
		scalar := json.Unmarshal(content, &text) == nil
		if !scalar {
			if json.Unmarshal(content, &blocks) != nil || len(blocks) == 0 || json.Unmarshal(blocks[0]["text"], &text) != nil {
				continue
			}
		}
		prior, request, ok := harness.SplitHistoryInput(text)
		if !ok || !(request == first || strings.HasSuffix(request, "\n\n"+first)) {
			continue
		}
		if prior.BranchID != h.BranchID || prior.ThroughSeq != h.AfterSeq || len(prior.Records) != 1 {
			continue
		}
		record := prior.Records[0]
		if record.Kind != "handoff_context" || record.Provider != string(recipient) {
			continue
		}
		replacement, _ := json.Marshal(request)
		if !scalar {
			blocks[0]["text"] = replacement
			replacement, _ = json.Marshal(blocks)
		}
		message["content"] = replacement
		if _, ok := row["message"]; ok {
			row["message"], _ = json.Marshal(message)
		}
		rows[i], _ = json.Marshal(row)
		result, _ := json.Marshal(rows[i:])
		return result
	}
	return items
}
