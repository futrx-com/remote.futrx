package codex

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// appServerSubagentTracker follows the subagent threads the app server
// multiplexes onto the parent run's stream. Each subagent becomes one
// collaboration event (item ID "subagent:<thread>") re-emitted with its
// current state, so subagent messages, usage, and turn completion never count
// as the parent's.
type appServerSubagentTracker struct {
	parser       *appServerEventParser
	rootThreadID string
	states       map[string]*appServerSubagentState
}

// appServerSubagentState is the accumulated view of one subagent thread: its
// nickname, role, status, last message, and tool calls.
type appServerSubagentState struct {
	usage         *appServerEventParser
	model         string
	held          bool
	activeTurn    bool
	threadID      string
	name          string
	role          string
	status        string
	message       string
	toolOrder     []string
	tools         map[string]*appServerSubagentTool
	failedToolIDs map[string]struct{}
}

// appServerSubagentTool is one tool call made by a subagent, as listed in its
// collaboration event data, with its timing and outcome.
type appServerSubagentTool struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Status      string          `json:"status"`
	Input       json.RawMessage `json:"input,omitempty"`
	Output      string          `json:"output,omitempty"`
	IsError     bool            `json:"isError,omitempty"`
	StartedAt   int64           `json:"startedAt,omitempty"`
	CompletedAt int64           `json:"completedAt,omitempty"`
	DurationMs  *int64          `json:"durationMs,omitempty"`
}

// newAppServerSubagentTracker returns a tracker that builds its events with
// parser.
func newAppServerSubagentTracker(parser *appServerEventParser) *appServerSubagentTracker {
	return &appServerSubagentTracker{
		parser: parser,
		states: make(map[string]*appServerSubagentState),
	}
}

// ParseNotification updates the subagent thread a notification belongs to from
// its thread, turn, and item notifications. It returns the subagent's
// collaboration event when its state changed and a native event otherwise.
// rootThreadID is the parent run's thread.
func (tracker *appServerSubagentTracker) ParseNotification(
	rootThreadID string,
	method string,
	raw json.RawMessage,
) []service.Event {
	now := time.Now().UnixMilli()
	if rootThreadID != "" {
		tracker.rootThreadID = rootThreadID
	}
	ids := nativeIDs(raw)
	if ids.ThreadID == "" {
		return tracker.parser.nativeEvent(now, method, raw)
	}
	state := tracker.state(ids.ThreadID)
	changed := false

	switch method {
	case "thread/tokenUsage/updated":
		var params appServerTokenUsageParams
		if json.Unmarshal(raw, &params) != nil || params.TokenUsage.Last == nil {
			break
		}
		if state.usage == nil {
			state.usage = newAppServerEventParser(service.RunRequest{Model: state.model}, tracker.parser.providerLabel)
		}
		state.usage.recordUsage(params.TokenUsage)
		return []service.Event{tracker.parser.event(now, method, service.EventUsageUpdated, raw, func(e *service.Event) {
			e.Subtype, e.ItemID, e.Model = "subagent", ids.ThreadID, state.model
			e.Usage = cloneRaw(state.usage.lastUsage)
		})}
	case "thread/started":
		var params appServerThreadStartedParams
		if json.Unmarshal(raw, &params) == nil {
			state.model = params.Thread.Model
			state.name = stringValue(params.Thread.AgentNickname)
			state.role = stringValue(params.Thread.AgentRole)
			changed = true
		}

	case "thread/status/changed":
		var params appServerThreadStatusParams
		if json.Unmarshal(raw, &params) == nil {
			nextStatus := subagentThreadStatus(params.Status.Type)
			// An idle thread notification commonly follows turn/completed. Keep
			// the authoritative terminal turn status, while still allowing a
			// later active/turn-started notification to represent a follow-up.
			if nextStatus != "idle" || !isTerminalSubagentStatus(state.status) {
				state.status = nextStatus
			}
			changed = true
		}

	case "turn/started":
		state.activeTurn = true
		state.status = "inProgress"
		changed = true

	case "turn/completed":
		state.activeTurn = false
		var params appServerTurnCompletedParams
		if json.Unmarshal(raw, &params) == nil {
			state.status = strings.TrimSpace(params.Turn.Status)
			if state.status == "" {
				state.status = "completed"
			}
			state.captureMessages(params.Turn.Items)
			changed = true
		}

	case "item/started", "item/completed":
		var params appServerItemParams
		if json.Unmarshal(raw, &params) != nil {
			break
		}
		if params.Item.Type == "agentMessage" || params.Item.Type == "plan" {
			if method == "item/completed" && strings.TrimSpace(params.Item.Text) != "" {
				state.message = params.Item.Text
				changed = true
			}
			break
		}
		if subagentWorkItem(params.Item.Type) {
			state.updateTool(params.Item, method == "item/completed", now)
			if !isTerminalSubagentStatus(state.status) {
				state.status = "inProgress"
			}
			changed = true
		}
	}

	if !changed {
		return tracker.parser.nativeEvent(now, method, raw)
	}
	return []service.Event{tracker.event(now, rootThreadID, method, raw, state)}
}

