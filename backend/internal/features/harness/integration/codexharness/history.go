package codexharness

import (
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// HistoryInput formats prior conversation history and the new prompt as one
// turn input with the shared history envelope, returning the input and its
// delivery method. It fails with ErrPromptTransportLimit when the input
// exceeds the app server's turn/start character limit.
func HistoryInput(history conversation.History, prompt string) (string, string, error) {
	input, method, err := service.PromptWithHistory(history, prompt)
	if err == nil && len(input) > maxTurnInputChars && utf8.RuneCountInString(input) > maxTurnInputChars {
		return "", "", service.ErrPromptTransportLimit
	}
	return input, method, err
}
