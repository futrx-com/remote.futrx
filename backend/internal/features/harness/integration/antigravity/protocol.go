package antigravity

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

// protocol is agy's headless stream-json protocol for one run: the prompt
// goes to stdin as one user event, after which the input closes and agy runs
// that single turn; each stdout line is an init, step_update, or result
// event. https://antigravity.google/docs/cli/headless/
type protocol struct {
	req          service.RunRequest
	prompt       string
	sessionID    string
	accepted     bool
	sawText      bool
	toolStarted  map[int]bool
	toolFinished map[int]bool
}

// streamInput is the stream-json user event that carries the prompt.
type streamInput struct {
	Event   string `json:"event"`
	Message struct {
		Content string `json:"content"`
	} `json:"message"`
}

// streamOutput is one line of agy's stream-json output: an init,
// step_update, or result event, each of which may carry the conversation id.
type streamOutput struct {
	Event          string `json:"event"`
	ConversationID string `json:"conversation_id"`
	Step           struct {
		ConversationID string `json:"conversation_id"`
		Index          int    `json:"step_index"`
		State          string `json:"state"`
		Type           string `json:"step_type"`
		Text           string `json:"text_delta"`
		ToolName       string `json:"tool_name"`
		ToolInfo       struct {
			Name       string          `json:"name"`
			Parameters json.RawMessage `json:"parameters"`
			Output     json.RawMessage `json:"output"`
			Error      json.RawMessage `json:"error"`
		} `json:"tool_info"`
	} `json:"step_update"`
	Result struct {
		ConversationID string `json:"conversation_id"`
		Status         string `json:"status"`
		Response       string `json:"response"`
		Error          string `json:"error"`
	} `json:"result"`
}

// newProtocol returns the protocol of one run of req with prompt, treating
// req.ResumeID as the session already known.
func newProtocol(req service.RunRequest, prompt string) *protocol {
	return &protocol{
		req: req, prompt: prompt, sessionID: req.ResumeID,
		toolStarted: map[int]bool{}, toolFinished: map[int]bool{},
	}
}

// Start writes the prompt as one user event and closes the input, so agy
// runs a single turn; the prompt never passes through argv or a shell.
func (p *protocol) Start() (adapter.Output, error) {
	var input streamInput
	input.Event = "user"
	input.Message.Content = p.prompt
	encoded, err := json.Marshal(input)
	if err != nil {
		return adapter.Output{}, err
	}
	return adapter.Output{Writes: [][]byte{append(encoded, '\n')}, CloseInput: true}, nil
}

// Decode turns one stream-json line into events, each chat event keeping
// the line as its raw and native payload. A new conversation id identifies
// the session; with input tracking, user input DONE is acceptance evidence
// once; agent responses give text; tool steps give one start and one
// completion each; and the result completes, interrupts, or fails the turn,
// preceded by its response text when none streamed and it is not just an
// echoed context-limit error. Unknown lines become provider-native events.
func (p *protocol) Decode(line []byte) (adapter.Output, error) {
	var raw streamOutput
	if err := json.Unmarshal(line, &raw); err != nil {
		return adapter.Output{}, err
	}
	native := raw.ConversationID
	if raw.Step.ConversationID != "" {
		native = raw.Step.ConversationID
	}
	if raw.Result.ConversationID != "" {
		native = raw.Result.ConversationID
	}
	var events []adapter.Event
	content := func(kind service.EventType, fill func(*service.Event)) {
		event := service.Event{
			T: time.Now().UnixMilli(), Type: kind, Provider: service.ProviderAntigravity, ConversationID: p.req.ConversationID,
			Raw: append(json.RawMessage(nil), line...),
			Native: &service.NativeEnvelope{
				SchemaVersion: service.NativeEnvelopeSchemaVersion, Method: raw.Event, ThreadID: p.sessionID,
				Payload: append(json.RawMessage(nil), line...),
			},
		}
		if fill != nil {
			fill(&event)
		}
		events = append(events, adapter.Event{Kind: adapter.EventContent, Content: &event})
	}
	if native != "" && native != p.sessionID {
		p.sessionID = native
		events = append(events, adapter.Event{Kind: adapter.EventSessionIdentified, SessionID: native})
	}
	switch raw.Event {
	case "init":
		content(service.EventSystem, func(e *service.Event) { e.Subtype = "init" })
	case "step_update":
		p.step(raw, content)
	case "result":
		events = append(events, p.result(raw, content)...)
	}
	if len(events) == 0 {
		// Unknown events and step types keep their opaque payload for storage.
		content(service.EventProviderNative, nil)
	}
	return adapter.Output{Events: events}, nil
}

