package claude

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Parser converts Claude Code headless stream-json lines into normalized agent
// events. It owns Claude's native event shape; callers only see harness.Event.
type Parser struct {
	req                service.RunRequest
	sawSessionID       string
	sawModel           string
	sawInputAcceptance bool
	messageUUID        string
	streamMessageID    string
	nativeCheckpoint   string
	contextTokens      int64
}

// streamMsg is the on-wire JSON shape from `claude -p --output-format
// stream-json --include-partial-messages --verbose`. We parse the relevant
// subset; unknown fields are allowed.
type streamMsg struct {
	TerminalReason  string          `json:"terminal_reason,omitempty"`
	Type            string          `json:"type"`
	UUID            string          `json:"uuid,omitempty"`
	Subtype         string          `json:"subtype,omitempty"`
	SessionID       string          `json:"session_id,omitempty"`
	Model           string          `json:"model,omitempty"`
	Message         json.RawMessage `json:"message,omitempty"`
	Event           json.RawMessage `json:"event,omitempty"`
	IsError         bool            `json:"is_error,omitempty"`
	Result          string          `json:"result,omitempty"`
	Usage           json.RawMessage `json:"usage,omitempty"`
	ParentToolUseID string          `json:"parent_tool_use_id,omitempty"`
	Error           string          `json:"error,omitempty"`
	// RateLimitInfo rides on a top-level "rate_limit_event" line and carries
	// one subscription window.
	RateLimitInfo json.RawMessage `json:"rate_limit_info,omitempty"`
	// The `result` message prices and times the whole turn outside `usage`.
	TotalCostUSD *float64 `json:"total_cost_usd,omitempty"`
	DurationMs   int64    `json:"duration_ms,omitempty"`
	NumTurns     int64    `json:"num_turns,omitempty"`
}

// streamInner is the API streaming event inside a stream_event line, such as
// message_start, message_stop or a content block delta.
type streamInner struct {
	Message struct {
		ID string `json:"id"`
	} `json:"message,omitempty"`
	Type  string `json:"type"`
	Index int    `json:"index,omitempty"`
	Delta struct {
		Type string `json:"type,omitempty"`
		Text string `json:"text,omitempty"`
	} `json:"delta,omitempty"`
	ContentBlock struct {
		Type  string          `json:"type,omitempty"`
		ID    string          `json:"id,omitempty"`
		Name  string          `json:"name,omitempty"`
		Input json.RawMessage `json:"input,omitempty"`
	} `json:"content_block,omitempty"`
}

// message is the API message carried by an assistant or user line.
type message struct {
	Usage      json.RawMessage `json:"usage,omitempty"`
	ID         string          `json:"id,omitempty"`
	Role       string          `json:"role,omitempty"`
	Content    []contentBlock  `json:"content,omitempty"`
	StopReason string          `json:"stop_reason,omitempty"`
}

// contentBlock is one content item of a message, such as text, thinking,
// tool_use or tool_result.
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

// NewParser returns a Parser for one run, seeded with the request's resume
// session and model so an unchanged session is not reported as updated.
func NewParser(req service.RunRequest) *Parser {
	if req.Provider == "" {
		req.Provider = service.ProviderClaude
	}
	return &Parser{req: req, sawSessionID: req.ResumeID, sawModel: req.Model}
}

