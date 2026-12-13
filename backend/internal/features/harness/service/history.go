package service

import (
	"encoding/json"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// HistoryInputAdapter is implemented by each harness integration. Formatting
// input is a pure operation; the prompt service records the exact result before
// launching the harness. No adapter reads the database or rewrites native files.
type HistoryInputAdapter interface {
	HistoryInput(conversation.History, string) (string, string, error)
}

// PromptWithHistory is a common formatter for adapters whose supported native
// interface accepts new prompts but no arbitrary foreign history import. The
// complete range is represented, with origin and tool/result links preserved.
// JSON escaping keeps record content from being mistaken for our delimiters.
func PromptWithHistory(history conversation.History, prompt string) (string, string, error) {
	if len(history.Records) == 0 {
		return prompt, PromptContextDelivery, nil
	}
	data, err := json.Marshal(history)
	if err != nil {
		return "", "", err
	}
	var out strings.Builder
	out.WriteString(historyPreamble)
	out.Write(data)
	out.WriteString(currentRequestMarker)
	out.WriteString(prompt)
	return out.String(), PromptContextDelivery, nil
}

// SplitHistoryInput decodes only envelopes written by PromptWithHistory.
func SplitHistoryInput(input string) (conversation.History, string, bool) {
	var history conversation.History
	body, ok := strings.CutPrefix(input, historyPreamble)
	if !ok {
		return history, "", false
	}
	raw, current, ok := strings.Cut(body, currentRequestMarker)
	if !ok || json.Unmarshal([]byte(raw), &history) != nil {
		return history, "", false
	}
	return history, current, true
}
