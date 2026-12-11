package service

import (
	"strconv"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

// transcriptPageAssembler builds a transcript page from events in storage
// order, keeping the newest limit turns before beforeSeq.
type transcriptPageAssembler struct {
	beforeSeq int64
	limit     int
	lastSeq   int64
	hasMore   bool
	turns     []chat.TranscriptTurn
	current   transcriptTurnBuffer
}

// transcriptTurnBuffer collects the events of the turn being read.
type transcriptTurnBuffer struct {
	id       string
	startSeq int64
	endSeq   int64
	hasUser  bool
	events   []chat.Event
}

// newTranscriptPageAssembler returns an assembler for query: at most
// MaxChatTranscriptTurnLimit turns, DefaultChatTranscriptTurnLimit when unset.
func newTranscriptPageAssembler(query chat.TranscriptPageQuery) *transcriptPageAssembler {
	limit := query.Limit
	if limit <= 0 {
		limit = configconstants.DefaultChatTranscriptTurnLimit
	}
	if limit > configconstants.MaxChatTranscriptTurnLimit {
		limit = configconstants.MaxChatTranscriptTurnLimit
	}
	return &transcriptPageAssembler{
		beforeSeq: query.BeforeSeq,
		limit:     limit,
		turns:     make([]chat.TranscriptTurn, 0, limit),
	}
}

// visit adds an event read in storage order.
func (assembler *transcriptPageAssembler) visit(event chat.Event) {
	if event.Seq > assembler.lastSeq {
		assembler.lastSeq = event.Seq
	}
	if assembler.beforeSeq > 0 && event.Seq >= assembler.beforeSeq {
		return
	}
	if assembler.current.startsNewTurn(event) {
		assembler.flushCurrent()
	}
	assembler.current.append(event)
}

// flushCurrent ends the current turn, dropping the oldest turn when the page
// is full.
func (assembler *transcriptPageAssembler) flushCurrent() {
	if len(assembler.current.events) == 0 {
		return
	}
	turn := assembler.current.project()
	if len(assembler.turns) == assembler.limit {
		copy(assembler.turns, assembler.turns[1:])
		assembler.turns[len(assembler.turns)-1] = turn
		assembler.hasMore = true
	} else {
		assembler.turns = append(assembler.turns, turn)
	}
	assembler.current = transcriptTurnBuffer{}
}

// page returns the assembled page.
func (assembler *transcriptPageAssembler) page() chat.TranscriptPage {
	assembler.flushCurrent()
	var nextBefore int64
	if assembler.hasMore && len(assembler.turns) > 0 {
		nextBefore = assembler.turns[0].StartSeq
	}
	return chat.TranscriptPage{
		Turns:      assembler.turns,
		NextBefore: nextBefore,
		LastSeq:    assembler.lastSeq,
		HasMore:    assembler.hasMore,
	}
}

// startsNewTurn reports whether ev begins a turn after the buffered one.
func (turn *transcriptTurnBuffer) startsNewTurn(ev chat.Event) bool {
	return chat.EventStartsTranscriptTurn(turn.id, turn.hasUser, len(turn.events) > 0, ev)
}

// append adds ev to the turn, joining it to the previous event when both are
// pieces of one message.
func (turn *transcriptTurnBuffer) append(ev chat.Event) {
	if len(turn.events) == 0 {
		turn.startSeq = ev.Seq
	}
	turn.endSeq = ev.Seq
	if turn.id == "" && ev.TurnID != "" {
		turn.id = ev.TurnID
	}
	if ev.Type == "user" {
		turn.hasUser = true
	}

	lastIndex := len(turn.events) - 1
	if lastIndex >= 0 && transcriptEventsCanCoalesce(turn.events[lastIndex], ev) {
		turn.events[lastIndex].Text += ev.Text
		return
	}
	turn.events = append(turn.events, ev)
}

// project returns the buffered turn; a turn without an ID is named after its
// first sequence.
func (turn transcriptTurnBuffer) project() chat.TranscriptTurn {
	id := turn.id
	if id == "" {
		id = "legacy-" + strconv.FormatInt(turn.startSeq, 10)
	}
	return chat.TranscriptTurn{
		ID:       id,
		StartSeq: turn.startSeq,
		EndSeq:   turn.endSeq,
		Events:   turn.events,
	}
}

// transcriptEventsCanCoalesce reports whether right continues the assistant
// text or thinking of left.
func transcriptEventsCanCoalesce(left, right chat.Event) bool {
	if left.Type != right.Type || (left.Type != "assistant_text" && left.Type != "thinking") {
		return false
	}
	return left.TurnID == right.TurnID &&
		left.MessageID == right.MessageID &&
		left.Provider == right.Provider &&
		left.ScheduledTaskID == right.ScheduledTaskID &&
		left.ApplicationID == right.ApplicationID && left.ApplicationRequestID == right.ApplicationRequestID
}
