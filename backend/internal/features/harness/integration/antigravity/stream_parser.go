package antigravity

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

// streamParser uses the documented headless NDJSON protocol. In particular,
// user_input DONE is acceptance evidence; init only identifies the session.
// https://antigravity.google/docs/cli/headless/
type streamParser struct {
	req          service.RunRequest
	sessionID    string
	accepted     bool
	sawText      bool
	toolStarted  map[int]bool
	toolFinished map[int]bool
}

// streamOutput is one line of agy's headless stream-json output: an init,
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
		ConversationID string  `json:"conversation_id"`
		Status         string  `json:"status"`
		Response       string  `json:"response"`
		Error          string  `json:"error"`
		Duration       float64 `json:"duration_seconds"`
	} `json:"result"`
}

// newStreamParser returns a stream-json parser for one tracked run, treating
// req.ResumeID as the session already known.
func newStreamParser(req service.RunRequest) *streamParser {
	return &streamParser{req: req, sessionID: req.ResumeID, toolStarted: map[int]bool{}, toolFinished: map[int]bool{}}
}

// ParseLine converts one stream-json line into events, each carrying the line
// as its raw and native payload. A new conversation id gives a session update;
// user input DONE gives input acceptance once; agent responses give text
// deltas; tool steps give one start and one completion each; and the result
// gives completion, interruption, or failure, preceded by its response text if
// none streamed and it is not just an echoed context-limit error. Unrecognized
// lines become provider-native events. It returns an error if the line is not
// valid JSON.
func (p *streamParser) ParseLine(line []byte) ([]service.Event, error) {
	var raw streamOutput
	if err := json.Unmarshal(line, &raw); err != nil {
		return nil, err
	}
	native := raw.ConversationID
	if raw.Step.ConversationID != "" {
		native = raw.Step.ConversationID
	}
	if raw.Result.ConversationID != "" {
		native = raw.Result.ConversationID
	}
	var events []service.Event
	event := func(kind service.EventType) service.Event {
		return service.Event{T: time.Now().UnixMilli(), Type: kind, Provider: service.ProviderAntigravity, ConversationID: p.req.ConversationID,
			Raw: append(json.RawMessage(nil), line...), Native: &service.NativeEnvelope{SchemaVersion: service.NativeEnvelopeSchemaVersion, Method: raw.Event, ThreadID: p.sessionID, Payload: append(json.RawMessage(nil), line...)}}
	}
	if native != "" && native != p.sessionID {
		p.sessionID = native
		e := event(service.EventSessionUpdated)
		e.SessionID = native
		events = append(events, e)
	}
	switch raw.Event {
	case "init":
		e := event(service.EventSystem)
		e.Subtype = "init"
		events = append(events, e)
	case "step_update":
		step := raw.Step
		itemID := p.sessionID + ":" + strconv.Itoa(step.Index)
		switch step.Type {
		case "user_input":
			if step.State == "DONE" && !p.accepted && p.sessionID != "" {
				p.accepted = true
				e := event(service.EventInputAccepted)
				e.SessionID = p.sessionID
				e.Status = "antigravity_user_input_done"
				e.Native.ItemID = itemID
				events = append(events, e)
			}
		case "agent_response":
			if step.Text != "" {
				p.sawText = true
				e := event(service.EventAssistantTextDelta)
				e.Text = step.Text
				e.MessageID = itemID
				e.ItemKind = service.ItemMessage
				events = append(events, e)
			}
		case "tool":
			name := step.ToolName
			if step.ToolInfo.Name != "" {
				name = step.ToolInfo.Name
			}
			if !p.toolStarted[step.Index] {
				p.toolStarted[step.Index] = true
				e := event(service.EventToolStarted)
				e.ItemID = itemID
				e.ToolName = name
				e.Input = step.ToolInfo.Parameters
				events = append(events, e)
			}
			if step.State == "DONE" && !p.toolFinished[step.Index] {
				p.toolFinished[step.Index] = true
				e := event(service.EventToolCompleted)
				e.ItemID = itemID
				e.ToolName = name
				e.Output = streamToolOutput(step.ToolInfo.Output)
				e.IsError = len(step.ToolInfo.Error) > 0 && string(step.ToolInfo.Error) != "null"
				if e.IsError && e.Output == "" {
					e.Output = string(step.ToolInfo.Error)
				}
				events = append(events, e)
			}
		}
	case "result":
		echoedLimit := raw.Result.Status != "SUCCESS" && raw.Result.Response == raw.Result.Error && compaction.LimitDiagnostic(raw.Result.Error)
		if !p.sawText && raw.Result.Response != "" && !echoedLimit {
			e := event(service.EventAssistantTextDelta)
			e.Text = raw.Result.Response
			e.ItemKind = service.ItemMessage
			events = append(events, e)
		}
		switch raw.Result.Status {
		case "SUCCESS":
			e := event(service.EventRunCompleted)
			// Native result counters can be cumulative across a session. Retain them
			// in the native payload; do not mislabel them as per-run token usage.
			e.Usage = service.Usage{Model: p.req.Model}.Raw()
			events = append(events, e)
		case "CANCELLED", "CANCELED", "INTERRUPTED":
			e := event(service.EventRunInterrupted)
			e.Status = "interrupted"
			events = append(events, e)
		default:
			e := event(service.EventRunFailed)
			e.Message = raw.Result.Error
			if e.Message == "" {
				e.Message = fmt.Sprintf("Antigravity returned status %q", raw.Result.Status)
			}
			events = append(events, e)
		}
	}
	// Unknown events/step types still retain their opaque payload for storage.
	if len(events) == 0 {
		events = append(events, event(service.EventProviderNative))
	}
	return events, nil
}

// streamToolOutput returns a tool's output as text: the decoded value if it is
// a JSON string, otherwise the raw JSON.
func streamToolOutput(data json.RawMessage) string {
	var text string
	if json.Unmarshal(data, &text) == nil {
		return text
	}
	return string(data)
}
