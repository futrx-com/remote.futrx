package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

// HistoryVersionSource names the chat's active branch, which changes when a
// rewind replaces it.
type HistoryVersionSource interface {
	HistoryVersion(context.Context, chat.ID) (string, error)
}