// busy reports a child with explicit evidence of an unfinished turn.
func (tracker *appServerSubagentTracker) busy() bool {
	for _, state := range tracker.states {
		if state.held {
			return true
		}
	}
	return false
}

// Finalize gives every subagent that has not reached a terminal status a final
// status derived from the parent's rootStatus and returns their collaboration
// events in thread ID order. When the parent completed, an idle subagent
// counts as completed and a busy one as "turnEnded".
func (tracker *appServerSubagentTracker) Finalize(rootStatus string) []service.Event {
	threadIDs := make([]string, 0, len(tracker.states))
	for threadID := range tracker.states {
		threadIDs = append(threadIDs, threadID)
	}
	sort.Strings(threadIDs)

	var events []service.Event
	for _, threadID := range threadIDs {
		state := tracker.states[threadID]
		if isTerminalSubagentStatus(state.status) {
			continue
		}
		nextStatus := rootStatus
		if rootStatus == "completed" {
			if state.status == "idle" {
				nextStatus = "completed"
			} else {
				nextStatus = "turnEnded"
			}
		}
		state.status = nextStatus
		events = append(events, tracker.syntheticEvent(state))
	}
	return events
}

// state returns the state of threadID, creating it as in progress on first
// sight.
func (tracker *appServerSubagentTracker) state(threadID string) *appServerSubagentState {
	if state := tracker.states[threadID]; state != nil {
		return state
	}
	state := &appServerSubagentState{
		threadID:      threadID,
		status:        "inProgress",
		tools:         make(map[string]*appServerSubagentTool),
		failedToolIDs: make(map[string]struct{}),
	}
	tracker.states[threadID] = state
	return state
}

// event builds the subagent's collaboration event for a notification, with the
// state's label, status, and data.
func (tracker *appServerSubagentTracker) event(
	now int64,
	rootThreadID string,
	method string,
	raw json.RawMessage,
	state *appServerSubagentState,
) service.Event {
	return tracker.parser.event(now, method, service.EventCollaboration, raw, func(event *service.Event) {
		event.ItemID = subagentEventID(state.threadID)
		event.ItemKind = service.ItemToolCall
		event.ToolName = state.label()
		event.Status = state.status
		event.Data = state.data(rootThreadID)
	})
}

// syntheticEvent builds the subagent's collaboration event without a source
// notification, for the final statuses Finalize assigns.
func (tracker *appServerSubagentTracker) syntheticEvent(state *appServerSubagentState) service.Event {
	return service.Event{
		T:              time.Now().UnixMilli(),
		Type:           service.EventCollaboration,
		Provider:       tracker.parser.req.Provider,
		ConversationID: tracker.parser.req.ConversationID,
		ItemID:         subagentEventID(state.threadID),
		ItemKind:       service.ItemToolCall,
		ToolName:       state.label(),
		Status:         state.status,
		Data:           state.data(tracker.rootThreadID),
	}
}

// data renders the state as collaboration event data shaped like a
// collabAgentToolCall item (receiverThreadIds, agentsStates, senderThreadId),
// plus the tool list and the tool and failure counts.
func (state *appServerSubagentState) data(rootThreadID string) json.RawMessage {
	agentState := map[string]any{"status": state.status}
	if strings.TrimSpace(state.message) != "" {
		agentState["message"] = state.message
	}
	tools := make([]appServerSubagentTool, 0, len(state.toolOrder))
	for _, id := range state.toolOrder {
		if tool := state.tools[id]; tool != nil {
			tools = append(tools, *tool)
		}
	}
	data := map[string]any{
		"type":              "subagentThread",
		"receiverThreadIds": []string{state.threadID},
		"agentsStates":      map[string]any{state.threadID: agentState},
		"toolCount":         len(tools),
		"failedToolCount":   len(state.failedToolIDs),
		"tools":             tools,
	}
	if rootThreadID != "" {
		data["senderThreadId"] = rootThreadID
	}
	if state.name != "" {
		data["agentNickname"] = state.name
	}
	if state.role != "" {
		data["agentRole"] = state.role
	}
	return mustJSON(data)
}

// captureMessages keeps the last non-empty agent message or plan text among a
// completed turn's items as the subagent's message.
func (state *appServerSubagentState) captureMessages(items []appServerItem) {
	for _, item := range items {
		if (item.Type == "agentMessage" || item.Type == "plan") && strings.TrimSpace(item.Text) != "" {
			state.message = item.Text
		}
	}
}

