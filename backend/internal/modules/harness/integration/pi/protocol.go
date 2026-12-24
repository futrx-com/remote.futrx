package pi

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// protocol tracks one prompt across tool calls and automatic retries.
type protocol struct {
	run           adapter.Run
	session       string
	waiting       string
	usage         service.Usage
	contextTokens int64
	failure       string
	accepted      bool
}

// frame is the portion of a Pi RPC event needed to project a turn.
// In particular, agent_end.messages duplicates earlier output.
type frame struct {
	Type, Command, Error, FinalError string
	Success, Aborted                 bool
	Data                             struct {
		SessionID   string
		Model       model
		Disposition string
	}
	AssistantMessageEvent struct{ Type, Delta string }
	Message               struct {
		Role, StopReason, ErrorMessage string
		Usage                          *struct{ Input, Output, CacheRead, CacheWrite, Reasoning, TotalTokens int64 }
	}
	ToolCallID, ToolName string
	Args                 json.RawMessage
	Result               struct{ Content []struct{ Text string } }
	IsError              bool
}

// command emits a single newline-delimited message. The values come from
// strings and byte slices, encoded by encoding/json including inline images.
func command(fields map[string]any) adapter.Output {
	data, _ := json.Marshal(fields)
	return adapter.Output{Writes: [][]byte{append(data, '\n')}}
}

// Start reads the actual session ID before submitting any work.
func (p *protocol) Start() (adapter.Output, error) {
	p.waiting = "get_state"
	return command(map[string]any{"type": p.waiting}), nil
}

// prompt transports instructions, user text and images on stdin.
func (p *protocol) prompt() adapter.Output {
	var parts []string
	if rules := p.run.Request.Instructions.Text(); rules != "" {
		parts = append(parts, rules)
	}
	if skills := p.run.Message.Skills(); len(skills) > 0 {
		parts = append(parts, "Use the following skills: "+strings.Join(skills, ", "))
	}
	parts = append(parts, p.run.Request.Prompt)
	p.waiting = "prompt"
	fields := map[string]any{"type": p.waiting, "message": strings.Join(parts, "\n\n")}
	var images []map[string]any
	for _, part := range p.run.Message.Parts {
		if part.Kind == adapter.PartImage {
			images = append(images, map[string]any{"type": "image", "mimeType": part.MediaType, "data": part.Data})
		}
	}
	if len(images) > 0 {
		fields["images"] = images
	}
	return command(fields)
}

// failed stops the process without submitting a fallback prompt.
func (p *protocol) failed(message string, err error) adapter.Output {
	if message == "" {
		message = "Pi could not complete the request"
	}
	return adapter.Output{CloseInput: true, Events: []adapter.Event{{Kind: adapter.EventFailed, Err: err, Message: message, Usage: &p.usage}}}
}

// response advances the handshake once for each acknowledged command.
func (p *protocol) response(f frame) adapter.Output {
	if f.Command == "" || f.Command != p.waiting {
		return adapter.Output{}
	}
	p.waiting = ""
	if !f.Success {
		return p.failed(f.Error, nil)
	}
	switch f.Command {
	case "get_state":
		p.session = f.Data.SessionID
		req := p.run.Request
		if p.session == "" || req.ResumeID != "" && req.ResumeID != p.session {
			return p.failed("Pi did not open the requested session", service.ErrSessionNotFound)
		}
		p.usage.Model = f.Data.Model.key()
		if req.Model != "" && req.Model != p.usage.Model {
			provider, id, ok := strings.Cut(req.Model, "/")
			if !ok || provider == "" || id == "" {
				return p.failed("Choose a Pi provider and model", adapter.ErrInvalidInput)
			}
			p.waiting = "set_model"
			return command(map[string]any{"type": p.waiting, "provider": provider, "modelId": id})
		}
		if p.usage.Model == "" || (p.run.ModelProvider != "" && !strings.HasPrefix(p.usage.Model, p.run.ModelProvider+"/")) {
			return p.failed("Choose a model for the assigned Pi account.", adapter.ErrNotSignedIn)
		}
		return p.prompt()
	case "set_model":
		p.usage.Model = p.run.Request.Model
		return p.prompt()
	case "prompt":
		if f.Data.Disposition == "handled" {
			return p.failed("Pi handled the prompt without starting a turn", nil)
		}
		p.accepted = true
		out := adapter.Output{Events: []adapter.Event{{Kind: adapter.EventSessionIdentified, SessionID: p.session, Model: p.usage.Model}}}
		if p.run.Request.TrackInputAcceptance {
			out.Events = append(out.Events, p.content(service.Event{Type: service.EventInputAccepted, SessionID: p.session, Status: "pi_prompt_accepted"}))
		}
		return out
	}
	return adapter.Output{}
}