// Send refuses input: agy runs one turn per process and takes no steering,
// so an interrupt falls back to a signal.
func (p *protocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// step reports one step_update through content: input acceptance, text, or
// a tool's start and completion.
func (p *protocol) step(raw streamOutput, content func(service.EventType, func(*service.Event))) {
	step := raw.Step
	itemID := p.sessionID + ":" + strconv.Itoa(step.Index)
	switch step.Type {
	case "user_input":
		if step.State == "DONE" && p.req.TrackInputAcceptance && !p.accepted && p.sessionID != "" {
			p.accepted = true
			content(service.EventInputAccepted, func(e *service.Event) {
				e.SessionID, e.Status, e.Native.ItemID = p.sessionID, inputAcceptedStatus, itemID
			})
		}
	case "agent_response":
		if step.Text != "" {
			p.sawText = true
			content(service.EventAssistantTextDelta, func(e *service.Event) {
				e.Text, e.MessageID, e.ItemKind = step.Text, itemID, service.ItemMessage
			})
		}
	case "tool":
		name := step.ToolName
		if step.ToolInfo.Name != "" {
			name = step.ToolInfo.Name
		}
		if !p.toolStarted[step.Index] {
			p.toolStarted[step.Index] = true
			content(service.EventToolStarted, func(e *service.Event) {
				e.ItemID, e.ToolName, e.Input = itemID, name, step.ToolInfo.Parameters
			})
		}
		if step.State == "DONE" && !p.toolFinished[step.Index] {
			p.toolFinished[step.Index] = true
			content(service.EventToolCompleted, func(e *service.Event) {
				e.ItemID, e.ToolName, e.Output = itemID, name, toolOutput(step.ToolInfo.Output)
				e.IsError = len(step.ToolInfo.Error) > 0 && string(step.ToolInfo.Error) != "null"
				if e.IsError && e.Output == "" {
					e.Output = string(step.ToolInfo.Error)
				}
			})
		}
	}
}

// result returns the events of agy's result: its text when none streamed,
// then the turn's completion, interruption, or failure. agy's token counters
// can be cumulative across a session, so the completion carries only the
// model, not them.
func (p *protocol) result(raw streamOutput, content func(service.EventType, func(*service.Event))) []adapter.Event {
	result := raw.Result
	echoedLimit := result.Status != "SUCCESS" && result.Response == result.Error && compaction.LimitDiagnostic(result.Error)
	if !p.sawText && result.Response != "" && !echoedLimit {
		content(service.EventAssistantTextDelta, func(e *service.Event) {
			e.Text, e.ItemKind = result.Response, service.ItemMessage
		})
	}
	switch result.Status {
	case "SUCCESS":
		return []adapter.Event{{Kind: adapter.EventTurnCompleted, Usage: &service.Usage{Model: p.req.Model}}}
	case "CANCELLED", "CANCELED", "INTERRUPTED":
		return []adapter.Event{{Kind: adapter.EventTurnCompleted, Interrupted: true}}
	default:
		failure := adapter.Event{Kind: adapter.EventFailed, Message: result.Error}
		if failure.Message == "" {
			failure.Message = fmt.Sprintf("Antigravity returned status %q", result.Status)
		}
		switch {
		case isSignInError(result.Error):
			failure.Err = adapter.ErrNotSignedIn
		case compaction.LimitDiagnostic(result.Error):
			failure.Err = service.ErrContextLimit
		}
		return []adapter.Event{failure}
	}
}

// toolOutput returns a tool's output as text: the decoded value if it is a
// JSON string, otherwise the raw JSON.
func toolOutput(data json.RawMessage) string {
	var text string
	if json.Unmarshal(data, &text) == nil {
		return text
	}
	return string(data)
}
