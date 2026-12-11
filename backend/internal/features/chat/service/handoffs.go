package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

// ConversationRuntime marks native sessions pending before execution and records
// acceptance independently of terminal output. Implementations must not treat
// a session-created event alone as proof that a prompt was consumed.
type ConversationRuntime interface {
	PrepareRun(context.Context, chat.RunPreparation) (chat.PreparedRun, error)
	RecordRunInput(context.Context, chat.RunReference, string) error
	AcceptRunInput(context.Context, chat.RunReference, chat.InputAcceptance) error
	FinishRun(context.Context, chat.RunReference, chat.RunOutcome) error
}