// ParseLine decodes one stream-json line into the events it yields, none for
// lines it ignores, and errors only when the line is not JSON. It tracks the
// session, model, native checkpoint and context size across lines, so lines
// must arrive in order.
func (p *Parser) ParseLine(line []byte) ([]service.Event, error) {
	rawLine := append(json.RawMessage(nil), line...)
	var raw streamMsg
	if err := json.Unmarshal(line, &raw); err != nil {
		return nil, err
	}

	p.messageUUID = raw.UUID
	now := time.Now().UnixMilli()
	events := make([]service.Event, 0, 2)
	if raw.Model != "" {
		p.sawModel = raw.Model
	}
	if raw.SessionID != "" && raw.SessionID != p.sawSessionID {
		p.sawSessionID = raw.SessionID
		events = append(events, p.event(now, service.EventSessionUpdated, rawLine, func(ev *service.Event) {
			ev.SessionID = raw.SessionID
			ev.Model = raw.Model
		}))
	}

	switch raw.Type {
	case "rate_limit_event":
		// The CLI volunteers one window per line, unprompted. Claude reports a
		// status and a reset time rather than a percentage, so a reading with
		// no number is normal and must not be stored as zero used.
		if quota, ok := parseRateLimit(raw.RateLimitInfo, now); ok {
			events = append(events, p.event(now, service.EventQuotaUpdated, rawLine, func(ev *service.Event) {
				ev.Quota = &quota
			}))
		}

	case "system":
		events = append(events, p.event(now, service.EventSystem, rawLine, func(ev *service.Event) {
			ev.Subtype = raw.Subtype
			ev.Data = raw.Message
			ev.ItemKind = service.ItemSystem
		}))

	case "stream_event":
		var inner streamInner
		if err := json.Unmarshal(raw.Event, &inner); err != nil {
			return events, nil
		}
		if inner.Type == "message_start" {
			p.streamMessageID = inner.Message.ID
		} else if inner.Type == "message_stop" {
			p.streamMessageID = ""
		}
		if inner.Type == "content_block_delta" &&
			inner.Delta.Type == "text_delta" && inner.Delta.Text != "" {
			events = append(events, p.event(now, service.EventAssistantTextDelta, rawLine, func(ev *service.Event) {
				ev.ItemKind = service.ItemMessage
				ev.Text = inner.Delta.Text
				// The wrapper UUID identifies this stream event, not its message.
				// Keep that UUID in Native.ItemID and use message_start's stable
				// API message identity for assembling text fragments.
				ev.MessageID = p.streamMessageID
			}))
		}

	case "assistant":
		if raw.Error == "prompt_too_long" {
			events = append(events, p.event(now, service.EventRunFailed, rawLine, func(e *service.Event) {
				e.Subtype = "context_limit"
				e.IsError = true
				e.Message = "Prompt is too long"
			}))
			return events, nil
		}
		// Only main-thread transcript messages can identify a continuation
		// boundary. Stream envelopes and subagent messages have unrelated UUIDs.
		if raw.ParentToolUseID == "" {
			p.nativeCheckpoint = ""
		}
		if p.req.TrackInputAcceptance && !p.sawInputAcceptance && raw.UUID != "" && p.sawSessionID != "" {
			p.sawInputAcceptance = true
			events = append(events, p.event(now, service.EventInputAccepted, rawLine, func(ev *service.Event) {
				ev.SessionID = p.sawSessionID
				ev.Status = "claude_assistant_message"
			}))
		}
		var msg message
		if err := json.Unmarshal(raw.Message, &msg); err != nil {
			return events, nil
		}
		if raw.ParentToolUseID == "" {
			p.contextTokens = 0
			if u, ok := service.ParseUsage(msg.Usage); ok && u.InputTokens+u.CacheReadTokens+u.CacheWriteTokens > 0 {
				p.contextTokens = u.TotalTokens()
			}
		}
		if raw.ParentToolUseID == "" && raw.UUID != "" && raw.Error == "" && terminalAssistantMessage(msg) {
			p.nativeCheckpoint = raw.UUID
		}
		for _, block := range msg.Content {
			switch block.Type {
			case "tool_use":
				events = append(events, p.event(now, service.EventToolStarted, rawLine, func(ev *service.Event) {
					ev.ItemKind = service.ItemToolCall
					ev.ItemID = block.ID
					ev.ToolName = block.Name
					ev.Input = block.Input
				}))
			case "thinking":
				if block.Text != "" {
					events = append(events, p.event(now, service.EventReasoningDelta, rawLine, func(ev *service.Event) {
						ev.ItemKind = service.ItemReasoning
						ev.Text = block.Text
					}))
				}
			}
		}

	case "user":
		if raw.ParentToolUseID == "" {
			// A new main-thread input or tool result invalidates an earlier
			// assistant boundary until a terminal assistant message follows it.
			p.nativeCheckpoint = ""
		}
		var msg message
		if err := json.Unmarshal(raw.Message, &msg); err != nil {
			return events, nil
		}
		for _, block := range msg.Content {
			if block.Type == "tool_result" {
				events = append(events, p.event(now, service.EventToolCompleted, rawLine, func(ev *service.Event) {
					ev.ItemKind = service.ItemToolCall
					ev.ItemID = block.ToolUseID
					ev.Output = normalizeToolResult(block.Content)
					ev.IsError = block.IsError
				}))
			}
		}

	case "result":
		if raw.IsError {
			message := strings.TrimSpace(raw.Result)
			if message == "" {
				message = "Claude returned an error"
			}
			events = append(events, p.event(now, service.EventRunFailed, rawLine, func(ev *service.Event) {
				if raw.TerminalReason == "prompt_too_long" {
					ev.Subtype = "context_limit"
				}
				ev.Message = message
				ev.IsError = true
				ev.Usage = p.normalizeUsage(raw).Raw()
			}))
			return events, nil
		}
		events = append(events, p.event(now, service.EventRunCompleted, rawLine, func(ev *service.Event) {
			ev.Usage = p.normalizeUsage(raw).Raw()
			ev.NativeCheckpoint = p.nativeCheckpoint
			ev.ContextTokens = p.contextTokens
		}))
	}
	return events, nil
}

