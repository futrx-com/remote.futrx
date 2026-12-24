package codex

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// appServerEventParser translates one run's app-server notifications into
// Remote events. It remembers the text already streamed for each item, so a
// completed item emits only the unseen remainder, and the latest token usage,
// which is attached to terminal events. It is not safe for concurrent use.
type appServerEventParser struct {
	req           service.RunRequest
	providerLabel string
	itemText      map[string]string
	lastUsage     json.RawMessage
	contextUsage  json.RawMessage
	priorTotal    *appServerTokenUsage
	turnUsage     appServerTokenUsage
	partialUsage  bool
	// lastTerminalError is the last error notification that will not be
	// retried. The failed turn/completed that follows repeats it.
	lastTerminalError string
}

// appServerNativeIDs holds the thread, turn, item, and request IDs found in a
// notification or request payload. Missing IDs are empty.
type appServerNativeIDs struct {
	ThreadID  string
	TurnID    string
	ItemID    string
	RequestID string
}

// newAppServerEventParser returns a parser for the run described by req.
// providerLabel names the provider in generated messages and fallback tool
// names.
func newAppServerEventParser(req service.RunRequest, providerLabel string) *appServerEventParser {
	return &appServerEventParser{
		req:           req,
		providerLabel: providerLabel,
		itemText:      make(map[string]string),
	}
}

// ParseNotification converts one notification into events according to its
// method: text and reasoning deltas, item lifecycle, token usage, thread and
// turn status, rate limits, and errors. A notification it does not recognize
// or cannot decode becomes a provider-native event carrying the raw params.
func (parser *appServerEventParser) ParseNotification(method string, raw json.RawMessage) []service.Event {
	now := time.Now().UnixMilli()
	switch method {
	case "account/rateLimits/updated":
		// Preserve the native notification alongside normalized observations.
		return append(parser.nativeEvent(now, method, raw), parser.quotaEvents(now, method, raw)...)

	case "item/agentMessage/delta", "item/plan/delta":
		var params appServerDeltaParams
		if json.Unmarshal(raw, &params) != nil || params.Delta == "" {
			return nil
		}
		parser.itemText[params.ItemID] += params.Delta
		return []service.Event{parser.event(now, method, service.EventAssistantTextDelta, raw, func(event *service.Event) {
			event.ItemID = params.ItemID
			event.ItemKind = service.ItemMessage
			event.Text = params.Delta
		})}

	case "item/reasoning/summaryTextDelta", "item/reasoning/textDelta":
		var params appServerDeltaParams
		if json.Unmarshal(raw, &params) != nil || params.Delta == "" {
			return nil
		}
		return []service.Event{parser.event(now, method, service.EventReasoningDelta, raw, func(event *service.Event) {
			event.ItemID = params.ItemID
			event.ItemKind = service.ItemReasoning
			event.Text = params.Delta
		})}

	case "item/started", "item/completed":
		var params appServerItemParams
		if json.Unmarshal(raw, &params) != nil {
			return parser.nativeEvent(now, method, raw)
		}
		if method == "item/started" {
			return parser.itemStarted(now, method, raw, params.Item)
		}
		return parser.itemCompleted(now, method, raw, params.Item)

	case "thread/tokenUsage/updated":
		var params appServerTokenUsageParams
		if json.Unmarshal(raw, &params) == nil {
			parser.recordUsage(params.TokenUsage)
		}
		return []service.Event{parser.event(now, method, service.EventUsageUpdated, raw, func(event *service.Event) {
			event.Usage = cloneRaw(parser.lastUsage)
		})}

	case "thread/status/changed":
		var params appServerThreadStatusParams
		if json.Unmarshal(raw, &params) != nil {
			return parser.nativeEvent(now, method, raw)
		}
		return []service.Event{parser.event(now, method, service.EventTurnStatus, raw, func(event *service.Event) {
			event.Status = params.Status.Type
			if params.Status.Type == "active" && len(params.Status.ActiveFlags) > 0 {
				event.Status = strings.Join(params.Status.ActiveFlags, ",")
			}
			event.Data = cloneRaw(raw)
		})}

	case "turn/started":
		return []service.Event{parser.event(now, method, service.EventTurnStatus, raw, func(event *service.Event) {
			event.Status = "inProgress"
			event.Data = cloneRaw(raw)
		})}

	case "turn/completed":
		return parser.turnCompleted(now, method, raw)

	case "serverRequest/resolved":
		// The request handler owns the typed lifecycle because it can distinguish
		// user answers from server cancellation and auto-resolution. Keep the
		// provider notification visible as a native fallback as well.
		return parser.nativeEvent(now, method, raw)

	case "error":
		var params appServerErrorParams
		if json.Unmarshal(raw, &params) == nil && strings.TrimSpace(params.Error.Message) != "" {
			return []service.Event{parser.event(now, method, service.EventError, raw, func(event *service.Event) {
				event.Message = strings.TrimSpace(params.Error.Message)
				event.Subtype = appServerLimitSubtype(params.Error.CodexErrorInfo, event.Message)
				event.IsError = true
				if params.WillRetry {
					event.Status = "retrying"
				} else {
					event.Status = "terminal"
					parser.lastTerminalError = event.Message
				}
			})}
		}
	}
	return parser.nativeEvent(now, method, raw)
}

