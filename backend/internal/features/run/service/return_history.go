package service

import (
	"encoding/json"
	"slices"
	"strings"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// unseenNativeContext removes an embedded Remote handoff only when its branch,
// exact receiver bookmark, original provider and actual next user input match.
// Otherwise the complete native snapshot is delivered. Never strip compacted context.
func unseenNativeContext(items json.RawMessage, h conversation.History, recipient harnessservice.ProviderID, account, first string) json.RawMessage {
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
		staged := strings.HasPrefix(text, harnessservice.StagedHistoryPreamble)
		if staged && !scalar {
			var joined strings.Builder
			valid := true
			for _, block := range blocks {
				var part string
				if len(block) != 2 || string(block["type"]) != `"input_text"` || json.Unmarshal(block["text"], &part) != nil {
					valid = false
					break
				}
				joined.WriteString(part)
			}
			if !valid {
				continue
			}
			text = joined.String()
		}
		prior, request, ok := harnessservice.SplitHistoryInput(strings.TrimPrefix(text, harnessservice.StagedHistoryPreamble))
		if !ok || prior.BranchID != h.BranchID || prior.ThroughSeq != h.AfterSeq || len(prior.Records) != 1 {
			continue
		}
		record := prior.Records[0]
		if record.Kind != "handoff_context" || record.Provider != string(recipient) || record.AccountID != account {
			continue
		}
		if staged {
			if request != "" || !followedByUserPrompt(rows[i+1:], first) {
				continue
			}
			// Only the injected item is known to be redundant. The giver can
			// also have its own instructions or messages on either side of it.
			result, _ := json.Marshal(slices.Delete(rows, i, i+1))
			return result
		}
		if !matchesPrompt(request, first) {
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

// matchesPrompt reports whether actual is the user's first unseen prompt,
// possibly after a skill prefix.
func matchesPrompt(actual, first string) bool {
	return actual == first || strings.HasSuffix(actual, "\n\n"+first)
}

// followedByUserPrompt reports whether the next user message is the first
// unseen prompt. A staged Codex import and the actual request are separate
// native messages. Turn setup can insert instructions between them. Any other
// work breaks the match.
func followedByUserPrompt(rows []json.RawMessage, first string) bool {
	for _, raw := range rows {
		var row struct {
			Type, Role string
			Content    json.RawMessage
		}
		if json.Unmarshal(raw, &row) != nil || row.Type != "" && row.Type != "message" {
			return false
		}
		switch row.Role {
		case "developer", "system":
			continue
		case "user":
			_, text := lastMessageText(raw)
			return matchesPrompt(text, first)
		default:
			return false
		}
	}
	return false
}
