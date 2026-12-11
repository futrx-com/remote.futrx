package service

import (
	"bytes"
	"encoding/json"
	"strings"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
)

// toolLinks collects the tool call and result ids a row holds.
type toolLinks struct {
	calls, results []string
}

// omitToolOutput replaces tool output in a row with a placeholder and
// reports whether it changed the row. The native exporters use Claude
// content blocks, Responses items (Codex and MiniMax), or chat-completion
// messages (Kimi). Keep IDs and error flags so each placeholder is still
// attached to its original call.
func omitToolOutput(row map[string]json.RawMessage, links *toolLinks) bool {
	var id string
	// Remote's checkpoint recovery records keep the call and result IDs in toolCallId.
	switch string(row["kind"]) {
	case `"tool_call"`:
		_ = json.Unmarshal(row["toolCallId"], &id)
		links.calls = append(links.calls, id)
		return false
	case `"tool_result"`:
		_ = json.Unmarshal(row["toolCallId"], &id)
		links.results = append(links.results, id)
		delete(row, "contentRef")
		row["output"] = json.RawMessage(run.OmittedToolOutputJSON)
		return true
	}
	_ = json.Unmarshal(row["call_id"], &id)
	kind := strings.Trim(string(row["type"]), `"`)
	switch {
	case strings.HasSuffix(kind, "_call_output") || kind == "tool_search_output":
		links.results = append(links.results, id)
		delete(row, "tools")
		row["output"] = json.RawMessage(run.OmittedToolOutputJSON)
		return true
	case kind == "mcp_call" && row["output"] != nil:
		row["output"] = json.RawMessage(run.OmittedToolOutputJSON)
		return true
	case kind == "image_generation_call" && row["result"] != nil:
		row["result"] = json.RawMessage(run.OmittedToolOutputJSON)
		return true
	case kind == "function_call" || kind == "custom_tool_call" || kind == "tool_search_call" || kind == "computer_call" || kind == "shell_call" || kind == "apply_patch_call":
		if id != "" {
			links.calls = append(links.calls, id)
		}
	}
	if string(row["role"]) == `"tool"` {
		_ = json.Unmarshal(row["tool_call_id"], &id)
		links.results = append(links.results, id)
		row["content"] = json.RawMessage(run.OmittedToolOutputJSON)
		return true
	}
	var calls []struct{ ID string }
	_ = json.Unmarshal(row["tool_calls"], &calls)
	for _, call := range calls {
		links.calls = append(links.calls, call.ID)
	}
	message := row
	wrapped := row["message"] != nil
	if wrapped {
		// Unmarshalling into an existing map would retain unrelated envelope keys.
		message = nil
		if json.Unmarshal(row["message"], &message) != nil {
			return false
		}
	}
	changed := false
	var blocks []map[string]json.RawMessage
	if json.Unmarshal(message["content"], &blocks) != nil {
		blocks = nil
	}
	// A staged Codex import can span several adjacent text fields.
	if len(blocks) > 1 && bytes.Contains(blocks[0]["text"], []byte(strings.TrimSpace(harnessservice.StagedHistoryPreamble))) {
		var joined strings.Builder
		allText := true
		for _, block := range blocks {
			var part string
			if len(block) != 2 || block["type"] == nil || !bytes.Equal(block["type"], blocks[0]["type"]) || json.Unmarshal(block["text"], &part) != nil {
				allText = false
				break
			}
			joined.WriteString(part)
		}
		if allText {
			if history, ok := reducedHistoryText(joined.String()); ok {
				blocks[0]["text"], _ = json.Marshal(history)
				blocks = blocks[:1]
				changed = true
			}
		}
	}
	for _, block := range blocks {
		switch string(block["type"]) {
		case `"tool_use"`, `"server_tool_use"`:
			if json.Unmarshal(block["id"], &id) == nil {
				links.calls = append(links.calls, id)
			}
		default:
			if block["tool_use_id"] == nil || !strings.HasSuffix(string(block["type"]), `tool_result"`) {
				if rewriteHistoryText(block, "text") {
					changed = true
				}
				continue
			}
			_ = json.Unmarshal(block["tool_use_id"], &id)
			links.results = append(links.results, id)
			block["content"] = json.RawMessage(run.OmittedToolOutputJSON)
			changed = true
		}
	}
	if changed {
		message["content"], _ = json.Marshal(blocks)
	} else {
		changed = rewriteHistoryText(message, "content")
	}
	if changed && wrapped {
		row["message"], _ = json.Marshal(message)
		delete(row, "toolUseResult")
	}
	return changed
}

// rewriteHistoryText reduces a Remote history envelope inside a message
// field. A returning harness may have a previous Remote import quoted inside
// a user message. Only rewrite Remote's structured envelope, never arbitrary
// prose.
func rewriteHistoryText(message map[string]json.RawMessage, key string) bool {
	raw := message[key]
	if !bytes.Contains(raw, []byte("BEGIN_REMOTE_HISTORY")) {
		return false
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return false
	}
	if history, ok := reducedHistoryText(text); ok {
		message[key], _ = json.Marshal(history)
		return true
	}
	return false
}

// reducedHistoryText omits tool output inside a Remote history envelope and
// reports whether it changed.
func reducedHistoryText(text string) (string, bool) {
	body, staged := strings.CutPrefix(text, harnessservice.StagedHistoryPreamble)
	history, prompt, ok := harnessservice.SplitHistoryInput(body)
	if !ok {
		return "", false
	}
	changed := false
	for i := range history.Records {
		record := &history.Records[i]
		switch record.Kind {
		case "tool_result":
			record.Output, record.ContentRef = "tool output omitted", ""
			changed = true
		case "handoff_context":
			var rows []map[string]json.RawMessage
			if json.Unmarshal(record.Data, &rows) != nil {
				continue
			}
			modified := false
			for _, row := range rows {
				if omitToolOutput(row, &toolLinks{}) {
					modified = true
				}
			}
			if modified {
				record.Data, _ = json.Marshal(rows)
				changed = true
			}
		}
	}
	if changed {
		text, _, _ = harnessservice.PromptWithHistory(history, prompt)
		if staged {
			text = harnessservice.StagedHistoryPreamble + text
		}
	}
	return text, changed
}
