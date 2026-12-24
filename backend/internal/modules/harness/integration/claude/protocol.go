package claude

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// protocol is claude's headless protocol for one process: `claude -p
// --output-format stream-json --include-partial-messages --verbose` reads
// the prompt on stdin and prints one JSON object per line. It tracks the
// session, model, native checkpoint, and context size across lines, so lines
// must arrive in order.
type protocol struct {
	req service.RunRequest
	// track reports input acceptance and native envelopes: asked for, or
	// needed to tell whether a fork at a checkpoint started.
	track              bool
	sessionID          string
	model              string
	sawInputAcceptance bool
	messageUUID        string
	streamMessageID    string
	// messages holds the usage of each API message of the current turn, and
	// observed their sum: what an interrupted turn, which gets no result
	// line, is known to have spent.
	messages      map[string]service.Usage
	observed      service.Usage
	checkpoint    string
	contextTokens int64
	// assistantError is the error code of the last main-thread assistant
	// message, which explains a failed result that follows it.
	assistantError string
	// betweenTurns marks the gap between an answer and a possible
	// follow-up triggered by a background task in the same process.
	betweenTurns bool
	jobs         taskList
}

// streamMsg is the part of one stream-json line the protocol reads.
type streamMsg struct {
	ToolResult      json.RawMessage `json:"tool_use_result"`
	TerminalReason  string          `json:"terminal_reason,omitempty"`
	Type            string          `json:"type"`
	UUID            string          `json:"uuid,omitempty"`
	Subtype         string          `json:"subtype,omitempty"`
	Status          string          `json:"status,omitempty"`
	SessionID       string          `json:"session_id,omitempty"`
	Model           string          `json:"model,omitempty"`
	Message         json.RawMessage `json:"message,omitempty"`
	Event           json.RawMessage `json:"event,omitempty"`
	IsError         bool            `json:"is_error,omitempty"`
	Result          string          `json:"result,omitempty"`
	Errors          []string        `json:"errors,omitempty"`
	Usage           json.RawMessage `json:"usage,omitempty"`
	ParentToolUseID string          `json:"parent_tool_use_id,omitempty"`
	Error           string          `json:"error,omitempty"`
	// CompactResult and CompactError are how a system status line reports a
	// compaction that failed.
	CompactResult string `json:"compact_result,omitempty"`
	CompactError  string `json:"compact_error,omitempty"`
	// RateLimitInfo rides on a top-level "rate_limit_event" line and carries
	// one subscription window.
	RateLimitInfo json.RawMessage `json:"rate_limit_info,omitempty"`
	// The result line prices and times the whole turn outside usage.
	TotalCostUSD *float64 `json:"total_cost_usd,omitempty"`
	DurationMs   int64    `json:"duration_ms,omitempty"`
	NumTurns     int64    `json:"num_turns,omitempty"`
	Origin       struct {
		Kind string `json:"kind"`
	} `json:"origin,omitempty"`
}

// streamInner is the API streaming event inside a stream_event line, such as
// message_start, message_stop, or a content block delta.
type streamInner struct {
	Message struct {
		ID string `json:"id"`
	} `json:"message,omitempty"`
	Usage json.RawMessage `json:"usage,omitempty"`
	Type  string          `json:"type"`
	Delta struct {
		Type string `json:"type,omitempty"`
		Text string `json:"text,omitempty"`
	} `json:"delta,omitempty"`
}

// message is the API message an assistant or user line carries.
type message struct {
	ID         string          `json:"id,omitempty"`
	Usage      json.RawMessage `json:"usage,omitempty"`
	Content    []contentBlock  `json:"content,omitempty"`
	StopReason string          `json:"stop_reason,omitempty"`
}

// contentBlock is one content item of a message, such as text, thinking,
// tool_use, or tool_result.
type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
}

// decoding is the decoding of one line by a protocol.
type decoding struct {
	protocol *protocol
	raw      streamMsg
	line     json.RawMessage
	now      int64
	events   []adapter.Event
}

// newProtocol returns the protocol of one process of req, treating
// req.ResumeID as the session and req.Model as the model already known.
func newProtocol(req service.RunRequest) *protocol {
	if req.Provider == "" {
		req.Provider = service.ProviderClaude
	}
	return &protocol{
		req: req, sessionID: req.ResumeID, model: req.Model,
		track: req.TrackInputAcceptance || req.NativeCheckpoint != "",
	}
}

