package opencode

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// protocol keeps one outstanding client request. Agent requests have a
// separate ID space and can arrive while session/prompt is pending.
type protocol struct {
	run           adapter.Run
	waiting       string
	session       string
	model         string
	accepted      bool
	contextTokens int64
	pending       map[string]permission
}

// packet is one JSON-RPC response, notification, or server request.
type packet struct {
	ID     json.RawMessage
	Method string
	Error  *struct {
		Code    int
		Message string
	}
	Result struct {
		SessionID     string
		ConfigOptions []struct {
			ID           string
			CurrentValue string
		}
		StopReason string
		Usage      *struct{ InputTokens, OutputTokens, CachedReadTokens, CachedWriteTokens, ThoughtTokens int64 }
	}
	Params struct {
		SessionID string
		Update    struct {
			SessionUpdate, MessageID, ToolCallID, Title, Status string
			Used                                                int64
			RawInput                                            json.RawMessage
			Content                                             json.RawMessage
		}
		ToolCall struct {
			Title    string
			RawInput json.RawMessage
		}
		Options []struct{ Kind, OptionID string }
	}
}

// permission remembers the precise request ID and options offered by the CLI.
type permission struct {
	id            json.RawMessage
	allow, reject string
}

// write encodes a single ACP frame for the runner.
func write(frame map[string]any) adapter.Output {
	frame["jsonrpc"] = "2.0"
	data, _ := json.Marshal(frame)
	return adapter.Output{Writes: [][]byte{append(data, '\n')}}
}

// request uses the method as a unique string ID for this turn.
func (p *protocol) request(method string, params map[string]any) adapter.Output {
	p.waiting = method
	return write(map[string]any{"method": method, "id": method, "params": params})
}

