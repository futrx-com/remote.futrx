package deepseek

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// protocol tracks dsh headless --json output for one task. The CLI bounds
// intermediate text but repeats the last assistant message losslessly in final.
type protocol struct {
	req           service.RunRequest
	session       string
	usage         service.Usage
	contextTokens int64
	stepText      strings.Builder
	lastText      string
}

// record is one line from the pinned headless profile.
type record struct {
	Type, Phase, SessionID, Text, CallID, Tool, Status, Result string
	Input                                                      json.RawMessage
	Usage                                                      *struct{ InputTokens, OutputTokens, CacheReadTokens, CacheWriteTokens, ReasoningTokens int64 }
	Reason                                                     struct {
		Kind  string
		Error struct{ Code, Message string }
	}
}

// Start sends the full instructions and task verbatim through the pipe.
func (p *protocol) Start() (adapter.Output, error) {
	prompt := p.req.Prompt
	if rules := p.req.Instructions.Text(); rules != "" {
		prompt = rules + "\n\n" + prompt
	}
	return adapter.Output{Writes: [][]byte{[]byte(prompt)}, CloseInput: true}, nil
}

// Send delegates interruption to the runner's process signal.
func (*protocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// Decode projects committed assistant messages, tool activity and per-step
// usage. A turn_end status alone is not proof of success.
func (p *protocol) Decode(line []byte) (adapter.Output, error) {
	var r record
	if err := json.Unmarshal(line, &r); err != nil {
		return adapter.Output{}, err
	}
	var out adapter.Output
	emit := func(e service.Event) {
		e.Provider = service.ProviderDeepSeek
		e.T = time.Now().UnixMilli()
		e.ConversationID = p.req.ConversationID
		out.Events = append(out.Events, adapter.Event{Kind: adapter.EventContent, Content: &e})
	}
	switch r.Type {
	case "session":
		p.session = r.SessionID
		out.Events = append(out.Events, adapter.Event{Kind: adapter.EventSessionIdentified, SessionID: p.session, Model: p.usage.Model})
	case "status":
		switch r.Phase {
		case "turn_start":
			out.Events = append(out.Events, adapter.Event{Kind: adapter.EventTurnStarted})
			if p.req.TrackInputAcceptance {
				emit(service.Event{Type: service.EventInputAccepted, SessionID: p.session, Status: "deepseek_turn_started"})
			}
		case "step_start":
			p.stepText.Reset()
		case "step_end":
			u := r.Usage
			if u == nil {
				break
			}
			p.usage.InputTokens += u.InputTokens
			p.usage.OutputTokens += u.OutputTokens
			p.usage.CacheReadTokens += u.CacheReadTokens
			p.usage.CacheWriteTokens += u.CacheWriteTokens
			p.usage.ReasoningTokens += u.ReasoningTokens
			p.usage.ZeroTokens = p.usage.TotalTokens() == 0
			emit(service.Event{Type: service.EventUsageUpdated, Usage: p.usage.Raw()})
			p.contextTokens = u.InputTokens + u.CacheReadTokens + u.CacheWriteTokens + u.OutputTokens
		}
	case "thinking":
		emit(service.Event{Type: service.EventReasoningDelta, ItemKind: service.ItemReasoning, Text: r.Text})
	case "text":
		p.stepText.WriteString(r.Text)
		p.lastText = p.stepText.String()
		emit(service.Event{Type: service.EventAssistantTextDelta, ItemKind: service.ItemMessage, Text: r.Text})
	case "tool_call":
		emit(service.Event{Type: service.EventToolStarted, ItemKind: service.ItemToolCall, ItemID: r.CallID, ToolName: r.Tool, Input: r.Input})
	case "tool_result":
		emit(service.Event{Type: service.EventToolCompleted, ItemKind: service.ItemToolCall, ItemID: r.CallID, Output: r.Result, IsError: r.Status == "error"})
	case "final":
		if r.Reason.Kind != "completed" || p.session == "" || p.session != r.SessionID {
			message := r.Reason.Error.Message
			if message == "" {
				message = "DeepSeek Harness did not complete the task"
			}
			var err error
			if r.Reason.Error.Code == "MISSING_CREDENTIAL" {
				err = adapter.ErrNotSignedIn
			}
			out.Events = append(out.Events, adapter.Event{Kind: adapter.EventFailed, Err: err, Message: message, Usage: &p.usage})
			break
		}
		if tail := strings.TrimPrefix(r.Text, p.lastText); tail != "" {
			emit(service.Event{Type: service.EventAssistantTextDelta, ItemKind: service.ItemMessage, Text: tail})
		}
		out.Events = append(out.Events, adapter.Event{Kind: adapter.EventTurnCompleted, Usage: &p.usage, ContextTokens: p.contextTokens})
	}
	return out, nil
}