// terminalAssistantMessage reports whether msg is a final text reply: it has
// text, no tool call, and did not stop for tool use. Only such a message can
// be a native checkpoint.
func terminalAssistantMessage(msg message) bool {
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

// normalizeUsage folds Claude's `result` message into the shared usage shape.
// Claude is the only provider that prices a turn itself: `total_cost_usd` is
// authoritative and must never be replaced by an estimate downstream.
func (p *Parser) normalizeUsage(raw streamMsg) service.Usage {
	usage := service.Usage{
		CostUSD:    raw.TotalCostUSD,
		DurationMs: raw.DurationMs,
		Turns:      raw.NumTurns,
		Model:      p.sawModel,
	}
	if parsed, ok := service.ParseUsage(raw.Usage); ok {
		usage.InputTokens = parsed.InputTokens
		usage.OutputTokens = parsed.OutputTokens
		usage.CacheReadTokens = parsed.CacheReadTokens
		usage.CacheWriteTokens = parsed.CacheWriteTokens
	}
	return usage
}

// event builds an event of type_ stamped with the run's conversation, the
// current message UUID and the raw line, plus a native envelope when input
// acceptance is tracked; fn, when set, fills in type-specific fields.
func (p *Parser) event(
	now int64,
	type_ service.EventType,
	raw json.RawMessage,
	fn func(*service.Event),
) service.Event {
	ev := service.Event{
		T:              now,
		Type:           type_,
		Provider:       service.ProviderClaude,
		ConversationID: p.req.ConversationID,
		Raw:            raw,
		MessageID:      p.messageUUID,
	}
	if p.req.TrackInputAcceptance {
		var envelope streamMsg
		_ = json.Unmarshal(raw, &envelope)
		ev.Native = &service.NativeEnvelope{SchemaVersion: service.NativeEnvelopeSchemaVersion, Method: envelope.Type, ThreadID: p.sawSessionID, ItemID: envelope.UUID, Payload: raw}
	}
	if fn != nil {
		fn(&ev)
	}
	return ev
}

// normalizeToolResult returns a tool result's content as text: the string
// itself, its text blocks joined, or otherwise the raw JSON.
func normalizeToolResult(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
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
