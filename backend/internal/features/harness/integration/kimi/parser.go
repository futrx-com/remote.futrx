package kimi

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Parser converts @moonshot-ai/kimi-code `kimi -p --output-format stream-json`
// JSONL into normalized agent events. Unlike Claude/Codex, kimi-code emits
// OpenAI-chat-shaped lines: {"role":"assistant",...}, {"role":"tool",...}, and
// a trailing {"role":"meta","type":"session.resume_hint",...}. As of
// kimi-code v0.19.2 there is no usage/token line and no thinking line; the
// meta line marks completion. Token counts are therefore unknown for kimi
// runs — the parser still forwards a `usage` object opportunistically if a
// future CLI version starts emitting one on any line.
type Parser struct {
	req          service.RunRequest
	sawSessionID string
	sawUsage     service.Usage
	sawAssistant bool
}

// wireMsg is one line of `kimi -p --output-format stream-json` output: an
// assistant message with optional tool calls, a tool result, or the final meta
// resume hint carrying the session id.
type wireMsg struct {
	Role       string          `json:"role"`
	Type       string          `json:"type,omitempty"`
	Content    json.RawMessage `json:"content,omitempty"`
	ToolCalls  []wireToolCall  `json:"tool_calls,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	SessionID  string          `json:"session_id,omitempty"`
	Model      string          `json:"model,omitempty"`
	Usage      json.RawMessage `json:"usage,omitempty"`
}

// wireToolCall is one tool call in an assistant line, in OpenAI function-call
// shape; Arguments holds the input as a JSON-encoded string.
type wireToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// NewParser returns a Parser for one Kimi run. It sets the request's provider
// to Kimi when empty and treats req.ResumeID as the session already known, so
// only a different session id produces a session update.
func NewParser(req service.RunRequest) *Parser {
	if req.Provider == "" {
		req.Provider = service.ProviderKimi
	}
	return &Parser{req: req, sawSessionID: req.ResumeID}
}

// ParseLine converts one stream-json line into events: assistant lines give
// text deltas and tool starts, tool lines give tool completions, and the final
// meta resume hint gives a session update (for a new id), input acceptance
// (when tracked and the assistant replied), and run completion with any usage
// seen. It returns an error if the line is not valid JSON.
func (p *Parser) ParseLine(line []byte) ([]service.Event, error) {
	rawLine := append(json.RawMessage(nil), line...)
	var raw wireMsg
	if err := json.Unmarshal(line, &raw); err != nil {
		return nil, err
	}

	now := time.Now().UnixMilli()
	events := make([]service.Event, 0, 2)

	if usage, ok := service.ParseUsage(raw.Usage); ok {
		p.sawUsage = usage
	}
	if raw.Model != "" {
		p.sawUsage.Model = raw.Model
	}

	switch raw.Role {
	case "meta":
		// Final line: {"role":"meta","type":"session.resume_hint","session_id":...}.
		if raw.Type == "session.resume_hint" {
			if raw.SessionID != "" && raw.SessionID != p.sawSessionID {
				p.sawSessionID = raw.SessionID
				events = append(events, p.event(now, service.EventSessionUpdated, rawLine, func(ev *service.Event) {
					ev.SessionID = raw.SessionID
				}))
			}
			if p.req.TrackInputAcceptance && p.sawAssistant && p.sawSessionID != "" {
				events = append(events, p.event(now, service.EventInputAccepted, rawLine, func(ev *service.Event) {
					ev.SessionID = p.sawSessionID
					ev.Status = "kimi_assistant_and_resume_hint"
				}))
			}
			// kimi-code emits no turn-completed line; the resume hint is the
			// de-facto end of the run. Usage is normally absent, so the event
			// carries the model alone and cost stays unknown downstream.
			usage := p.runUsage()
			events = append(events, p.event(now, service.EventRunCompleted, rawLine, func(ev *service.Event) {
				ev.Usage = usage.Raw()
			}))
		}

	case "assistant":
		p.sawAssistant = true
		if text := decodeContent(raw.Content); text != "" {
			events = append(events, p.event(now, service.EventAssistantTextDelta, rawLine, func(ev *service.Event) {
				ev.ItemKind = service.ItemMessage
				ev.Text = text
			}))
		}
		for _, tc := range raw.ToolCalls {
			tc := tc
			events = append(events, p.event(now, service.EventToolStarted, rawLine, func(ev *service.Event) {
				ev.ItemKind = service.ItemToolCall
				ev.ItemID = tc.ID
				ev.ToolName = strings.TrimSpace(tc.Function.Name)
				if ev.ToolName == "" {
					ev.ToolName = "KimiTool"
				}
				// kimi encodes arguments as a JSON-encoded string; it is already
				// valid JSON, so pass the bytes straight through as tool input.
				if args := strings.TrimSpace(tc.Function.Arguments); args != "" {
					ev.Input = json.RawMessage(args)
				}
			}))
		}

	case "tool":
		events = append(events, p.event(now, service.EventToolCompleted, rawLine, func(ev *service.Event) {
			ev.ItemKind = service.ItemToolCall
			ev.ItemID = raw.ToolCallID
			ev.Output = decodeContent(raw.Content)
		}))
	}

	return events, nil
}

// runUsage returns whatever the stream disclosed about this turn, falling
// back to the requested model so a kimi run is still attributable even when
// no token counts exist.
func (p *Parser) runUsage() service.Usage {
	usage := p.sawUsage
	if usage.Model == "" {
		usage.Model = p.req.Model
	}
	return usage
}

// event builds a Kimi event of type type_ stamped with now, the conversation
// id, and the raw source line, then lets fn, if non-nil, fill in the rest.
func (p *Parser) event(now int64, type_ service.EventType, raw json.RawMessage, fn func(*service.Event)) service.Event {
	ev := service.Event{
		T:              now,
		Type:           type_,
		Provider:       service.ProviderKimi,
		ConversationID: p.req.ConversationID,
		Raw:            raw,
	}
	if fn != nil {
		fn(&ev)
	}
	return ev
}

// decodeContent renders a kimi-code message `content` field as text. It is
// usually a JSON string but tolerates a content-block array shape.
func decodeContent(raw json.RawMessage) string {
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
		for _, b := range blocks {
			out.WriteString(b.Text)
		}
		return out.String()
	}
	return string(raw)
}