// Start writes the prompt and closes the input.
func (p *protocol) Start() (adapter.Output, error) {
	output := adapter.Output{CloseInput: true}
	if p.req.Prompt != "" {
		output.Writes = [][]byte{[]byte(p.req.Prompt)}
	}
	return output, nil
}

// Decode turns one stream-json line into events, chat events keeping the
// line as their raw payload, and returns an error when the line is not
// JSON: a new session, with its model; a plan-limit window; system notices;
// text deltas; input acceptance (when tracked); tool calls and results;
// reasoning; and the result, which completes the turn with its usage, the
// checkpoint of its last final answer, and its context size, or fails it.
func (p *protocol) Decode(line []byte) (adapter.Output, error) {
	var raw streamMsg
	if err := json.Unmarshal(line, &raw); err != nil {
		return adapter.Output{}, err
	}
	d := decoding{protocol: p, raw: raw, line: append(json.RawMessage(nil), line...), now: time.Now().UnixMilli()}
	d.decode()
	return adapter.Output{Events: d.events}, nil
}

// Send refuses input: claude runs one turn per process and takes no
// steering, so an interrupt falls back to a signal.
func (p *protocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// usage folds a result line into the shared usage shape, with the model
// last seen. Claude prices a turn itself: its total_cost_usd is
// authoritative and must never be replaced by an estimate downstream. A
// failed turn's result can count no tokens; what its messages reported is
// used then.
func (p *protocol) usage(raw streamMsg) service.Usage {
	usage := service.Usage{CostUSD: raw.TotalCostUSD, DurationMs: raw.DurationMs, Turns: raw.NumTurns, Model: p.model}
	parsed, _ := service.ParseUsage(raw.Usage)
	if parsed.TotalTokens() == 0 && p.observed.TokensReported {
		parsed = p.observed
	}
	usage.TokensReported = parsed.TokensReported
	usage.InputTokens, usage.OutputTokens = parsed.InputTokens, parsed.OutputTokens
	usage.CacheReadTokens, usage.CacheWriteTokens = parsed.CacheReadTokens, parsed.CacheWriteTokens
	return usage
}

// observe takes the usage reported for one API message and reports whether
// the turn's sum changed. Claude repeats a message's usage on each of its
// lines, and its counts only grow, so the highest of each is the message's.
func (p *protocol) observe(messageID string, raw json.RawMessage) bool {
	usage, ok := service.ParseUsage(raw)
	if !ok || !usage.TokensReported || messageID == "" {
		return false
	}
	seen := p.messages[messageID]
	next := service.Usage{
		TokensReported:   true,
		InputTokens:      max(seen.InputTokens, usage.InputTokens),
		OutputTokens:     max(seen.OutputTokens, usage.OutputTokens),
		CacheReadTokens:  max(seen.CacheReadTokens, usage.CacheReadTokens),
		CacheWriteTokens: max(seen.CacheWriteTokens, usage.CacheWriteTokens),
	}
	if next == seen {
		return false
	}
	if p.messages == nil {
		p.messages = map[string]service.Usage{}
	}
	p.messages[messageID] = next
	p.observed.TokensReported, p.observed.Model = true, p.model
	p.observed.InputTokens += next.InputTokens - seen.InputTokens
	p.observed.OutputTokens += next.OutputTokens - seen.OutputTokens
	p.observed.CacheReadTokens += next.CacheReadTokens - seen.CacheReadTokens
	p.observed.CacheWriteTokens += next.CacheWriteTokens - seen.CacheWriteTokens
	return true
}

// decode appends the events of the line.
func (d *decoding) decode() {
	p, raw := d.protocol, d.raw
	p.messageUUID = raw.UUID
	if raw.Model != "" {
		p.model = raw.Model
	}
	if raw.SessionID != "" && raw.SessionID != p.sessionID {
		p.sessionID = raw.SessionID
		d.events = append(d.events, adapter.Event{Kind: adapter.EventSessionIdentified, SessionID: raw.SessionID, Model: raw.Model})
	}
	switch raw.Type {
	case "rate_limit_event":
		// Claude reports a status and a reset time rather than a percentage,
		// so a reading with no number is normal.
		if quota, ok := parseRateLimit(raw.RateLimitInfo, d.now); ok {
			d.content(service.EventQuotaUpdated, func(e *service.Event) { e.Quota = &quota })
		}
	case "system":
		for _, event := range p.jobs.observe(raw.Subtype, d.line) {
			d.events = append(d.events, event)
		}
		// A follow-up may spend the entire exit grace waiting for a token.
		// The first request of the original prompt is already pending.
		if p.betweenTurns && raw.Subtype == "status" && raw.Status == "requesting" {
			p.betweenTurns = false
			d.events = append(d.events, adapter.Event{Kind: adapter.EventTurnStarted, Origin: adapter.OriginAgent})
		}
		d.content(service.EventSystem, func(e *service.Event) {
			e.Subtype, e.Data, e.ItemKind = raw.Subtype, raw.Message, service.ItemSystem
		})
	case "stream_event":
		d.streamEvent()
	case "assistant":
		d.assistant()
	case "user":
		d.user()
	case "result":
		d.result()
	}
}

// streamEvent tracks the streamed message and emits its text deltas, each
// named by the API message it belongs to: the line's own UUID names only
// the stream event.
func (d *decoding) streamEvent() {
	p := d.protocol
	var inner streamInner
	if json.Unmarshal(d.raw.Event, &inner) != nil {
		return
	}
	switch inner.Type {
	case "message_start":
		p.streamMessageID = inner.Message.ID
	case "message_delta":
		d.messageUsage(p.streamMessageID, inner.Usage)
	case "message_stop":
		p.streamMessageID = ""
	case "content_block_delta":
		if inner.Delta.Type == "text_delta" && inner.Delta.Text != "" {
			d.content(service.EventAssistantTextDelta, func(e *service.Event) {
				e.ItemKind, e.Text, e.MessageID = service.ItemMessage, inner.Delta.Text, p.streamMessageID
			})
		}
	}
}

// assistant reads an assistant message: a full context window fails the
// turn; otherwise input acceptance (when tracked), the context size and
// checkpoint of a main-thread message, tool calls, and reasoning.
func (d *decoding) assistant() {
	p, raw := d.protocol, d.raw
	if raw.Error == promptTooLongError {
		d.events = append(d.events, adapter.Event{Kind: adapter.EventFailed, Err: service.ErrContextLimit, Message: promptTooLongMessage})
		return
	}
	// Only main-thread messages bound a continuation; stream envelopes and
	// subagents' messages have unrelated UUIDs.
	if raw.ParentToolUseID == "" {
		p.checkpoint, p.assistantError = "", raw.Error
	}
	if p.track && !p.sawInputAcceptance && raw.UUID != "" && p.sessionID != "" {
		p.sawInputAcceptance = true
		d.content(service.EventInputAccepted, func(e *service.Event) {
			e.SessionID, e.Status = p.sessionID, inputAcceptedStatus
		})
	}
	var msg message
	if json.Unmarshal(raw.Message, &msg) != nil {
		return
	}
	d.messageUsage(msg.ID, msg.Usage)
	if raw.ParentToolUseID == "" {
		p.contextTokens = 0
		if usage, ok := service.ParseUsage(msg.Usage); ok && usage.InputTokens+usage.CacheReadTokens+usage.CacheWriteTokens > 0 {
			p.contextTokens = usage.TotalTokens()
		}
		if raw.UUID != "" && raw.Error == "" && finalAnswer(msg) {
			p.checkpoint = raw.UUID
		}
	}
	for _, block := range msg.Content {
		switch block.Type {
		case "tool_use":
			d.content(service.EventToolStarted, func(e *service.Event) {
				e.ParentToolUseID = raw.ParentToolUseID
				e.ItemKind, e.ItemID, e.ToolName, e.Input = service.ItemToolCall, block.ID, block.Name, block.Input
			})
		case "thinking":
			if block.Text != "" {
				d.content(service.EventReasoningDelta, func(e *service.Event) {
					e.ItemKind, e.Text = service.ItemReasoning, block.Text
				})
			}
		}
	}
}

// user reads a user message: a main-thread one voids an earlier checkpoint
// until a final answer follows it, and tool results complete their calls.
func (d *decoding) user() {
	if d.raw.ParentToolUseID == "" {
		d.protocol.checkpoint = ""
	}
	var msg message
	if json.Unmarshal(d.raw.Message, &msg) != nil {
		return
	}
	for _, block := range msg.Content {
		if block.Type == "tool_result" {
			d.content(service.EventToolCompleted, func(e *service.Event) {
				var result struct {
					AgentID string `json:"agentId"`
				}
				if json.Unmarshal(d.raw.ToolResult, &result) == nil {
					e.AgentID = result.AgentID
				}
				e.ItemKind, e.ItemID, e.Output, e.IsError = service.ItemToolCall, block.ToolUseID, toolResultText(block.Content), block.IsError
			})
		}
	}
}

// result ends the turn: completed with its usage, checkpoint, and context
// size, or failed with claude's message, what it spent, and the failure's
// type when the line or the assistant message before it names one.
func (d *decoding) result() {
	p, raw := d.protocol, d.raw
	// On resume, Claude may acknowledge an unfinished background task
	// before processing the prompt. Completing the turn here would start
	// the runner's exit timer while the real request is still pending.
	if !raw.IsError && raw.NumTurns == 0 && raw.Origin.Kind == "task-notification" {
		return
	}
	usage := p.usage(raw)
	p.messages, p.observed = nil, service.Usage{}
	if !raw.IsError {
		p.betweenTurns = true
		d.events = append(d.events, adapter.Event{
			Kind: adapter.EventTurnCompleted, Usage: &usage, Checkpoint: p.checkpoint, ContextTokens: p.contextTokens,
		})
		return
	}
	failure := adapter.Event{Kind: adapter.EventFailed, Message: failureMessage(raw), Usage: &usage}
	switch {
	case raw.TerminalReason == promptTooLongError || p.assistantError == promptTooLongError:
		failure.Err = service.ErrContextLimit
	case p.assistantError == authenticationError:
		failure.Err = adapter.ErrNotSignedIn
	case p.assistantError == rateLimitError:
		failure.Err = adapter.ErrRateLimited
	}
	d.events = append(d.events, failure)
}

// messageUsage emits what the turn has spent so far when a message's usage
// changes it, without repeating the line, which its content already keeps.
func (d *decoding) messageUsage(messageID string, raw json.RawMessage) {
	if d.protocol.observe(messageID, raw) {
		d.content(service.EventUsageUpdated, func(e *service.Event) {
			e.Raw, e.Native, e.Usage = nil, nil, d.protocol.observed.Raw()
		})
	}
}

// content appends a chat event of kind, stamped with the run's provider,
// which is Claude's or a harness running Claude Code against another
// vendor, its conversation, the line's UUID, and the line itself, with a native envelope when input
// acceptance is tracked; fill sets what is particular to it.
func (d *decoding) content(kind service.EventType, fill func(*service.Event)) {
	p := d.protocol
	event := service.Event{
		T: d.now, Type: kind, Provider: p.req.Provider, ConversationID: p.req.ConversationID,
		Raw: d.line, MessageID: p.messageUUID,
	}
	if p.track {
		event.Native = &service.NativeEnvelope{
			SchemaVersion: service.NativeEnvelopeSchemaVersion, Method: d.raw.Type, ThreadID: p.sessionID, ItemID: d.raw.UUID, Payload: d.line,
		}
	}
	fill(&event)
	d.events = append(d.events, adapter.Event{Kind: adapter.EventContent, Content: &event})
}

// finalAnswer reports whether msg is a final text reply: it has text, no
// tool call, and did not stop for tool use. Only such a message can be a
// native checkpoint.
func finalAnswer(msg message) bool {
	if msg.StopReason == "tool_use" {
		return false
	}
	hasText := false
	for _, block := range msg.Content {
		if block.Type == "tool_use" {
			return false
		}
		hasText = hasText || block.Type == "text"
	}
	return hasText
}

// failureMessage returns what a failed result says: its result text, or its
// errors, or a generic message.
func failureMessage(raw streamMsg) string {
	if message := strings.TrimSpace(raw.Result); message != "" {
		return message
	}
	if message := strings.TrimSpace(strings.Join(raw.Errors, "; ")); message != "" {
		return message
	}
	return genericFailureMessage
}

// toolResultText returns a tool result's content as text: the string
// itself, its text blocks joined, or otherwise the raw JSON.
func toolResultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text,omitempty"`
	}
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var out strings.Builder
		for _, block := range blocks {
			if block.Type == "text" {
				out.WriteString(block.Text)
			}
		}
		return out.String()
	}
	return string(raw)
}