// content stamps each chat event with the originating conversation.
func (p *protocol) content(event service.Event) adapter.Event {
	event.Provider = service.ProviderPi
	event.ConversationID = p.run.Request.ConversationID
	event.T = time.Now().UnixMilli()
	return adapter.Event{Kind: adapter.EventContent, Content: &event}
}

// Decode streams deltas once, accounts for each completed assistant message,
// and waits for agent_settled because agent_end can precede a retry.
func (p *protocol) Decode(line []byte) (adapter.Output, error) {
	var f frame
	if err := json.Unmarshal(line, &f); err != nil {
		return adapter.Output{}, err
	}
	if f.Type == "response" {
		return p.response(f), nil
	}
	if !p.accepted {
		return adapter.Output{}, nil
	}
	var event service.Event
	switch f.Type {
	case "message_update":
		d := f.AssistantMessageEvent
		switch d.Type {
		case "text_delta":
			event.Type, event.ItemKind = service.EventAssistantTextDelta, service.ItemMessage
		case "thinking_delta":
			event.Type, event.ItemKind = service.EventReasoningDelta, service.ItemReasoning
		default:
			return adapter.Output{}, nil
		}
		event.Text = d.Delta
	case "message_end":
		if f.Message.Role == "assistant" {
			u := f.Message.Usage
			if u != nil {
				p.usage.InputTokens += u.Input
				p.usage.OutputTokens += u.Output
				p.usage.CacheReadTokens += u.CacheRead
				p.usage.CacheWriteTokens += u.CacheWrite
				p.usage.ReasoningTokens += u.Reasoning
				p.contextTokens = u.TotalTokens
				p.usage.ZeroTokens = p.usage.TotalTokens() == 0
				event.Type, event.Usage = service.EventUsageUpdated, p.usage.Raw()
			}
			p.failure = ""
			if f.Message.StopReason == "error" {
				p.failure = f.Message.ErrorMessage
				if p.failure == "" {
					p.failure = "Pi provider request failed"
				}
			}
		}
		if event.Type == "" {
			return adapter.Output{}, nil
		}
	case "auto_retry_start":
		event.Type, event.Status = service.EventTurnStatus, "retrying"
	case "tool_execution_start":
		event.Type, event.ItemKind, event.ItemID = service.EventToolStarted, service.ItemToolCall, f.ToolCallID
		event.ToolName, event.Input = f.ToolName, f.Args
	case "tool_execution_end":
		event.Type, event.ItemKind, event.ItemID = service.EventToolCompleted, service.ItemToolCall, f.ToolCallID
		event.ToolName, event.IsError = f.ToolName, f.IsError
		for _, part := range f.Result.Content {
			event.Output += part.Text
		}
	case "auto_retry_end":
		if !f.Success && f.FinalError != "" {
			p.failure = f.FinalError
		}
		return adapter.Output{}, nil
	case "agent_settled":
		if !f.Aborted && p.failure != "" {
			return p.failed(p.failure, nil), nil
		}
		return adapter.Output{CloseInput: true, Events: []adapter.Event{{
			Kind: adapter.EventTurnCompleted, Interrupted: f.Aborted, Usage: &p.usage, ContextTokens: p.contextTokens,
		}}}, nil
	default:
		return adapter.Output{}, nil
	}
	return adapter.Output{Events: []adapter.Event{p.content(event)}}, nil
}

// Send requests a native abort for an active turn. During setup the runner
// can stop the process directly.
func (p *protocol) Send(input adapter.Input) (adapter.Output, error) {
	if input.Kind == adapter.InputInterrupt && p.accepted {
		return command(map[string]any{"type": "abort"}), nil
	}
	return adapter.Output{}, adapter.ErrInputUnsupported
}
