package codex

import (
	"encoding/json"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// appServerEnvelope is one newline-delimited JSON-RPC message exchanged with
// the app server. A request has Method and ID, a notification has only Method,
// and a response has ID with either Result or Error.
type appServerEnvelope struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *appServerError `json:"error,omitempty"`
}

// appServerError is a JSON-RPC error object from a response or a failed turn.
// CodexErrorInfo carries Codex's machine-readable classification, such as
// "contextWindowExceeded".
type appServerError struct {
	CodexErrorInfo json.RawMessage `json:"codexErrorInfo,omitempty"`
	Code           int             `json:"code"`
	Message        string          `json:"message"`
}

// appServerThreadResult is the response to thread/start, thread/resume, and
// thread/fork: the selected thread and the concrete model the server resolved.
type appServerThreadResult struct {
	Thread appServerThread `json:"thread"`
	Model  string          `json:"model"`
}

// appServerThread is the app server's metadata for a thread: its ID, rollout
// file path, and model provider, plus the parent thread and agent nickname and
// role reported for subagent threads.
type appServerThread struct {
	Path           string  `json:"path"`
	ModelProvider  string  `json:"modelProvider"`
	ID             string  `json:"id"`
	ParentThreadID *string `json:"parentThreadId,omitempty"`
	AgentNickname  *string `json:"agentNickname,omitempty"`
	AgentRole      *string `json:"agentRole,omitempty"`
}

// appServerThreadStartedParams holds the params of a thread/started
// notification.
type appServerThreadStartedParams struct {
	Thread appServerThread `json:"thread"`
}

// appServerThreadRequest is a thread request ready to send: Method is
// thread/start, thread/resume, or thread/fork, and Params are its arguments.
type appServerThreadRequest struct {
	Method string
	Params appServerThreadParams
}

// appServerThreadParams holds the params shared by thread/start,
// thread/resume, and thread/fork. Empty optional fields are left off the wire.
type appServerThreadParams struct {
	ModelProvider  string `json:"modelProvider,omitempty"`
	ApprovalPolicy string `json:"approvalPolicy"`
	LastTurnID     string `json:"lastTurnId,omitempty"`
	ExcludeTurns   bool   `json:"excludeTurns,omitempty"`
	Cwd            string `json:"cwd,omitempty"`
	// DeveloperInstructions adds Remote's guidance as developer-role
	// instructions next to Codex's own base instructions, which stay unset.
	DeveloperInstructions string `json:"developerInstructions,omitempty"`
	Model                 string `json:"model,omitempty"`
	Sandbox               string `json:"sandbox"`
	ServiceName           string `json:"serviceName,omitempty"`
	ServiceTier           string `json:"serviceTier,omitempty"`
	ThreadID              string `json:"threadId,omitempty"`
	// A fork must not automatically continue a copied goal before Remote
	// verifies the retained boundary and submits the user's new prompt.
	DeferGoalContinuation bool `json:"deferGoalContinuation,omitempty"`
}

// appServerTurnParams holds the params of turn/start: the prompt input, the
// thread to run it in, and the per-turn model, policy, and mode settings.
type appServerTurnParams struct {
	ApprovalPolicy    string                     `json:"approvalPolicy"`
	CollaborationMode appServerCollaborationMode `json:"collaborationMode"`
	Effort            string                     `json:"effort,omitempty"`
	Input             []appServerUserInput       `json:"input"`
	Model             string                     `json:"model"`
	SandboxPolicy     appServerSandboxPolicy     `json:"sandboxPolicy"`
	ServiceTier       string                     `json:"serviceTier,omitempty"`
	ThreadID          string                     `json:"threadId"`
}

// appServerCollaborationMode selects the turn's collaboration mode (default or
// plan) together with that mode's settings.
type appServerCollaborationMode struct {
	Mode     service.RunMode                `json:"mode"`
	Settings appServerCollaborationSettings `json:"settings"`
}

// appServerCollaborationSettings holds the model, reasoning effort, and
// developer instructions of a collaboration mode. Nil pointers are sent as
// JSON null.
type appServerCollaborationSettings struct {
	DeveloperInstructions *string `json:"developer_instructions"`
	Model                 string  `json:"model"`
	ReasoningEffort       *string `json:"reasoning_effort"`
}

// appServerUserInput is one item of turn/start input. Remote sends a single
// "text" item holding the prompt.
type appServerUserInput struct {
	Text string `json:"text"`
	Type string `json:"type"`
}

