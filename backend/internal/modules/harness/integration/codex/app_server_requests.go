package codex

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// appServerRequestHandler tracks requests the app server sends to Remote, such
// as approvals, user input questions, and elicitations, while they wait for a
// browser answer. It emits the interaction request and done events and writes
// answers back under the original JSON-RPC ID. It is not safe for concurrent
// use; the run loop owns it.
type appServerRequestHandler struct {
	req     service.RunRequest
	emit    func(service.Event)
	write   func(any) error
	pending map[string]appServerPendingRequest
}

// appServerPendingRequest is a server request awaiting an answer: the original
// envelope and when it arrived, which tells an auto-resolution timeout apart
// from a server cancellation.
type appServerPendingRequest struct {
	envelope  appServerEnvelope
	createdAt time.Time
}

// newAppServerRequestHandler returns a handler for the run described by req
// that reports events through emit and sends answers through write.
func newAppServerRequestHandler(
	req service.RunRequest,
	emit func(service.Event),
	write func(any) error,
) *appServerRequestHandler {
	return &appServerRequestHandler{
		req:     req,
		emit:    emit,
		write:   write,
		pending: make(map[string]appServerPendingRequest),
	}
}

// Handle keeps provider requests pending until the browser supplies a
// response. App-server request IDs are preserved verbatim so a string ID is
// never accidentally answered as a numeric ID (or vice versa).
func (handler *appServerRequestHandler) Handle(envelope appServerEnvelope) error {
	requestID, err := jsonRPCIDKey(envelope.ID)
	if err != nil {
		return err
	}
	if _, exists := handler.pending[requestID]; exists {
		return fmt.Errorf("duplicate app-server request %s", requestID)
	}

	ids := nativeIDs(envelope.Params)
	handler.pending[requestID] = appServerPendingRequest{envelope: envelope, createdAt: time.Now()}
	handler.emit(service.Event{
		T:              time.Now().UnixMilli(),
		Type:           service.EventInteractionRequest,
		Provider:       handler.req.Provider,
		ConversationID: handler.req.ConversationID,
		ItemID:         ids.ItemID,
		ItemKind:       service.ItemToolCall,
		ToolName:       envelope.Method,
		Input:          cloneRaw(envelope.Params),
		InteractionID:  requestID,
		Status:         interactionKind(envelope.Method),
		Native: &service.NativeEnvelope{
			SchemaVersion: service.NativeEnvelopeSchemaVersion,
			Method:        envelope.Method,
			ThreadID:      ids.ThreadID,
			TurnID:        ids.TurnID,
			ItemID:        ids.ItemID,
			RequestID:     requestID,
			Payload:       cloneRaw(envelope.Params),
		},
	})
	return nil
}

// Respond answers a pending request with the browser's result or JSON-RPC
// error, forgets it, and emits an interaction-done event whose status comes
// from the answer and which records non-secret user input answers. It fails
// for an unknown request ID or invalid JSON; after a write failure the request
// stays pending.
func (handler *appServerRequestHandler) Respond(response service.InteractionResponse) error {
	pending, ok := handler.pending[response.ID]
	if !ok {
		return fmt.Errorf("%w: %s", errors.New("unknown app-server interaction"), response.ID)
	}

	request := pending.envelope
	if handler.req.Overrides != nil {
		var tool struct {
			Output  string
			IsError bool
		}
		if request.Method != "item/tool/call" || json.Unmarshal(response.Result, &tool) != nil {
			return errors.New("invalid app tool reply")
		}
		response.Result, _ = json.Marshal(map[string]any{"success": !tool.IsError, "contentItems": []any{map[string]string{"type": "inputText", "text": tool.Output}}})
	}
	wire := map[string]any{"id": request.ID}
	switch {
	case len(response.Error) > 0:
		if !json.Valid(response.Error) {
			return errors.New("invalid JSON-RPC interaction error")
		}
		wire["error"] = json.RawMessage(response.Error)
	default:
		result := response.Result
		if len(result) == 0 {
			result = json.RawMessage("null")
		}
		if !json.Valid(result) {
			return errors.New("invalid JSON-RPC interaction result")
		}
		wire["result"] = json.RawMessage(result)
	}

	if err := handler.write(wire); err != nil {
		return err
	}
	delete(handler.pending, response.ID)
	resolved := handler.resolvedEvent(
		request,
		response.ID,
		interactionResponseStatus(request.Method, response.Result, response.Error),
	)
	if len(response.Error) == 0 {
		resolved.Data = recordedAnswers(request, response.Result)
	}
	handler.emit(resolved)
	return nil
}

// recordedAnswers keeps what the user answered to a requestUserInput prompt,
// keyed the way the browser keys it (the question id, or its index), so the
// transcript can show each question with its answer after the card resolves.
// Answers to secret questions are left out: the form promises they are not
// saved to chat history.
func recordedAnswers(request appServerEnvelope, result json.RawMessage) json.RawMessage {
	if interactionKind(request.Method) != "user_input" {
		return nil
	}
	var params appServerUserInputRequestParams
	var response struct {
		Answers map[string]struct {
			Answers []string `json:"answers"`
		} `json:"answers"`
	}
	if json.Unmarshal(request.Params, &params) != nil || json.Unmarshal(result, &response) != nil {
		return nil
	}
	answers := make(map[string][]string)
	for index, question := range params.Questions {
		id := question.ID
		if id == "" {
			id = strconv.Itoa(index)
		}
		answer, ok := response.Answers[id]
		if !ok || question.IsSecret {
			continue
		}
		answers[id] = answer.Answers
	}
	if len(answers) == 0 {
		return nil
	}
	data, err := json.Marshal(map[string]any{"answers": answers})
	if err != nil {
		return nil
	}
	return data
}

