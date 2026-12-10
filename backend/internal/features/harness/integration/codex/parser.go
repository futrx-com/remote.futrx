package codex

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Parser converts `codex exec --json` JSONL events into normalized agent
// events. Codex emits whole item snapshots; this parser keeps per-item text
// state so the chat UI can continue to consume deltas.
type Parser struct {
	req          service.RunRequest
	sawSessionID string
	itemText     map[string]string
}

// streamMsg is one JSONL event from `codex exec --json`, such as
// thread.started, item.completed, or turn.failed.
type streamMsg struct {
	Type     string          `json:"type"`
	ThreadID string          `json:"thread_id,omitempty"`
	Item     codexItem       `json:"item,omitempty"`
	Usage    json.RawMessage `json:"usage,omitempty"`
	Message  string          `json:"message,omitempty"`
	Error    struct {
		Message string `json:"message,omitempty"`
	} `json:"error,omitempty"`
}

// codexItem is the item snapshot an item event carries: a message, reasoning,
// command, MCP or collab tool call, file change, web search, or error, with
// its original JSON in Raw.
type codexItem struct {
	ID               string          `json:"id,omitempty"`
	Type             string          `json:"type,omitempty"`
	Text             string          `json:"text,omitempty"`
	Command          string          `json:"command,omitempty"`
	AggregatedOutput string          `json:"aggregated_output,omitempty"`
	ExitCode         *int            `json:"exit_code,omitempty"`
	Status           string          `json:"status,omitempty"`
	Server           string          `json:"server,omitempty"`
	Tool             string          `json:"tool,omitempty"`
	Arguments        json.RawMessage `json:"arguments,omitempty"`
	Result           struct {
		Content           []json.RawMessage `json:"content,omitempty"`
		StructuredContent json.RawMessage   `json:"structured_content,omitempty"`
	} `json:"result,omitempty"`
	Error struct {
		Message string `json:"message,omitempty"`
	} `json:"error,omitempty"`
	Changes json.RawMessage `json:"changes,omitempty"`
	Query   string          `json:"query,omitempty"`
	Action  json.RawMessage `json:"action,omitempty"`
	Message string          `json:"message,omitempty"`
	Raw     json.RawMessage `json:"-"`
}

// NewParser returns a Parser for req's run, defaulting the provider to Codex
// and treating req.ResumeID as the session already known.
func NewParser(req service.RunRequest) *Parser {
	if req.Provider == "" {
		req.Provider = service.ProviderCodex
	}
	return &Parser{
		req:          req,
		sawSessionID: req.ResumeID,
		itemText:     map[string]string{},
	}
}

// ParseLine decodes one JSONL line and returns the normalized events it
// yields, possibly none. It returns an error only when the line is not valid
// JSON.
func (p *Parser) ParseLine(line []byte) ([]service.Event, error) {
	rawLine := append(json.RawMessage(nil), line...)
	var raw streamMsg
	if err := json.Unmarshal(line, &raw); err != nil {
		return nil, err
	}

	now := time.Now().UnixMilli()
	events := make([]service.Event, 0, 3)

	switch raw.Type {
	case "thread.started":
		if raw.ThreadID != "" && raw.ThreadID != p.sawSessionID {
			p.sawSessionID = raw.ThreadID
			events = append(events, p.event(now, service.EventSessionUpdated, rawLine, func(ev *service.Event) {
				ev.SessionID = raw.ThreadID
			}))
		}

	case "item.started":
		events = append(events, p.itemStarted(now, rawLine, raw.Item)...)

	case "item.updated":
		events = append(events, p.itemUpdated(now, rawLine, raw.Item)...)

	case "item.completed":
		events = append(events, p.itemCompleted(now, rawLine, raw.Item)...)

	case "turn.completed":
		events = append(events, p.event(now, service.EventRunCompleted, rawLine, func(ev *service.Event) {
			ev.Usage = p.normalizeUsage(raw.Usage)
		}))

	case "turn.failed":
		message := strings.TrimSpace(raw.Error.Message)
		if message == "" {
			message = "Codex turn failed"
		}
		events = append(events, p.event(now, service.EventRunFailed, rawLine, func(ev *service.Event) {
			ev.Message = message
			ev.IsError = true
		}))

	case "error":
		message := strings.TrimSpace(raw.Message)
		if message == "" {
			message = strings.TrimSpace(raw.Error.Message)
		}
		if message == "" {
			message = "Codex stream error"
		}
		events = append(events, p.event(now, service.EventError, rawLine, func(ev *service.Event) {
			ev.Message = message
			ev.IsError = true
		}))
	}

	return events, nil
}

