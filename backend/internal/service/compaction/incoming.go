package compaction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// Fold the oldest records in a private receiver thread. Each successful native
// compact replaces just the prefix it consumed. Keep the untouched suffix in
// its original order and never write scratch checkpoints to the chat.
func (h *Handoff) compactIncoming(ctx context.Context, run chat.PreparedRun, dst harness.RunRequest, unseen json.RawMessage, capacity receiverCapacity, historyFor func(json.RawMessage) conversation.History) (json.RawMessage, error) {
	if progress := h.service.deps.Progress; progress != nil {
		finish := progress.BeginHandoffCompaction(run.ChatID, h.source.Provider, dst.Provider)
		defer finish()
	}
	var remaining []json.RawMessage
	if err := json.Unmarshal(unseen, &remaining); err != nil {
		return nil, err
	}
	if capacity.window == 0 {
		return nil, errors.New("cannot budget receiver compaction: the selected model did not report its context window")
	}
	size := func(text string) int64 {
		if capacity.codec != nil {
			if n, err := capacity.codec.Count(text); err == nil {
				return int64(n)
			}
		}
		// Used only after an independently confirmed overflow. A byte per
		// token is a conservative upper bound for an unknown tokenizer.
		return int64(len(text))
	}
	available := capacity.window - run.ContextTokens
	if available <= size(dst.Prompt) {
		return nil, errors.New("the receiver has no space for the handoff alongside the current prompt")
	}
	var summary json.RawMessage
	prefix := func(rows []json.RawMessage) (json.RawMessage, string, error) {
		if summary != nil {
			rows = append([]json.RawMessage{summary}, rows...)
		}
		data, err := json.Marshal(rows)
		if err != nil {
			return nil, "", err
		}
		text, _, err := harness.PromptWithHistory(historyFor(data), "")
		return data, text, err
	}
	for len(remaining) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		all, text, err := prefix(remaining)
		if err != nil {
			return nil, err
		}
		total := size(text + dst.Prompt)
		if summary != nil && total <= available {
			return all, nil
		}
		// Aim to reclaim the overflow while leaving space in the scratch
		// model for its instructions and summary. Model limits can still
		// reject an optimistic estimate; retry a smaller unconsumed prefix.
		target := min(capacity.window/2, max(total-available, capacity.window/4))
		ends := toolGroupEnds(remaining)
		index := sort.Search(len(ends), func(i int) bool {
			_, part, _ := prefix(remaining[:ends[i]])
			return size(part) >= target
		})
		index = min(index, len(ends)-1)
		for {
			end := ends[index]
			_, part, err := prefix(remaining[:end])
			if err != nil {
				return nil, err
			}
			var items json.RawMessage
			if size(part) <= capacity.window {
				items, err = h.compactPrefix(ctx, dst, part)
			} else {
				err = harness.ErrContextLimit
			}
			if errors.Is(err, harness.ErrContextLimit) {
				if index > 0 {
					index = (index - 1) / 2
					continue
				}
				// An individual historical message can be larger than an entire
				// model window. Split its text losslessly, at UTF-8 boundaries.
				if end == 1 {
					fragments, ok := splitRecord(remaining[0])
					if ok {
						remaining = append(fragments, remaining[1:]...)
						break
					}
				}
				return nil, fmt.Errorf("receiver cannot compact the oldest tool group: %w", err)
			}
			if err != nil {
				return nil, err
			}
			summary, err = json.Marshal(struct {
				Provider harness.ProviderID `json:"compactedBy"`
				Items    json.RawMessage    `json:"nativeContext"`
			}{dst.Provider, items})
			if err != nil {
				return nil, err
			}
			remaining = remaining[end:]
			break
		}
	}
	result, text, err := prefix(nil)
	if err == nil && size(text+dst.Prompt) > available {
		return nil, errors.New("receiver's native compacted history still exceeds its available context")
	}
	return result, err
}

func (h *Handoff) compactPrefix(ctx context.Context, dst harness.RunRequest, prefix string) (json.RawMessage, error) {
	src := chat.NativeSource{Provider: dst.Provider, AccountID: dst.AccountID, Model: dst.Model}
	var observe func(harness.Event)
	if h.usage != nil {
		observe = h.usage(ctx, src)
	}
	var overflow bool
	items, err := readExport(ctx, src, func(ctx context.Context, emit func(harness.Event)) error {
		return h.receiver.ImportHistory(ctx, harness.RunRequest{
			Provider: dst.Provider, AccountID: dst.AccountID, Model: dst.Model, ProjectID: dst.ProjectID,
			ProjectSlug: dst.ProjectSlug, ConversationID: dst.ConversationID, Cwd: dst.Cwd,
			ContextOperation: harness.CompactContext, HistoryPrefix: prefix,
			Preferences: harness.RunPreferences{SandboxPolicy: "readOnly", ApprovalPolicy: "never"},
		}, func(event harness.Event) {
			if (event.Type == harness.EventRunFailed || event.Type == harness.EventError && event.Status != "retrying") && NativeLimit(event) {
				overflow = true
			}
			emit(event)
		})
	}, observe)
	if err != nil && overflow && ctx.Err() == nil {
		return nil, harness.ErrContextLimit
	}
	return items, err
}

// Claude can interleave parallel tool calls and results with other records.
// Only offer cuts where every call in the group has its recorded result.
func toolGroupEnds(rows []json.RawMessage) []int {
	open := map[string]bool{}
	var ends []int
	for i, row := range rows {
		var item struct {
			Message struct {
				Content []struct {
					Type, ID  string
					ToolUseID string `json:"tool_use_id"`
				}
			}
		}
		if json.Unmarshal(row, &item) == nil {
			for _, b := range item.Message.Content {
				switch b.Type {
				case "tool_use":
					open[b.ID] = true
				case "tool_result":
					delete(open, b.ToolUseID)
				}
			}
		}
		if len(open) == 0 || i+1 == len(rows) {
			ends = append(ends, i+1)
		}
	}
	return ends
}

func splitRecord(row json.RawMessage) ([]json.RawMessage, bool) {
	var fragment struct {
		Text string `json:"remoteHistoryFragment"`
	}
	text := string(row)
	if json.Unmarshal(row, &fragment) == nil && fragment.Text != "" {
		text = fragment.Text
	}
	mid := len(text) / 2
	for mid > 0 && !utf8.RuneStart(text[mid]) {
		mid--
	}
	if mid == 0 {
		return nil, false
	}
	var out []json.RawMessage
	for _, part := range []string{text[:mid], text[mid:]} {
		fragment.Text = part
		raw, _ := json.Marshal(fragment)
		out = append(out, raw)
	}
	return out, true
}