// appServerSandboxPolicy is the turn/start sandbox policy, named by its type
// (for example "workspaceWrite").
type appServerSandboxPolicy struct {
	Type string `json:"type"`
}

// appServerItem is a thread item from item/started, item/completed, or a turn
// result. It is the union of the fields Remote reads across item types (agent
// message, plan, command execution, file change, tool calls, web search, and
// collaboration-agent calls); Raw keeps the item's original JSON.
type appServerItem struct {
	ProcessID         string                         `json:"processId,omitempty"`
	Source            string                         `json:"source,omitempty"`
	ID                string                         `json:"id,omitempty"`
	Type              string                         `json:"type,omitempty"`
	Text              string                         `json:"text,omitempty"`
	Command           string                         `json:"command,omitempty"`
	AggregatedOutput  string                         `json:"aggregatedOutput,omitempty"`
	ExitCode          *int                           `json:"exitCode,omitempty"`
	Status            string                         `json:"status,omitempty"`
	Server            string                         `json:"server,omitempty"`
	Tool              string                         `json:"tool,omitempty"`
	Namespace         string                         `json:"namespace,omitempty"`
	Arguments         json.RawMessage                `json:"arguments,omitempty"`
	Result            json.RawMessage                `json:"result,omitempty"`
	Error             json.RawMessage                `json:"error,omitempty"`
	Changes           json.RawMessage                `json:"changes,omitempty"`
	Query             string                         `json:"query,omitempty"`
	Action            json.RawMessage                `json:"action,omitempty"`
	SenderThreadID    string                         `json:"senderThreadId,omitempty"`
	ReceiverThreadIDs []string                       `json:"receiverThreadIds,omitempty"`
	AgentsStates      map[string]appServerAgentState `json:"agentsStates,omitempty"`
	Prompt            *string                        `json:"prompt,omitempty"`
	Model             *string                        `json:"model,omitempty"`
	ReasoningEffort   *string                        `json:"reasoningEffort,omitempty"`
	Raw               json.RawMessage                `json:"-"`
}

// appServerAgentState is one subagent's status and optional last message in a
// collabAgentToolCall item's agentsStates map.
type appServerAgentState struct {
	Status  string  `json:"status"`
	Message *string `json:"message,omitempty"`
}

// appServerDeltaParams holds the params of the streaming delta notifications
// for agent message, plan, and reasoning text: the item ID and the new text.
type appServerDeltaParams struct {
	ItemID string `json:"itemId"`
	Delta  string `json:"delta"`
}

// appServerItemParams holds the params of item/started and item/completed.
type appServerItemParams struct {
	Item appServerItem `json:"item"`
}

// appServerTokenUsageParams holds the params of thread/tokenUsage/updated.
type appServerTokenUsageParams struct {
	TurnID     string                      `json:"turnId"`
	TokenUsage appServerTokenUsageSnapshot `json:"tokenUsage"`
}

// appServerTokenUsageSnapshot is the tokenUsage object of
// thread/tokenUsage/updated: the last model call, and the running total of
// the whole thread, which includes the turns before this run.
type appServerTokenUsageSnapshot struct {
	Last  *appServerTokenUsage `json:"last"`
	Total *appServerTokenUsage `json:"total"`
}

// appServerTokenUsage is one token count breakdown as Codex reports it.
// InputTokens includes the cached and cache-write input tokens.
type appServerTokenUsage struct {
	InputTokens           int64 `json:"inputTokens"`
	CachedInputTokens     int64 `json:"cachedInputTokens"`
	CacheWriteInputTokens int64 `json:"cacheWriteInputTokens"`
	OutputTokens          int64 `json:"outputTokens"`
	ReasoningOutputTokens int64 `json:"reasoningOutputTokens"`
}

// appServerTurnCompletedParams holds the params of turn/completed.
type appServerTurnCompletedParams struct {
	Turn appServerTurnResult `json:"turn"`
}

// appServerThreadStatusParams holds the params of thread/status/changed: the
// thread and its new status type, with the active flags of an "active" thread.
type appServerThreadStatusParams struct {
	ThreadID string `json:"threadId"`
	Status   struct {
		Type        string   `json:"type"`
		ActiveFlags []string `json:"activeFlags,omitempty"`
	} `json:"status"`
}

// appServerRequestResolvedParams holds the params of serverRequest/resolved,
// which says the server no longer waits for an answer to one of its requests.
type appServerRequestResolvedParams struct {
	ThreadID  string          `json:"threadId"`
	RequestID json.RawMessage `json:"requestId"`
}