// updateTool records a tool item's start or completion at now: its status,
// input, and start time, and on completion its output, error flag, and
// duration. Each failed tool is counted once.
func (state *appServerSubagentState) updateTool(item appServerItem, completed bool, now int64) {
	tool := state.tools[item.ID]
	if tool == nil {
		tool = &appServerSubagentTool{ID: item.ID, Name: subagentToolName(item)}
		state.tools[item.ID] = tool
		state.toolOrder = append(state.toolOrder, item.ID)
	}
	if input := subagentToolInput(item); len(input) > 0 {
		tool.Input = cloneRaw(input)
	}
	if completed {
		tool.Status = strings.TrimSpace(item.Status)
		if tool.Status == "" {
			tool.Status = "completed"
		}
		tool.Output = subagentToolOutput(item)
		tool.IsError = appServerItemFailed(item)
		tool.CompletedAt = now
		if tool.StartedAt > 0 && now >= tool.StartedAt {
			duration := now - tool.StartedAt
			tool.DurationMs = &duration
		}
		if tool.IsError {
			state.failedToolIDs[item.ID] = struct{}{}
		}
	} else {
		tool.Status = strings.TrimSpace(item.Status)
		if tool.Status == "" {
			tool.Status = "inProgress"
		}
		if tool.StartedAt == 0 {
			tool.StartedAt = now
		}
	}
}

// label returns the subagent's display name: its nickname, else its role,
// else "Subagent".
func (state *appServerSubagentState) label() string {
	if strings.TrimSpace(state.name) != "" {
		return state.name
	}
	if strings.TrimSpace(state.role) != "" {
		return state.role
	}
	return "Subagent"
}

// subagentEventID returns the collaboration item ID of a subagent thread,
// "subagent:<threadID>".
func subagentEventID(threadID string) string {
	return "subagent:" + threadID
}

// subagentThreadStatus maps a thread status type to a subagent status: active
// or empty becomes "inProgress", and anything else is kept, trimmed.
func subagentThreadStatus(status string) string {
	if strings.TrimSpace(status) == "active" {
		return "inProgress"
	}
	if strings.TrimSpace(status) == "" {
		return "inProgress"
	}
	return strings.TrimSpace(status)
}

// isTerminalSubagentStatus reports whether status means the subagent has
// finished.
func isTerminalSubagentStatus(status string) bool {
	switch status {
	case "completed", "failed", "interrupted", "cancelled", "canceled", "turnEnded":
		return true
	default:
		return false
	}
}

// subagentWorkItem reports whether an item type is a tool call that belongs in
// a subagent's tool list.
func subagentWorkItem(itemType string) bool {
	switch itemType {
	case "commandExecution", "fileChange", "mcpToolCall", "dynamicToolCall", "webSearch":
		return true
	default:
		return false
	}
}

// subagentToolName returns the display name of a subagent's tool item, using
// the same names as the parent's tool events.
func subagentToolName(item appServerItem) string {
	switch item.Type {
	case "commandExecution":
		return "Bash"
	case "fileChange":
		return "Patch"
	case "mcpToolCall":
		return appServerMCPToolName(item)
	case "dynamicToolCall":
		return joinedToolName(item.Namespace, item.Tool)
	case "webSearch":
		return "WebSearch"
	default:
		return item.Type
	}
}

// subagentToolInput returns the input JSON shown for a subagent's tool item,
// or nil when the item carries none.
func subagentToolInput(item appServerItem) json.RawMessage {
	switch item.Type {
	case "commandExecution":
		if strings.TrimSpace(item.Command) == "" {
			return nil
		}
		return mustJSON(map[string]any{"command": item.Command})
	case "fileChange":
		if len(item.Changes) == 0 || string(item.Changes) == "null" {
			return nil
		}
		return mustJSON(map[string]any{"changes": item.Changes})
	case "mcpToolCall", "dynamicToolCall":
		if len(item.Arguments) == 0 || string(item.Arguments) == "null" {
			return nil
		}
		return cloneRaw(item.Arguments)
	case "webSearch":
		if strings.TrimSpace(item.Query) == "" && (len(item.Action) == 0 || string(item.Action) == "null") {
			return nil
		}
		return mustJSON(map[string]any{"query": item.Query, "action": item.Action})
	default:
		return nil
	}
}

// subagentToolOutput returns the output text shown for a subagent's completed
// tool item.
func subagentToolOutput(item appServerItem) string {
	switch item.Type {
	case "commandExecution":
		return item.AggregatedOutput
	case "fileChange":
		return item.Status
	case "mcpToolCall", "dynamicToolCall":
		return appServerToolOutput(item)
	case "webSearch":
		if len(item.Error) > 0 && string(item.Error) != "null" {
			return compactJSON(item.Error)
		}
		if len(item.Result) > 0 && string(item.Result) != "null" {
			return compactJSON(item.Result)
		}
		return item.Query
	default:
		return ""
	}
}

// stringValue returns the trimmed string value, or "" for nil.
func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
