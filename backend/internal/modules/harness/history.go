package harness

import "encoding/json"

// HistoryRecord is one entry of the history Remote carries from one harness
// to another: a message, a tool call or its result, or the context a giver's
// native compaction exported. It leaves out runtime diagnostics and each
// CLI's private native session state.
type HistoryRecord struct {
	Seq        int64           `json:"seq"`
	EndSeq     int64           `json:"endSeq,omitempty"`
	TurnID     string          `json:"turnId,omitempty"`
	Kind       string          `json:"kind"`
	Provider   string          `json:"provider,omitempty"`
	Model      string          `json:"model,omitempty"`
	AccountID  string          `json:"accountId,omitempty"`
	MessageID  string          `json:"messageId,omitempty"`
	ToolCallID string          `json:"toolCallId,omitempty"`
	Name       string          `json:"name,omitempty"`
	Text       string          `json:"text,omitempty"`
	Input      json.RawMessage `json:"input,omitempty"`
	Output     string          `json:"output,omitempty"`
	ContentRef string          `json:"contentRef,omitempty"`
	IsError    bool            `json:"isError,omitempty"`
	Data       json.RawMessage `json:"data,omitempty"`
}

// History identifies a delivery boundary on a branch. It can carry portable
// recovery records or the ordered context exported from the giver's native
// compaction.
type History struct {
	BranchID   string          `json:"branchId"`
	AfterSeq   int64           `json:"afterSeq"`
	ThroughSeq int64           `json:"throughSeq"`
	Records    []HistoryRecord `json:"records"`
}
