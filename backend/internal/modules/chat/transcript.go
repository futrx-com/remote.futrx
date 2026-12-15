package chat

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
