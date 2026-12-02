package harness

import (
	"encoding/json"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// UnseenNativeContext removes an embedded Remote handoff only when its branch,
// exact receiver bookmark, original provider and actual next user input match.
// Otherwise the complete native snapshot is delivered. Never strip compacted context.
func UnseenNativeContext(items json.RawMessage, h conversation.History, recipient ProviderID, first string) json.RawMessage {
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
		body, found := strings.CutPrefix(text, historyPreamble)
		if !found {
			continue
		}
		blob, request, found := strings.Cut(body, currentRequestMarker)
		if !found || !(request == first || strings.HasSuffix(request, "\n\n"+first)) {
			continue
		}
		var prior conversation.History
		if json.Unmarshal([]byte(blob), &prior) != nil || prior.BranchID != h.BranchID || prior.ThroughSeq != h.AfterSeq || len(prior.Records) != 1 || prior.Records[0].Kind != "handoff_context" || prior.Records[0].Provider != string(recipient) {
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
