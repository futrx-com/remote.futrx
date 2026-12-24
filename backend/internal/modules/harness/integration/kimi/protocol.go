package kimi

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// protocol is kimi's print-mode protocol for one run: `kimi -p ...
// --output-format stream-json` runs one turn and prints OpenAI-chat-shaped
// lines: {"role":"assistant",...} with text and tool calls,
// {"role":"tool",...} with a tool's result, and a final
// {"role":"meta","type":"session.resume_hint",...} naming the session,
// which marks the turn's end (Kimi prints no completion line). Kimi 2.7.3
// prints no usage and no reasoning; a usage object on any line is still
// kept. Other meta lines, such as system.version, carry nothing.
type protocol struct {
	req          service.RunRequest
	sessionID    string
	usage        service.Usage
	sawAssistant bool
	jobs         printTasks
}

// wireMsg is one line of kimi's stream-json output: an assistant message
// with optional tool calls, a tool result, or a meta line such as the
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

// wireToolCall is one tool call in an assistant line, in OpenAI
// function-call shape; Arguments holds the input as a JSON-encoded string.
type wireToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// newProtocol returns the protocol of one run of req, treating
// req.ResumeID as the session already known.
func newProtocol(req service.RunRequest) *protocol {
	return &protocol{req: req, sessionID: req.ResumeID}
}

// Start closes the input: kimi takes its prompt as an argument. A prompt
// too large for one goes on stdin first, where printModule reads it.
func (p *protocol) Start() (adapter.Output, error) {
	if largePrompt(p.req.Prompt) {
		return adapter.Output{Writes: [][]byte{[]byte(p.req.Prompt)}, CloseInput: true}, nil
	}
	return adapter.Output{CloseInput: true}, nil
}

// Decode turns one stream-json line into events, each chat event keeping
// the line as its raw payload: assistant lines give text and a start for
// each tool call, tool lines a tool's completion, and the resume hint the
// session (when new), input acceptance (when tracked and the assistant
// replied), and the turn's completion with the usage seen, which names at
// least the requested model. It returns an error if the line is not JSON.
func (p *protocol) Decode(line []byte) (adapter.Output, error) {
	var raw wireMsg
	if err := json.Unmarshal(line, &raw); err != nil {
		return adapter.Output{}, err
	}
	usage, reported := service.ParseUsage(raw.Usage)
	if reported {
		p.usage = usage
	}
	if raw.Model != "" {
		p.usage.Model = raw.Model
	}
	var events []adapter.Event
	content := func(kind service.EventType, fill func(*service.Event)) {
		event := service.Event{
			T: time.Now().UnixMilli(), Type: kind, Provider: service.ProviderKimi, ConversationID: p.req.ConversationID,
			Raw: append(json.RawMessage(nil), line...),
		}
		fill(&event)
		events = append(events, adapter.Event{Kind: adapter.EventContent, Content: &event})
	}
	if reported && raw.Role != "meta" {
		content(service.EventUsageUpdated, func(e *service.Event) { e.Raw = nil; e.Usage = p.usage.Raw() })
	}
	switch raw.Role {
	case "meta":
		if raw.Type != "session.resume_hint" {
			break
		}
		if raw.SessionID != "" && raw.SessionID != p.sessionID {
			p.sessionID = raw.SessionID
			events = append(events, adapter.Event{Kind: adapter.EventSessionIdentified, SessionID: raw.SessionID})
		}
		if p.req.TrackInputAcceptance && p.sawAssistant && p.sessionID != "" {
			content(service.EventInputAccepted, func(e *service.Event) {
				e.SessionID, e.Status = p.sessionID, inputAcceptedStatus
			})
		}
		usage := p.usage
		if usage.Model == "" {
			usage.Model = p.req.Model
		}
		events = append(events, p.jobs.close()...)
		events = append(events, adapter.Event{Kind: adapter.EventTurnCompleted, Usage: &usage})
	case "assistant":
		p.sawAssistant = true
		if text := decodeContent(raw.Content); text != "" {
			content(service.EventAssistantTextDelta, func(e *service.Event) {
				e.ItemKind, e.Text = service.ItemMessage, text
			})
		}
		for _, call := range raw.ToolCalls {
			p.jobs.remember(call)
			content(service.EventToolStarted, func(e *service.Event) {
				e.ItemKind, e.ItemID = service.ItemToolCall, call.ID
				e.ToolName = strings.TrimSpace(call.Function.Name)
				if e.ToolName == "" {
					e.ToolName = fallbackToolName
				}
				// The arguments are already JSON, encoded as a string.
				if args := strings.TrimSpace(call.Function.Arguments); args != "" {
					e.Input = json.RawMessage(args)
				}
			})
		}
	case "tool":
		events = append(events, p.jobs.observe(raw.ToolCallID, decodeContent(raw.Content))...)
		content(service.EventToolCompleted, func(e *service.Event) {
			e.ItemKind, e.ItemID, e.Output = service.ItemToolCall, raw.ToolCallID, decodeContent(raw.Content)
		})
	}
	return adapter.Output{Events: events}, nil
}

// Send refuses input: kimi runs one turn per process and takes no
// steering, so an interrupt falls back to a signal.
func (p *protocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// decodeContent renders a message's content as text. It is usually a JSON
// string; an array of content blocks gives their text joined, and anything
// else its raw JSON.
func decodeContent(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	var blocks []struct {
		Text string `json:"text,omitempty"`
	}
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var joined strings.Builder
		for _, block := range blocks {
			joined.WriteString(block.Text)
		}
		return joined.String()
	}
	return string(raw)
}