var inputTextTooLong = regexp.MustCompile(`^Invalid response\.create payload: Invalid 'input\[[0-9]+\]\.content\[[0-9]+\]\.text': string too long\.`)

// appServerLimitSubtype classifies an app-server error as "context_limit" or
// "quota_limit" from its codexErrorInfo, or from the HTTP 400 body of a failed
// remote compact task, and returns "" for any other error.
func appServerLimitSubtype(info json.RawMessage, message string) string {
	switch string(info) {
	case `"contextWindowExceeded"`:
		return "context_limit"
	case `"rateLimitExceeded"`, `"usageLimitExceeded"`, `"gatewaySpendLimitExceeded"`,
		`"apiKeySpendLimitExceeded"`, `"projectSpendLimitExceeded"`, `"organizationSpendLimitExceeded"`:
		return "quota_limit"
	}
	if body, ok := strings.CutPrefix(message, "Error running remote compact task: "); ok {
		var failure struct {
			Status int
			Error  struct{ Code, Type, Message string }
		}
		if json.Unmarshal([]byte(body), &failure) == nil && failure.Status == 400 && (failure.Error.Code == "context_length_exceeded" || (failure.Error.Type == "invalid_request_error" && inputTextTooLong.MatchString(failure.Error.Message))) {
			return "context_limit"
		}
	}
	return ""
}

// turnCompleted converts turn/completed into the run's terminal event:
// completed (with the last usage, the context size, and the turn ID as native
// checkpoint), interrupted, or failed. A failed turn carries its error message
// and limit subtype, without the message when the terminal error notification
// already reported it, and an unknown status is reported as a failure.
func (parser *appServerEventParser) turnCompleted(now int64, method string, raw json.RawMessage) []service.Event {
	var params appServerTurnCompletedParams
	if json.Unmarshal(raw, &params) != nil {
		return parser.nativeEvent(now, method, raw)
	}
	status := strings.TrimSpace(params.Turn.Status)
	switch status {
	case "completed":
		return []service.Event{parser.event(now, method, service.EventRunCompleted, raw, func(event *service.Event) {
			event.Status = status
			event.Usage = cloneRaw(parser.lastUsage)
			if usage, ok := service.ParseUsage(parser.contextUsage); ok && usage.InputTokens+usage.CacheReadTokens+usage.CacheWriteTokens > 0 {
				event.ContextTokens = usage.TotalTokens()
			}
			event.NativeCheckpoint = strings.TrimSpace(params.Turn.ID)
		})}
	case "interrupted":
		return []service.Event{parser.event(now, method, service.EventRunInterrupted, raw, func(event *service.Event) {
			event.Status = status
			event.Usage = cloneRaw(parser.lastUsage)
		})}
	case "failed":
		message := parser.providerLabel + " turn failed"
		if params.Turn.Error != nil && strings.TrimSpace(params.Turn.Error.Message) != "" {
			message = strings.TrimSpace(params.Turn.Error.Message)
		}
		reported := message == parser.lastTerminalError
		return []service.Event{parser.event(now, method, service.EventRunFailed, raw, func(event *service.Event) {
			event.Status = status
			event.Message = message
			if reported {
				event.Message = ""
			}
			if params.Turn.Error != nil {
				event.Subtype = appServerLimitSubtype(params.Turn.Error.CodexErrorInfo, message)
			}
			event.IsError = true
			event.Usage = cloneRaw(parser.lastUsage)
		})}
	default:
		return []service.Event{parser.event(now, method, service.EventRunFailed, raw, func(event *service.Event) {
			event.Status = status
			event.Message = parser.providerLabel + " turn ended with unknown status: " + status
			event.IsError = true
			event.Usage = cloneRaw(parser.lastUsage)
		})}
	}
}

