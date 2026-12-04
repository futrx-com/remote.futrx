package compaction

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// Compact only the oldest incoming records in an isolated receiver thread.
// Each successful compact carries its native output into the next batch.
func (h *Handoff) compactIncoming(ctx context.Context, run chat.PreparedRun, dst *harness.RunRequest, unseen json.RawMessage, capacity receiverCapacity) error {
	if capacity.window == 0 {
		return errors.New("cannot budget receiver compaction: the selected model did not report its context window")
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(unseen, &rows); err != nil {
		return err
	}
	groups := historyGroups(rows)
	var summary string
	receiver := chat.NativeSource{Provider: dst.Provider, AccountID: dst.AccountID, Model: dst.Model}
	scratch := harness.RunRequest{
		Provider: dst.Provider, AccountID: dst.AccountID, Model: dst.Model,
		ProjectID: dst.ProjectID, Instructions: dst.Instructions, ConversationID: dst.ConversationID, Cwd: dst.Cwd,
		Preferences: harness.RunPreferences{SandboxPolicy: "readOnly", ApprovalPolicy: "never"},
	}
	for n := (len(groups) + 1) / 2; n > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		scratch.HistoryPrefix = summary + strings.Join(groups[:n], "")
		if !capacity.overBudget(0, scratch.HistoryPrefix) {
			items, err := h.export(ctx, receiver, h.receiver.NewCompactor(scratch).Compact)
			if err == nil {
				summary = string(items) + "\n"
				groups = groups[n:]
				dst.HistoryPrefix = summary + strings.Join(groups, "")
				if !capacity.overBudget(run.ContextTokens, dst.HistoryPrefix+dst.Prompt) {
					return nil
				}
				n = (len(groups) + 1) / 2
				continue
			}
			if !errors.Is(err, harness.ErrContextLimit) {
				return err
			}
		}
		// Retry the same oldest records in a smaller batch. Split a record
		// only when it exceeds a window by itself.
		if n > 1 {
			n = (n + 1) / 2
			continue
		}
		first := groups[0]
		mid := len(first) / 2
		for mid > 0 && !utf8.RuneStart(first[mid]) {
			mid--
		}
		if mid == 0 {
			return errors.New("receiver cannot compact the retained prefix within its context window")
		}
		groups = append([]string{first[:mid], first[mid:]}, groups[1:]...)
	}
	return errors.New("receiver's compacted handoff still exceeds its available context")
}

// Keep Claude's parallel tool calls, results and interleaved attachments in one
// group. Concatenating the groups reproduces every native row in order.
func historyGroups(rows []json.RawMessage) []string {
	var groups []string
	var group strings.Builder
	pending := map[string]bool{}
	for _, row := range rows {
		var item struct {
			Message struct {
				Content []struct {
					Type, ID  string
					ToolUseID string `json:"tool_use_id"`
				}
			}
		}
		if json.Unmarshal(row, &item) == nil {
			for _, block := range item.Message.Content {
				switch block.Type {
				case "tool_use":
					pending[block.ID] = true
				case "tool_result":
					delete(pending, block.ToolUseID)
				}
			}
		}
		group.Write(row)
		group.WriteByte('\n')
		if len(pending) == 0 {
			groups = append(groups, group.String())
			group.Reset()
		}
	}
	if group.Len() > 0 {
		groups = append(groups, group.String())
	}
	return groups
}