// appServerTurnResult is a turn as reported by turn/start, turn/completed, and
// thread/turns/list: its ID, status, error, and (when loaded) items.
type appServerTurnResult struct {
	ID     string          `json:"id"`
	Status string          `json:"status"`
	Error  *appServerError `json:"error"`
	Items  []appServerItem `json:"items,omitempty"`
}

// appServerErrorParams holds the params of an "error" notification. WillRetry
// is set when the app server will retry the failed request itself.
type appServerErrorParams struct {
	Error     appServerErrorDetail `json:"error"`
	WillRetry bool                 `json:"willRetry,omitempty"`
}

// appServerErrorDetail is the error carried by an "error" notification: its
// message, Codex error classification, and any extra details.
type appServerErrorDetail struct {
	Message           string          `json:"message"`
	CodexErrorInfo    json.RawMessage `json:"codexErrorInfo,omitempty"`
	AdditionalDetails json.RawMessage `json:"additionalDetails,omitempty"`
}

// appServerUserInputRequestParams holds the params of a requestUserInput
// server request: the questions to ask and, when set, how long the server
// waits before resolving the request on its own.
type appServerUserInputRequestParams struct {
	ThreadID         string                  `json:"threadId"`
	TurnID           string                  `json:"turnId"`
	ItemID           string                  `json:"itemId"`
	Questions        []appServerUserQuestion `json:"questions"`
	IsBlocking       bool                    `json:"isBlocking"`
	AutoResolutionMs *uint64                 `json:"autoResolutionMs"`
}

// appServerUserQuestion is one question of a requestUserInput request.
// IsOther allows a free-text answer next to the options, and IsSecret marks an
// answer that must not be kept in chat history.
type appServerUserQuestion struct {
	Header   string                    `json:"header"`
	ID       string                    `json:"id"`
	Question string                    `json:"question"`
	Options  []appServerQuestionOption `json:"options"`
	IsOther  bool                      `json:"isOther"`
	IsSecret bool                      `json:"isSecret"`
}

// appServerQuestionOption is one selectable answer to a requestUserInput
// question, with its label and description.
type appServerQuestionOption struct {
	Label       string `json:"label"`
	Description string `json:"description"`
}

// UnmarshalJSON decodes the item's fields as usual and also keeps a copy of
// the original JSON in Raw, so events can carry the complete native item.
func (item *appServerItem) UnmarshalJSON(data []byte) error {
	type alias appServerItem
	var decoded alias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*item = appServerItem(decoded)
	item.Raw = append(json.RawMessage(nil), data...)
	return nil
}

// plus returns the sum of two breakdowns.
func (usage appServerTokenUsage) plus(other appServerTokenUsage) appServerTokenUsage {
	usage.InputTokens += other.InputTokens
	usage.CachedInputTokens += other.CachedInputTokens
	usage.CacheWriteInputTokens += other.CacheWriteInputTokens
	usage.OutputTokens += other.OutputTokens
	usage.ReasoningOutputTokens += other.ReasoningOutputTokens
	return usage
}

// since returns what a running total grew by after earlier, or reports false
// when the counter was reset in between.
func (usage appServerTokenUsage) since(earlier appServerTokenUsage) (appServerTokenUsage, bool) {
	grown := appServerTokenUsage{
		InputTokens:           usage.InputTokens - earlier.InputTokens,
		CachedInputTokens:     usage.CachedInputTokens - earlier.CachedInputTokens,
		CacheWriteInputTokens: usage.CacheWriteInputTokens - earlier.CacheWriteInputTokens,
		OutputTokens:          usage.OutputTokens - earlier.OutputTokens,
		ReasoningOutputTokens: usage.ReasoningOutputTokens - earlier.ReasoningOutputTokens,
	}
	lowest := min(grown.InputTokens, grown.CachedInputTokens, grown.CacheWriteInputTokens, grown.OutputTokens, grown.ReasoningOutputTokens)
	return grown, lowest >= 0
}

// normalized converts the breakdown into the shared usage contract for model,
// splitting Codex's inclusive input count into disjoint cache-read,
// cache-write, and uncached buckets, and returns it as an event usage payload
// (nil when empty).
func (usage appServerTokenUsage) normalized(model string) json.RawMessage {
	return service.NormalizeInclusiveInput(service.Usage{
		InputTokens:      usage.InputTokens,
		OutputTokens:     usage.OutputTokens,
		CacheReadTokens:  usage.CachedInputTokens,
		CacheWriteTokens: usage.CacheWriteInputTokens,
		ReasoningTokens:  usage.ReasoningOutputTokens,
		TokensReported:   true,
		Model:            model,
	}).Raw()
}