// itemStarted converts item/started into a tool-started event for command,
// file change, MCP, dynamic tool, and web search items, or a collaboration
// event for subagent calls. Other items become provider-native events.
func (parser *appServerEventParser) itemStarted(
	now int64,
	method string,
	raw json.RawMessage,
	item appServerItem,
) []service.Event {
	switch item.Type {
	case "commandExecution":
		return []service.Event{parser.toolStarted(now, method, raw, item.ID, "Bash", mustJSON(map[string]any{
			"command": item.Command,
		}))}
	case "fileChange":
		return []service.Event{parser.toolStarted(now, method, raw, item.ID, "Patch", mustJSON(map[string]any{
			"changes": item.Changes,
		}))}
	case "mcpToolCall":
		return []service.Event{parser.toolStarted(now, method, raw, item.ID, appServerMCPToolName(item), item.Arguments)}
	case "dynamicToolCall":
		return []service.Event{parser.toolStarted(now, method, raw, item.ID, joinedToolName(item.Namespace, item.Tool), item.Arguments)}
	case "collabAgentToolCall":
		if !projectCollaboration(item) {
			return parser.nativeEvent(now, method, raw)
		}
		return []service.Event{parser.collaboration(now, method, raw, item)}
	case "webSearch":
		return []service.Event{parser.toolStarted(now, method, raw, item.ID, "WebSearch", mustJSON(map[string]any{
			"query": item.Query, "action": item.Action,
		}))}
	default:
		return parser.nativeEvent(now, method, raw)
	}
}

// itemCompleted converts item/completed into the matching tool-completed,
// collaboration, or final assistant text event. Other items become
// provider-native events.
func (parser *appServerEventParser) itemCompleted(
	now int64,
	method string,
	raw json.RawMessage,
	item appServerItem,
) []service.Event {
	switch item.Type {
	case "agentMessage", "plan":
		return parser.completedText(now, method, raw, item)
	case "commandExecution":
		return []service.Event{parser.toolCompleted(
			now, method, raw, item.ID, item.AggregatedOutput, appServerItemFailed(item),
		)}
	case "fileChange":
		return []service.Event{parser.toolCompleted(now, method, raw, item.ID, item.Status, appServerItemFailed(item))}
	case "mcpToolCall", "dynamicToolCall":
		return []service.Event{parser.toolCompleted(now, method, raw, item.ID, appServerToolOutput(item), appServerItemFailed(item))}
	case "collabAgentToolCall":
		if !projectCollaboration(item) {
			return parser.nativeEvent(now, method, raw)
		}
		return []service.Event{parser.collaboration(now, method, raw, item)}
	case "webSearch":
		return []service.Event{parser.toolCompleted(now, method, raw, item.ID, item.Query, false)}
	default:
		return parser.nativeEvent(now, method, raw)
	}
}

// projectCollaboration reports whether a collabAgentToolCall item is shown as a
// collaboration event. Only a bare "wait" call, with no receivers, agent
// states, or prompt, is left as a native event.
func projectCollaboration(item appServerItem) bool {
	return strings.TrimSpace(item.Tool) != "wait" ||
		len(item.ReceiverThreadIDs) > 0 || len(item.AgentsStates) > 0 || item.Prompt != nil
}

// completedText emits the part of a completed agent message or plan that was
// not already streamed through deltas and records the full text as seen. It
// returns a native event when there is no new text.
func (parser *appServerEventParser) completedText(
	now int64,
	method string,
	raw json.RawMessage,
	item appServerItem,
) []service.Event {
	if item.Text == "" {
		return parser.nativeEvent(now, method, raw)
	}
	seen := parser.itemText[item.ID]
	delta := item.Text
	if strings.HasPrefix(item.Text, seen) {
		delta = item.Text[len(seen):]
	}
	parser.itemText[item.ID] = item.Text
	if delta == "" {
		return parser.nativeEvent(now, method, raw)
	}
	return []service.Event{parser.event(now, method, service.EventAssistantTextDelta, raw, func(event *service.Event) {
		event.ItemID = item.ID
		event.ItemKind = service.ItemMessage
		event.Text = delta
	})}
}

