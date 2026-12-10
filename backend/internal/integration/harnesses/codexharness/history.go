package codexharness

import (
	"unicode/utf8"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// The pinned app-server enforces this character count across all text items
// in turn/start, independently of the chosen model's token window.
const maxTurnInputChars = 1 << 20

func HistoryInput(history conversation.History, prompt string) (string, string, error) {
	input, method, err := harness.PromptWithHistory(history, prompt)
	if err == nil && len(input) > maxTurnInputChars && utf8.RuneCountInString(input) > maxTurnInputChars {
		return "", "", harness.ErrPromptTransportLimit
	}
	return input, method, err
}