// Start negotiates ACP v1 without delegating filesystem or terminal access.
func (p *protocol) Start() (adapter.Output, error) {
	return p.request("initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}), nil
}

// Decode advances only on a matching response. Resume avoids replaying
// saved messages already shown by Remote.
func (p *protocol) Decode(line []byte) (adapter.Output, error) {
	var msg packet
	if err := json.Unmarshal(line, &msg); err != nil {
		return adapter.Output{}, err
	}
	if msg.Method != "" {
		return p.notification(msg), nil
	}
	var id string
	if json.Unmarshal(msg.ID, &id) != nil || id == "" || id != p.waiting {
		return adapter.Output{}, nil
	}
	p.waiting = ""
	if msg.Error != nil {
		var err error
		if msg.Error.Code == -32000 {
			err = adapter.ErrNotSignedIn
		}
		if id == "session/resume" && strings.Contains(strings.ToLower(msg.Error.Message), "session not found") {
			err = service.ErrSessionNotFound
		}
		return failed("OpenCode "+id+": "+msg.Error.Message, err), nil
	}
	req := p.run.Request
	switch id {
	case "initialize":
		params := map[string]any{"cwd": req.Cwd, "mcpServers": []any{}}
		if req.ResumeID != "" {
			params["sessionId"] = req.ResumeID
			return p.request("session/resume", params), nil
		}
		return p.request("session/new", params), nil
	case "session/new", "session/resume":
		p.session = msg.Result.SessionID
		if id == "session/resume" {
			p.session = req.ResumeID
		}
		if p.session == "" {
			return failed("OpenCode did not return a session ID", nil), nil
		}
		for _, option := range msg.Result.ConfigOptions {
			if option.ID == "model" {
				p.model = option.CurrentValue
			}
		}
		mode := "build"
		if req.Mode == service.RunModePlan {
			mode = "plan"
		}
		return p.request("session/set_mode", map[string]any{"sessionId": p.session, "modeId": mode}), nil
	case "session/set_mode":
		if req.Model != "" {
			return p.request("session/set_config_option", map[string]any{"sessionId": p.session, "configId": "model", "value": req.Model}), nil
		}
		if p.run.ModelProvider != "" && !strings.HasPrefix(p.model, p.run.ModelProvider+"/") {
			return failed("Choose a model for the assigned OpenCode account", adapter.ErrInvalidInput), nil
		}
		return p.prompt(), nil
	case "session/set_config_option":
		p.model = req.Model
		return p.prompt(), nil
	case "session/prompt":
		reason := msg.Result.StopReason
		usage := service.Usage{Model: p.model}
		if u := msg.Result.Usage; u != nil {
			usage = service.NormalizeInclusiveInput(service.Usage{
				TokensReported: true, Model: p.model, InputTokens: u.InputTokens, OutputTokens: u.OutputTokens,
				CacheReadTokens: u.CachedReadTokens, CacheWriteTokens: u.CachedWriteTokens, ReasoningTokens: u.ThoughtTokens,
			})
		}
		if reason != "end_turn" && reason != "cancelled" {
			var err error
			if reason == "model_context_window_exceeded" {
				err = service.ErrContextLimit
			}
			stopped := failed("OpenCode stopped: "+reason, err)
			stopped.Events[0].Usage = &usage
			return stopped, nil
		}
		return adapter.Output{CloseInput: true, Events: []adapter.Event{{Kind: adapter.EventTurnCompleted, Interrupted: reason == "cancelled", ContextTokens: p.contextTokens, Usage: &usage}}}, nil
	}
	return adapter.Output{}, nil
}

// failed terminates a rejected request without sending the next one.
func failed(message string, err error) adapter.Output {
	return adapter.Output{CloseInput: true, Events: []adapter.Event{{Kind: adapter.EventFailed, Message: message, Err: err}}}
}

// prompt keeps platform guidance and skill selection alongside the user
// message. OpenCode reads the workspace's AGENTS.md itself.
func (p *protocol) prompt() adapter.Output {
	req := p.run.Request
	var parts []map[string]string
	add := func(text string) {
		if text != "" {
			parts = append(parts, map[string]string{"type": "text", "text": text})
		}
	}
	add(req.Instructions.Platform)
	if skills := p.run.Message.Skills(); len(skills) > 0 {
		add("Use the following skills: " + strings.Join(skills, ", "))
	}
	add(req.Prompt)
	out := p.request("session/prompt", map[string]any{"sessionId": p.session, "prompt": parts})
	out.Events = []adapter.Event{{Kind: adapter.EventSessionIdentified, SessionID: p.session, Model: p.model}}
	return out
}

// notification routes server requests separately from streamed updates.
func (p *protocol) notification(msg packet) adapter.Output {
	if len(msg.ID) > 0 {
		if msg.Method == "session/request_permission" && p.waiting == "session/prompt" && msg.Params.SessionID == p.session {
			return p.ask(msg)
		}
		return write(map[string]any{"id": msg.ID, "error": map[string]any{"code": -32601, "message": "Unsupported ACP request"}})
	}
	if msg.Method != "session/update" || p.waiting != "session/prompt" || msg.Params.SessionID != p.session {
		return adapter.Output{}
	}
	u := msg.Params.Update
	e := service.Event{Provider: service.ProviderOpenCode, T: time.Now().UnixMilli(), ConversationID: p.run.Request.ConversationID}
	switch u.SessionUpdate {
	case "usage_update":
		p.contextTokens = u.Used
		return adapter.Output{}
	case "agent_message_chunk", "agent_thought_chunk":
		var chunk struct{ Text string }
		if json.Unmarshal(u.Content, &chunk) != nil || chunk.Text == "" {
			return adapter.Output{}
		}
		e.Type, e.ItemKind, e.Text, e.MessageID = service.EventAssistantTextDelta, service.ItemMessage, chunk.Text, u.MessageID
		if u.SessionUpdate == "agent_thought_chunk" {
			e.Type, e.ItemKind = service.EventReasoningDelta, service.ItemReasoning
		}
	case "tool_call", "tool_call_update":
		e.ItemID, e.ToolName, e.Input, e.ItemKind = u.ToolCallID, u.Title, u.RawInput, service.ItemToolCall
		if u.Status == "completed" || u.Status == "failed" {
			e.Type, e.IsError = service.EventToolCompleted, u.Status == "failed"
			var blocks []struct{ Content struct{ Text string } }
			if json.Unmarshal(u.Content, &blocks) == nil {
				for _, block := range blocks {
					e.Output += block.Content.Text
				}
			}
		} else if u.SessionUpdate == "tool_call" {
			e.Type = service.EventToolStarted
		} else {
			return adapter.Output{}
		}
	default:
		return adapter.Output{}
	}
	var out adapter.Output
	if p.run.Request.TrackInputAcceptance && !p.accepted {
		p.accepted = true
		out.Events = append(out.Events, adapter.Event{Kind: adapter.EventContent, Content: &service.Event{Type: service.EventInputAccepted, SessionID: p.session, Status: "opencode_response"}})
	}
	out.Events = append(out.Events, adapter.Event{Kind: adapter.EventContent, Content: &e})
	return out
}

// ask exposes the command or action before sending any permission response.
func (p *protocol) ask(msg packet) adapter.Output {
	// The CLI restarts request numbering at zero for every process.
	id := uuid.NewString()
	choice := permission{id: msg.ID}
	for _, opt := range msg.Params.Options {
		switch opt.Kind {
		case "allow_once":
			choice.allow = opt.OptionID
		case "reject_once":
			choice.reject = opt.OptionID
		}
	}
	p.pending[id] = choice
	call := msg.Params.ToolCall
	var details struct{ Command, Cwd, Description string }
	_ = json.Unmarshal(call.RawInput, &details)
	payload, _ := json.Marshal(map[string]any{
		"action": call.Title, "input": call.RawInput,
		"command": details.Command, "cwd": details.Cwd, "description": details.Description,
	})
	interaction := &adapter.Interaction{ID: id, Method: msg.Method, Payload: payload, Kind: adapter.InteractionApproval}
	return adapter.Output{Events: []adapter.Event{{Kind: adapter.EventInteractionRequested, Interaction: interaction}}}
}

// Send cancels the active prompt or answers a specific permission request.
// Never translate session consent into OpenCode's persistent "always".
func (p *protocol) Send(input adapter.Input) (adapter.Output, error) {
	if input.Kind == adapter.InputInterrupt && p.waiting == "session/prompt" {
		return write(map[string]any{"method": "session/cancel", "params": map[string]string{"sessionId": p.session}}), nil
	}
	answer := input.Answer
	choice, ok := p.pending[answer.ID]
	if input.Kind != adapter.InputAnswer || !ok {
		return adapter.Output{}, adapter.ErrInputUnsupported
	}
	delete(p.pending, answer.ID)
	var result struct{ Decision string }
	option, status := "", "cancelled"
	if len(answer.Error) == 0 && json.Unmarshal(answer.Result, &result) == nil {
		switch result.Decision {
		case "accept", "acceptForSession":
			option = choice.allow
		case "decline":
			option = choice.reject
		}
	}
	outcome := map[string]string{"outcome": "cancelled"}
	if option != "" {
		outcome = map[string]string{"outcome": "selected", "optionId": option}
		status = "denied"
		if option == choice.allow {
			status = "approved"
		}
	}
	out := write(map[string]any{"id": choice.id, "result": map[string]any{"outcome": outcome}})
	out.Events = []adapter.Event{{Kind: adapter.EventInteractionResolved, Interaction: &adapter.Interaction{ID: answer.ID, Method: "session/request_permission", Status: status}}}
	return out, nil
}
