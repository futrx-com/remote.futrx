package storage

import (
	"sort"
	"strconv"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
)

// transcriptItem is one item of a transcript page: its turn, its sequence
// range, and the events it shows.
type transcriptItem struct {
	turnOrdinal  int64
	turnID       string
	turnStart    int64
	startSeq     int64
	endSeq       int64
	payload      []service.Event
	payloadBytes int
}

// transcriptPageBuffer owns the budget and selected items for one reverse read.
// It assembles already bounded event previews in display order.
type transcriptPageBuffer struct {
	turnLimit int
	byteLimit int
	usedBytes int
	hasMore   bool
	items     []transcriptItem
	turns     map[int64]struct{}
}

// newTranscriptPageBuffer returns a buffer for a page of at most turnLimit
// turns and byteLimit bytes.
func newTranscriptPageBuffer(turnLimit, byteLimit int) *transcriptPageBuffer {
	return &transcriptPageBuffer{
		turnLimit: turnLimit,
		byteLimit: byteLimit,
		items:     make([]transcriptItem, 0, 64),
		turns:     make(map[int64]struct{}, turnLimit),
	}
}

// appendItem adds item unless it would start a turn past the turn limit or,
// after the first item, go over the byte budget; then it marks the page as
// having more and reports false.
func (buffer *transcriptPageBuffer) appendItem(item transcriptItem) bool {
	_, knownTurn := buffer.turns[item.turnOrdinal]
	if (!knownTurn && len(buffer.turns) == buffer.turnLimit) ||
		(len(buffer.items) > 0 && buffer.usedBytes+item.payloadBytes > buffer.byteLimit) {
		buffer.hasMore = true
		return false
	}

	buffer.items = append(buffer.items, item)
	buffer.turns[item.turnOrdinal] = struct{}{}
	buffer.usedBytes += item.payloadBytes
	return true
}

// page returns the buffered items as turns in display order, with the cursor
// of the page before.
func (buffer *transcriptPageBuffer) page(lastSeq int64) service.TranscriptPage {
	for left, right := 0, len(buffer.items)-1; left < right; left, right = left+1, right-1 {
		buffer.items[left], buffer.items[right] = buffer.items[right], buffer.items[left]
	}
	turns := make([]service.TranscriptTurn, 0, len(buffer.turns))
	var lastTurnOrdinal int64 = -1
	for _, item := range buffer.items {
		last := len(turns) - 1
		if last < 0 || lastTurnOrdinal != item.turnOrdinal {
			turns = append(turns, service.TranscriptTurn{
				ID:       transcriptTurnID(item),
				StartSeq: item.startSeq,
				EndSeq:   item.endSeq,
				Events:   append([]service.Event(nil), item.payload...),
			})
			lastTurnOrdinal = item.turnOrdinal
			continue
		}
		if item.endSeq > turns[last].EndSeq {
			turns[last].EndSeq = item.endSeq
		}
		turns[last].Events = append(turns[last].Events, item.payload...)
	}
	for index := range turns {
		sort.SliceStable(turns[index].Events, func(left, right int) bool {
			return turns[index].Events[left].Seq < turns[index].Events[right].Seq
		})
	}

	var nextBefore int64
	if buffer.hasMore && len(buffer.items) > 0 {
		nextBefore = buffer.items[0].startSeq
	}
	return service.TranscriptPage{
		Turns:      turns,
		NextBefore: nextBefore,
		LastSeq:    lastSeq,
		HasMore:    buffer.hasMore,
	}
}

// transcriptTurnID returns the item's turn ID, or one made from its start for
// a legacy turn without one.
func transcriptTurnID(item transcriptItem) string {
	if item.turnID != "" {
		return item.turnID
	}
	return "legacy-" + strconv.FormatInt(item.turnStart, 10)
}