// itemStarted turns a started command, MCP or collab tool call, or web search
// into a tool-started event. Other item types yield none.
func (p *Parser) itemStarted(now int64, raw json.RawMessage, item codexItem) []service.Event {
	switch item.Type {
	case "command_execution":
		return []service.Event{p.toolStarted(now, raw, item.ID, "Bash", mustJSON(map[string]any{
			"command": item.Command,
		}))}
	case "mcp_tool_call":
		return []service.Event{p.toolStarted(now, raw, item.ID, mcpToolName(item), item.Arguments)}
	case "collab_tool_call":
		return []service.Event{p.toolStarted(now, raw, item.ID, "Collab:"+item.Tool, item.Raw)}
	case "web_search":
		return []service.Event{p.toolStarted(now, raw, item.ID, "WebSearch", mustJSON(map[string]any{
			"query":  item.Query,
			"action": item.Action,
		}))}
	default:
		return nil
	}
}

// itemUpdated turns an updated message or reasoning item into a text delta.
// Other item types yield none.
func (p *Parser) itemUpdated(now int64, raw json.RawMessage, item codexItem) []service.Event {
	switch item.Type {
	case "agent_message":
		return p.textDelta(now, raw, item, service.EventAssistantTextDelta, service.ItemMessage)
	case "reasoning":
		return p.textDelta(now, raw, item, service.EventReasoningDelta, service.ItemReasoning)
	default:
		return nil
	}
}

// itemCompleted turns a finished item into events: the remaining text delta
// for a message or reasoning, a tool completion for a command, tool call, or
// web search, a tool start and completion for a file change, and a system
// warning for an error item.
func (p *Parser) itemCompleted(now int64, raw json.RawMessage, item codexItem) []service.Event {
	switch item.Type {
	case "agent_message":
		return p.textDelta(now, raw, item, service.EventAssistantTextDelta, service.ItemMessage)
	case "reasoning":
		return p.textDelta(now, raw, item, service.EventReasoningDelta, service.ItemReasoning)
	case "command_execution":
		return []service.Event{p.toolCompleted(now, raw, item.ID, item.AggregatedOutput, toolFailed(item))}
	case "mcp_tool_call":
		return []service.Event{p.toolCompleted(now, raw, item.ID, mcpOutput(item), item.Status == "failed" || item.Error.Message != "")}
	case "collab_tool_call":
		return []service.Event{p.toolCompleted(now, raw, item.ID, collabOutput(item), item.Status == "failed")}
	case "file_change":
		input := mustJSON(map[string]any{"changes": item.Changes, "status": item.Status})
		return []service.Event{
			p.toolStarted(now, raw, item.ID, "Patch", input),
			p.toolCompleted(now, raw, item.ID, item.Status, item.Status == "failed"),
		}
	case "web_search":
		return []service.Event{p.toolCompleted(now, raw, item.ID, strings.TrimSpace(item.Query), false)}
	case "error":
		if item.Message != "" {
			return []service.Event{p.event(now, service.EventSystem, raw, func(ev *service.Event) {
				ev.Subtype = "codex_warning"
				ev.Message = item.Message
				ev.ItemKind = service.ItemSystem
			})}
		}
	}
	return nil
}

// textDelta returns the text an item snapshot adds to the last snapshot of the
// same item as one eventType event, and remembers the new text. When the text
// does not extend the previous snapshot, all of it is sent. Empty or unchanged
// text yields no event.
func (p *Parser) textDelta(
	now int64,
	raw json.RawMessage,
	item codexItem,
	eventType service.EventType,
	kind service.ItemKind,
) []service.Event {
	text := item.Text
	if text == "" {
		return nil
	}
	id := item.ID
	if id == "" {
		id = string(kind)
	}
	prev := p.itemText[id]
	delta := text
	if strings.HasPrefix(text, prev) {
		delta = text[len(prev):]
	}
	p.itemText[id] = text
	if delta == "" {
		return nil
	}
	return []service.Event{p.event(now, eventType, raw, func(ev *service.Event) {
		ev.ItemID = item.ID
		ev.ItemKind = kind
		ev.Text = delta
	})}
}

