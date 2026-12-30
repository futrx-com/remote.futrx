package service

import (
	"encoding/json"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/usage"
)

// RunEvent is what the prompt service hands over when an agent run ends. It
// carries the raw provider usage blob so the ledger, not the prompt service,
// owns the token/cost vocabulary.
type RunEvent struct {
	Private              bool
	At                   int64
	ChatID               string
	ProjectID            string
	RunID                string
	UserEmail            string
	ApplicationID        string
	ApplicationRequestID string
	Provider             string
	Model                string
	Usage                json.RawMessage
	Scheduled            bool
}

// RecordQuery pages the raw ledger, newest first.
type RecordQuery struct {
	From      int64
	To        int64
	ProjectID string
	ChatID    string
	Limit     int
	Cursor    string
}

// RecordPage is one page of raw records, newest first.
type RecordPage struct {
	Records    []usage.Record `json:"records"`
	NextCursor string         `json:"nextCursor,omitempty"`
}

// dayKey renders a UTC millisecond timestamp as the ISO date used for
// per-day buckets.
func dayKey(at int64) string {
	return time.UnixMilli(at).UTC().Format("2006-01-02")
}

// matchesFilter reports whether a record belongs to the requested project
// and chat; an empty filter matches everything.
func matchesFilter(record usage.Record, projectID, chatID string) bool {
	if projectID != "" && record.ProjectID != projectID {
		return false
	}
	if chatID != "" && record.ChatID != chatID {
		return false
	}
	return true
}
