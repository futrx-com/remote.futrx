package storage

import (
	"strconv"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

// transcriptItemMode is how an event combines with earlier events of its
// item: chat.TranscriptItemSingle, TranscriptItemReplace, or
// TranscriptItemAppend.
type transcriptItemMode uint8

// transcriptItemIdentity returns the transcript item an event belongs to, how
// it combines with the item's earlier events, and whether the transcript
// shows it.
func transcriptItemIdentity(event chat.Event, ordinal int64) (string, transcriptItemMode, bool) {
	switch event.Type {
	case "system":
		switch event.Subtype {
		case "background_task":
			if event.ID != "" {
				return "background:" + event.ID, chat.TranscriptItemReplace, true
			}
		case "background_wait":
			return "background-wait", chat.TranscriptItemSingle, true
		}
		return "", chat.TranscriptItemSingle, false
	case "provider_event", "usage_update", "session", "sync", "permission_request":
		return "", chat.TranscriptItemSingle, false
	case "collaboration":
		if event.Name == "wait" {
			return "", chat.TranscriptItemSingle, false
		}
		if event.ID != "" {
			return "collaboration:" + event.ID, chat.TranscriptItemReplace, true
		}
	case "turn_status":
		return "turn-status", chat.TranscriptItemReplace, true
	case "tool_use_start", "tool_use_end":
		if event.ID != "" {
			return "tool:" + event.ID, chat.TranscriptItemAppend, true
		}
	case "interaction_request", "interaction_resolved":
		if event.ID != "" {
			return "interaction:" + event.ID, chat.TranscriptItemAppend, true
		}
	}
	return "event:" + strconv.FormatInt(ordinal, 10), chat.TranscriptItemSingle, true
}

// utf8Prefix returns value cut to at most limit bytes at a rune boundary, or
// all of it when limit is not positive.
func utf8Prefix(value string, limit int) string {
	if limit <= 0 || len(value) <= limit {
		return value
	}
	end := limit
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}
