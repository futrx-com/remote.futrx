package service

import (
	"strconv"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
)

// TranscriptEventWindow contains enough whole turns to determine a page and
// whether an older page exists. LastSeq describes the complete event stream,
// not only the returned window.
type TranscriptEventWindow struct {
	Events  []Event
	LastSeq int64
}

// TranscriptPageQuery bounds a history page by turn count and bytes. A large
// turn may span pages; the cursor remains a sequence in the saved event stream.
type TranscriptPageQuery struct {
	Limit     int
	BeforeSeq int64
	ByteLimit int
	// NewerTurns, with AnchorSeq, ends the page NewerTurns turns after the
	// turn holding AnchorSeq instead of at BeforeSeq: a window around a
	// message, such as a search result, without loading everything newer.
	AnchorSeq  int64
	NewerTurns int
}

// TranscriptTurn groups the events selected for one prompt run. Events retain
// their transport shape; a byte-limited page may contain only part of a turn.
type TranscriptTurn struct {
	ID       string  `json:"id"`
	StartSeq int64   `json:"startSeq"`
	EndSeq   int64   `json:"endSeq"`
	Events   []Event `json:"events"`
}

// TranscriptPage contains the requested events grouped into turns for display.
type TranscriptPage struct {
	Turns      []TranscriptTurn `json:"turns"`
	NextBefore int64            `json:"nextBefore,omitempty"`
	LastSeq    int64            `json:"lastSeq"`
	HasMore    bool             `json:"hasMore"`
	// NewerFrom is the first sequence after an anchored page when newer turns
	// exist beyond it; zero means the page reaches the end of the transcript.
	NewerFrom int64 `json:"newerFrom,omitempty"`
}

// TranscriptContentPage is one valid UTF-8 chunk of an oversized transcript
// field. ContentID is opaque and scoped to the chat by the service boundary.
type TranscriptContentPage struct {
	ContentID  string `json:"contentId"`
	Content    string `json:"content"`
	NextAfter  int64  `json:"nextAfter,omitempty"`
	TotalBytes int64  `json:"totalBytes"`
	Complete   bool   `json:"complete"`
}

// transcriptPageAssembler builds a transcript page from events in storage
// order, keeping the newest limit turns before beforeSeq.
type transcriptPageAssembler struct {
	beforeSeq int64
	limit     int
	lastSeq   int64
	hasMore   bool
	turns     []TranscriptTurn
	current   transcriptTurnBuffer
}

// transcriptTurnBuffer collects the events of the turn being read.
type transcriptTurnBuffer struct {
	id       string
	startSeq int64
	endSeq   int64
	hasUser  bool
	events   []Event
}

// WithTranscriptEventSource supplies the ordered event stream used to build
// transcript pages.
func WithTranscriptEventSource(source TranscriptEventSource) Option {
	return func(service *Service) {
		service.transcriptEvents = source
	}
}

// WithTranscriptEventWindowSource supplies the optimized event-window reader
// explicitly, independently of the canonical event scanner.
func WithTranscriptEventWindowSource(source TranscriptEventWindowSource) Option {
	return func(service *Service) {
		service.transcriptWindow = source
	}
}

// WithTranscriptReader supplies the indexed page and content reader. When no
// reader is configured, pages are assembled from the event window or scanner.
func WithTranscriptReader(source TranscriptReader) Option {
	return func(service *Service) {
		service.transcriptReader = source
	}
}

// newTranscriptPageAssembler returns an assembler for query: at most
// MaxChatTranscriptTurnLimit turns, DefaultChatTranscriptTurnLimit when unset.
func newTranscriptPageAssembler(query TranscriptPageQuery) *transcriptPageAssembler {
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
		turns:     make([]TranscriptTurn, 0, limit),
	}
}

// visit adds an event read in storage order.
func (assembler *transcriptPageAssembler) visit(event Event) {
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
func (assembler *transcriptPageAssembler) page() TranscriptPage {
	assembler.flushCurrent()
	var nextBefore int64
	if assembler.hasMore && len(assembler.turns) > 0 {
		nextBefore = assembler.turns[0].StartSeq
	}
	return TranscriptPage{
		Turns:      assembler.turns,
		NextBefore: nextBefore,
		LastSeq:    assembler.lastSeq,
		HasMore:    assembler.hasMore,
	}
}

// startsNewTurn reports whether ev begins a turn after the buffered one.
func (turn *transcriptTurnBuffer) startsNewTurn(ev Event) bool {
	return EventStartsTranscriptTurn(turn.id, turn.hasUser, len(turn.events) > 0, ev)
}

// EventStartsTranscriptTurn is the shared boundary rule for transcript
// projection and derived storage indexes. Keeping it here prevents an index
// migration from silently disagreeing with the user-visible projection.
func EventStartsTranscriptTurn(
	currentTurnID string,
	currentHasUser bool,
	currentHasEvents bool,
	event Event,
) bool {
	if !currentHasEvents {
		return false
	}
	if event.TurnID != "" {
		if currentTurnID != "" {
			return currentTurnID != event.TurnID
		}
		return currentHasUser
	}
	return event.Type == "user" && (currentHasUser || currentTurnID != "")
}

// append adds ev to the turn, joining it to the previous event when both are
// pieces of one message.
func (turn *transcriptTurnBuffer) append(ev Event) {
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
func (turn transcriptTurnBuffer) project() TranscriptTurn {
	id := turn.id
	if id == "" {
		id = "legacy-" + strconv.FormatInt(turn.startSeq, 10)
	}
	return TranscriptTurn{
		ID:       id,
		StartSeq: turn.startSeq,
		EndSeq:   turn.endSeq,
		Events:   turn.events,
	}
}

// transcriptEventsCanCoalesce reports whether right continues the assistant
// text or thinking of left.
func transcriptEventsCanCoalesce(left, right Event) bool {
	if left.Type != right.Type || (left.Type != "assistant_text" && left.Type != "thinking") {
		return false
	}
	return left.TurnID == right.TurnID &&
		left.MessageID == right.MessageID &&
		left.Provider == right.Provider &&
		left.ScheduledTaskID == right.ScheduledTaskID &&
		left.ApplicationID == right.ApplicationID && left.ApplicationRequestID == right.ApplicationRequestID
}