// collaboration builds a collaboration event for a collabAgentToolCall item,
// carrying its tool name, status, and the full raw item as data.
func (parser *appServerEventParser) collaboration(
	now int64,
	method string,
	raw json.RawMessage,
	item appServerItem,
) service.Event {
	return parser.event(now, method, service.EventCollaboration, raw, func(event *service.Event) {
		event.ItemID = item.ID
		event.ItemKind = service.ItemToolCall
		event.ToolName = strings.TrimSpace(item.Tool)
		event.Status = strings.TrimSpace(item.Status)
		event.Data = cloneRaw(item.Raw)
	})
}

// toolStarted builds a tool-started event for item id with the given tool name
// and input. An empty name falls back to "<provider label>Tool".
func (parser *appServerEventParser) toolStarted(
	now int64,
	method string,
	raw json.RawMessage,
	id, name string,
	input json.RawMessage,
) service.Event {
	return parser.event(now, method, service.EventToolStarted, raw, func(event *service.Event) {
		event.ItemID = id
		event.ItemKind = service.ItemToolCall
		event.ToolName = strings.TrimSpace(name)
		if event.ToolName == "" {
			event.ToolName = parser.providerLabel + "Tool"
		}
		event.Input = cloneRaw(input)
	})
}

// toolCompleted builds a tool-completed event for item id with its output and
// error flag.
func (parser *appServerEventParser) toolCompleted(
	now int64,
	method string,
	raw json.RawMessage,
	id, output string,
	isError bool,
) service.Event {
	return parser.event(now, method, service.EventToolCompleted, raw, func(event *service.Event) {
		event.ItemID = id
		event.ItemKind = service.ItemToolCall
		event.Output = output
		event.IsError = isError
	})
}

// nativeEvent wraps a notification the parser does not translate as a single
// provider-native event carrying the raw params.
func (parser *appServerEventParser) nativeEvent(now int64, method string, raw json.RawMessage) []service.Event {
	return []service.Event{parser.event(now, method, service.EventProviderNative, raw, func(event *service.Event) {
		event.Data = cloneRaw(raw)
	})}
}

// event builds an event of eventType for a notification. It fills in the
// provider, conversation, raw payload, and a native envelope with the method
// and the IDs found in raw, then lets configure set type-specific fields.
func (parser *appServerEventParser) event(
	now int64,
	method string,
	eventType service.EventType,
	raw json.RawMessage,
	configure func(*service.Event),
) service.Event {
	ids := nativeIDs(raw)
	event := service.Event{
		T:              now,
		Type:           eventType,
		Provider:       parser.req.Provider,
		ConversationID: parser.req.ConversationID,
		Raw:            cloneRaw(raw),
		Native: &service.NativeEnvelope{
			SchemaVersion: service.NativeEnvelopeSchemaVersion,
			Method:        method,
			ThreadID:      ids.ThreadID,
			TurnID:        ids.TurnID,
			ItemID:        ids.ItemID,
			RequestID:     ids.RequestID,
			Payload:       cloneRaw(raw),
		},
	}
	if configure != nil {
		configure(&event)
	}
	return event
}

// nativeIDs extracts the thread, turn, item, and request IDs from a payload,
// preferring top-level threadId, turnId, and itemId over the nested thread.id,
// turn.id, and item.id. The request ID is in jsonRPCIDKey form. It returns
// empty IDs when raw cannot be decoded.
func nativeIDs(raw json.RawMessage) appServerNativeIDs {
	var value struct {
		ThreadID string          `json:"threadId"`
		TurnID   string          `json:"turnId"`
		ItemID   string          `json:"itemId"`
		Request  json.RawMessage `json:"requestId"`
		Thread   struct {
			ID string `json:"id"`
		} `json:"thread"`
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
		Item struct {
			ID string `json:"id"`
		} `json:"item"`
	}
	if json.Unmarshal(raw, &value) != nil {
		return appServerNativeIDs{}
	}
	ids := appServerNativeIDs{
		ThreadID: value.ThreadID,
		TurnID:   value.TurnID,
		ItemID:   value.ItemID,
	}
	if ids.ThreadID == "" {
		ids.ThreadID = value.Thread.ID
	}
	if ids.TurnID == "" {
		ids.TurnID = value.Turn.ID
	}
	if ids.ItemID == "" {
		ids.ItemID = value.Item.ID
	}
	ids.RequestID, _ = jsonRPCIDKey(value.Request)
	return ids
}

