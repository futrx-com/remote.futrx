package service

import (
	"cmp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

// ChatSearchHit is a match found by searching across chats.
type ChatSearchHit struct {
	ChatID chat.ID `json:"chatId"`
	chat.SearchHit
}

// ChatSearchCursor continues a cross-chat search after its last hit. Hits are
// ordered by time, then chat, then sequence, all descending.
type ChatSearchCursor struct {
	T        int64
	ChatID   chat.ID
	StartSeq int64
}

// ParseChatSearchCursor reads "<t>:<chatId>:<startSeq>"; empty is the start.
func ParseChatSearchCursor(raw string) (ChatSearchCursor, error) {
	if raw == "" {
		return ChatSearchCursor{}, nil
	}
	parts := strings.Split(raw, ":")
	if len(parts) != 3 {
		return ChatSearchCursor{}, chat.ErrInvalidSearchCursor
	}
	t, errT := strconv.ParseInt(parts[0], 10, 64)
	seq, errSeq := strconv.ParseInt(parts[2], 10, 64)
	if errT != nil || errSeq != nil || t <= 0 || !chat.ValidID(chat.ID(parts[1])) {
		return ChatSearchCursor{}, chat.ErrInvalidSearchCursor
	}
	return ChatSearchCursor{T: t, ChatID: chat.ID(parts[1]), StartSeq: seq}, nil
}

// compare orders positions newest first, using chat and sequence to settle ties.
func (c ChatSearchCursor) compare(other ChatSearchCursor) int {
	if order := cmp.Compare(other.T, c.T); order != 0 {
		return order
	}
	if order := cmp.Compare(other.ChatID, c.ChatID); order != 0 {
		return order
	}
	return cmp.Compare(other.StartSeq, c.StartSeq)
}

// position is the hit as a cursor.
func (h ChatSearchHit) position() ChatSearchCursor {
	return ChatSearchCursor{T: h.T, ChatID: h.ChatID, StartSeq: h.StartSeq}
}

// normalizeSearchRequest trims query, refuses one over 512 characters, and
// bounds limit to 1..100, 50 when unset.
func normalizeSearchRequest(query string, limit int) (string, int, error) {
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) > 512 {
		return "", 0, chat.ErrInvalidSearch
	}
	if limit <= 0 {
		limit = 50
	}
	return query, min(limit, 100), nil
}