// Resolve handles serverRequest/resolved: it forgets the pending request and
// returns its interaction-done event, with status "timed_out" when the
// request's auto-resolution deadline has passed and "server_cancelled"
// otherwise. It returns nil for an unknown or undecodable request.
func (handler *appServerRequestHandler) Resolve(params json.RawMessage) *service.Event {
	var resolved appServerRequestResolvedParams
	if err := json.Unmarshal(params, &resolved); err != nil {
		return nil
	}
	requestID, err := jsonRPCIDKey(resolved.RequestID)
	if err != nil {
		return nil
	}
	pending, exists := handler.pending[requestID]
	delete(handler.pending, requestID)
	if !exists {
		return nil
	}
	status := "server_cancelled"
	var userInput appServerUserInputRequestParams
	if json.Unmarshal(pending.envelope.Params, &userInput) == nil && userInput.AutoResolutionMs != nil {
		deadline := pending.createdAt.Add(time.Duration(*userInput.AutoResolutionMs) * time.Millisecond)
		if !time.Now().Before(deadline) {
			status = "timed_out"
		}
	}
	event := handler.resolvedEvent(pending.envelope, requestID, status)
	event.Native.Payload = cloneRaw(params)
	if resolved.ThreadID != "" {
		event.Native.ThreadID = resolved.ThreadID
	}
	return &event
}

// ResolveAll emits an interaction-done event with status for every pending
// request and forgets them all. The run calls it when the turn ends.
func (handler *appServerRequestHandler) ResolveAll(status string) {
	for requestID, pending := range handler.pending {
		handler.emit(handler.resolvedEvent(pending.envelope, requestID, status))
		delete(handler.pending, requestID)
	}
}

// resolvedEvent builds the interaction-done event for request, identified by
// requestID, with the given status.
func (handler *appServerRequestHandler) resolvedEvent(
	request appServerEnvelope,
	requestID string,
	status string,
) service.Event {
	ids := nativeIDs(request.Params)
	return service.Event{
		T:              time.Now().UnixMilli(),
		Type:           service.EventInteractionDone,
		Provider:       handler.req.Provider,
		ConversationID: handler.req.ConversationID,
		ItemID:         ids.ItemID,
		ToolName:       request.Method,
		InteractionID:  requestID,
		Status:         status,
		Native: &service.NativeEnvelope{
			SchemaVersion: service.NativeEnvelopeSchemaVersion,
			Method:        "serverRequest/resolved",
			ThreadID:      ids.ThreadID,
			TurnID:        ids.TurnID,
			ItemID:        ids.ItemID,
			RequestID:     requestID,
		},
	}
}

// jsonRPCIDKey returns the compact JSON text of a JSON-RPC ID, used as the
// pending-request key and interaction ID. Strings keep their quotes, so "1"
// and 1 stay distinct. It rejects a missing or null ID and anything other than
// a string or number.
func jsonRPCIDKey(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || !json.Valid(raw) {
		return "", errors.New("app-server request has an invalid id")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return "", err
	}
	key := compact.String()
	if key == "null" || key == "" || (key[0] != '"' && !strings.Contains("-0123456789", key[:1])) {
		return "", errors.New("app-server request id must be a string or number")
	}
	return key, nil
}

// interactionKind classifies a server request method as "user_input",
// "approval", "permission", "elicitation", or "provider_request". The kind is
// the status of the interaction request event.
func interactionKind(method string) string {
	switch method {
	case "item/tool/requestUserInput", "tool/requestUserInput":
		return "user_input"
	case "item/commandExecution/requestApproval", "item/fileChange/requestApproval", "execCommandApproval", "applyPatchApproval":
		return "approval"
	case "item/permissions/requestApproval":
		return "permission"
	case "mcpServer/elicitation/request":
		return "elicitation"
	default:
		return "provider_request"
	}
}

// interactionResponseStatus derives the interaction-done status from the
// answer sent for a request of method: "unsupported" or "response_error" for
// errors, the approval decision (such as "approved" or "denied"), the
// elicitation action, the permission grant and its scope, or "answered".
func interactionResponseStatus(method string, result, responseError json.RawMessage) string {
	if len(responseError) > 0 {
		var rpcError struct {
			Code int `json:"code"`
		}
		if json.Unmarshal(responseError, &rpcError) == nil && rpcError.Code == -32601 {
			return "unsupported"
		}
		return "response_error"
	}
	var value map[string]json.RawMessage
	if json.Unmarshal(result, &value) != nil {
		return "answered"
	}
	if raw, exists := value["decision"]; exists {
		var decision string
		if json.Unmarshal(raw, &decision) == nil {
			switch decision {
			case "accept", "approved":
				return "approved"
			case "acceptForSession", "approved_for_session":
				return "approved_for_session"
			case "decline", "abort":
				return "denied"
			case "cancel":
				return "cancelled"
			}
		}
		var review map[string]json.RawMessage
		if json.Unmarshal(raw, &review) == nil {
			if _, denied := review["denied"]; denied {
				return "denied"
			}
		}
	}
	if raw, exists := value["action"]; exists {
		var action string
		if json.Unmarshal(raw, &action) == nil {
			switch action {
			case "accept":
				return "accepted"
			case "decline":
				return "denied"
			case "cancel":
				return "cancelled"
			}
		}
	}
	if raw, exists := value["permissions"]; exists {
		var permissions map[string]json.RawMessage
		if json.Unmarshal(raw, &permissions) == nil && len(permissions) == 0 {
			return "denied"
		}
		var scope string
		_ = json.Unmarshal(value["scope"], &scope)
		if scope == "session" {
			return "granted_session"
		}
		return "granted_turn"
	}
	if method == "item/tool/requestUserInput" || method == "tool/requestUserInput" {
		return "answered"
	}
	return "answered"
}
