package chat

// SearchHit identifies a matching item in the active conversation branch.
type SearchHit struct {
	TurnID   string `json:"turnId"`
	ItemID   string `json:"itemId"`
	StartSeq int64  `json:"startSeq"`
	EndSeq   int64  `json:"endSeq"`
	// Kind is the matching event's type, such as "user", "assistant_text",
	// "thinking" or "tool_use_end", so a client can show who said it.
	Kind string `json:"kind"`
	// T is when the matching event was recorded, in Unix milliseconds.
	T int64 `json:"t"`
	// Text is a plain-text excerpt; Markdown syntax is removed for display.
	Text string `json:"text"`
	// Highlights mark the matched words in Text as UTF-16 offsets, so a
	// browser can slice Text with them directly.
	Highlights []TextSpan `json:"highlights"`
}

// TextSpan is a half-open [Start, End) range of UTF-16 code units.
type TextSpan struct {
	Start int `json:"start"`
	End   int `json:"end"`
}