// toolStarted builds a tool-started event for tool call id with its name and
// input, naming the tool "CodexTool" when name is blank.
func (p *Parser) toolStarted(
	now int64,
	raw json.RawMessage,
	id string,
	name string,
	input json.RawMessage,
) service.Event {
	return p.event(now, service.EventToolStarted, raw, func(ev *service.Event) {
		ev.ItemKind = service.ItemToolCall
		ev.ItemID = id
		ev.ToolName = strings.TrimSpace(name)
		if ev.ToolName == "" {
			ev.ToolName = "CodexTool"
		}
		ev.Input = input
	})
}

// toolCompleted builds a tool-completed event for tool call id with its output
// and error flag.
func (p *Parser) toolCompleted(
	now int64,
	raw json.RawMessage,
	id string,
	output string,
	isError bool,
) service.Event {
	return p.event(now, service.EventToolCompleted, raw, func(ev *service.Event) {
		ev.ItemKind = service.ItemToolCall
		ev.ItemID = id
		ev.Output = output
		ev.IsError = isError
	})
}

// event builds a Codex event of type_ for the run's conversation with raw as
// its source line, and lets fn fill in the type-specific fields.
func (p *Parser) event(
	now int64,
	type_ service.EventType,
	raw json.RawMessage,
	fn func(*service.Event),
) service.Event {
	ev := service.Event{
		T:              now,
		Type:           type_,
		Provider:       service.ProviderCodex,
		ConversationID: p.req.ConversationID,
		Raw:            raw,
	}
	if fn != nil {
		fn(&ev)
	}
	return ev
}

// UnmarshalJSON decodes the item and keeps a copy of its original JSON in Raw.
func (i *codexItem) UnmarshalJSON(data []byte) error {
	type alias codexItem
	var a alias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	*i = codexItem(a)
	i.Raw = append(json.RawMessage(nil), data...)
	return nil
}

// toolFailed reports whether a command item failed, was declined, or exited
// non-zero.
func toolFailed(item codexItem) bool {
	if item.Status == "failed" || item.Status == "declined" {
		return true
	}
	return item.ExitCode != nil && *item.ExitCode != 0
}

// mcpToolName names an MCP tool call "server/tool", or whichever of the two is
// set.
func mcpToolName(item codexItem) string {
	if item.Server == "" {
		return item.Tool
	}
	if item.Tool == "" {
		return item.Server
	}
	return item.Server + "/" + item.Tool
}

// mcpOutput returns an MCP tool call's error message, or else its result: the
// text of its content blocks, the raw JSON of non-text blocks, or its
// structured content when it has no content.
func mcpOutput(item codexItem) string {
	if item.Error.Message != "" {
		return item.Error.Message
	}
	var out strings.Builder
	for _, raw := range item.Result.Content {
		var block struct {
			Type string `json:"type,omitempty"`
			Text string `json:"text,omitempty"`
		}
		if err := json.Unmarshal(raw, &block); err == nil && block.Text != "" {
			out.WriteString(block.Text)
			continue
		}
		if len(raw) > 0 {
			if out.Len() > 0 {
				out.WriteByte('\n')
			}
			out.WriteString(string(raw))
		}
	}
	if out.Len() > 0 {
		return out.String()
	}
	if len(item.Result.StructuredContent) > 0 {
		return string(item.Result.StructuredContent)
	}
	return ""
}

// collabOutput returns a collab tool call's error message, or else its status.
func collabOutput(item codexItem) string {
	if item.Error.Message != "" {
		return item.Error.Message
	}
	if item.Status != "" {
		return item.Status
	}
	return ""
}

// normalizeUsage folds `turn.completed.usage` into the shared usage shape.
// ParseUsage converts Codex's inclusive input count into disjoint uncached,
// cache-read, and cache-write buckets. Codex reports no price, so cost stays
// unknown here and is estimated from the price table downstream.
func (p *Parser) normalizeUsage(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	usage, ok := service.ParseUsage(raw)
	if !ok {
		return raw
	}
	usage = service.NormalizeInclusiveInput(usage)
	usage.Model = p.req.Model
	return usage.Raw()
}

// mustJSON marshals v, or returns a JSON object holding the error message when
// marshaling fails.
func mustJSON(v any) json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(fmt.Sprintf(`{"error":%q}`, err.Error()))
	}
	return data
}