// cloneRaw returns a copy of raw, so an event never shares its bytes with a
// decode buffer or another event.
func cloneRaw(raw json.RawMessage) json.RawMessage {
	return append(json.RawMessage(nil), raw...)
}

// appServerMCPToolName returns the display name of an MCP tool call,
// "server/tool".
func appServerMCPToolName(item appServerItem) string {
	return joinedToolName(item.Server, item.Tool)
}

// joinedToolName joins a namespace and tool name as "namespace/tool", or
// returns whichever part is non-empty.
func joinedToolName(namespace, tool string) string {
	if namespace == "" {
		return tool
	}
	if tool == "" {
		return namespace
	}
	return namespace + "/" + tool
}

// appServerItemFailed reports whether a tool item failed: it has a non-zero
// exit code or a failed, declined, or denied status.
func appServerItemFailed(item appServerItem) bool {
	if item.ExitCode != nil && *item.ExitCode != 0 {
		return true
	}
	status := strings.ToLower(item.Status)
	return status == "failed" || status == "declined" || status == "denied"
}

// appServerToolOutput returns the output text of an MCP or dynamic tool call:
// its compacted error JSON, else its compacted result JSON, else its status.
func appServerToolOutput(item appServerItem) string {
	if len(item.Error) > 0 && string(item.Error) != "null" {
		return compactJSON(item.Error)
	}
	if len(item.Result) > 0 && string(item.Result) != "null" {
		return compactJSON(item.Result)
	}
	return item.Status
}

// compactJSON re-encodes JSON without insignificant whitespace (object keys
// come out sorted). Input that is not valid JSON is returned unchanged.
func compactJSON(raw json.RawMessage) string {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return string(raw)
	}
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%v", value)
	}
	return string(data)
}

// mustJSON marshals value for an event payload. It never fails: a marshal
// error is returned as a JSON object whose "error" field holds the message.
func mustJSON(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(fmt.Sprintf(`{"error":%q}`, err.Error()))
	}
	return data
}

// quotaEvents returns one quota-updated event per Codex subscription window
// in an account/rateLimits/updated notification. Other providers get none.
func (parser *appServerEventParser) quotaEvents(now int64, method string, raw json.RawMessage) []service.Event {
	if parser.req.Provider != service.ProviderCodex {
		return nil
	}
	var events []service.Event
	for _, quota := range RateLimitQuotas(raw, now) {
		events = append(events, parser.event(now, method, service.EventQuotaUpdated, raw, func(event *service.Event) {
			event.Quota = &quota
		}))
	}
	return events
}

// recordUsage starts with the first inference, then adds thread counter
// deltas. A resumed conversation can already have a large balance. Repeated
// totals contribute nothing. Without counters only the latest call is known.
func (parser *appServerEventParser) recordUsage(snapshot appServerTokenUsageSnapshot) {
	if snapshot.Last == nil {
		return
	}
	parser.partialUsage = parser.partialUsage || snapshot.Total == nil
	parser.contextUsage = snapshot.Last.normalized(parser.req.Model, false)
	prev, next := parser.priorTotal, snapshot.Total
	parser.priorTotal = next
	if next == nil || prev == nil {
		parser.turnUsage = *snapshot.Last
	} else if next.InputTokens >= prev.InputTokens && next.OutputTokens >= prev.OutputTokens {
		parser.turnUsage.InputTokens += next.InputTokens - prev.InputTokens
		parser.turnUsage.OutputTokens += next.OutputTokens - prev.OutputTokens
		parser.turnUsage.CachedInputTokens += max(0, next.CachedInputTokens-prev.CachedInputTokens)
		parser.turnUsage.CacheWriteInputTokens += max(0, next.CacheWriteInputTokens-prev.CacheWriteInputTokens)
		parser.turnUsage.ReasoningOutputTokens += max(0, next.ReasoningOutputTokens-prev.ReasoningOutputTokens)
	} else {
		// The CLI reset its counters. Retain the work before the reset.
		parser.turnUsage.InputTokens += snapshot.Last.InputTokens
		parser.turnUsage.OutputTokens += snapshot.Last.OutputTokens
		parser.turnUsage.CachedInputTokens += snapshot.Last.CachedInputTokens
		parser.turnUsage.CacheWriteInputTokens += snapshot.Last.CacheWriteInputTokens
		parser.turnUsage.ReasoningOutputTokens += snapshot.Last.ReasoningOutputTokens
	}
	parser.lastUsage = parser.turnUsage.normalized(parser.req.Model, parser.partialUsage)
}
