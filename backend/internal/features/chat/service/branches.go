package service

import "context"

// HistoryVersionSource names the chat's active branch, which changes when a
// rewind replaces it.
type HistoryVersionSource interface {
	HistoryVersion(context.Context, ID) (string, error)
}
