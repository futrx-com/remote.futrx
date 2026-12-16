package codex

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// serverRouter presents a private app-server connection to each protocol.
// Only the initialize handshake belongs to the entire process. Match RPC
// responses by wire ID and notifications and approvals by native thread.
type serverRouter struct {
	next        uint64
	waiting     map[uint64]bool
	initialized bool
	handshake   []byte
	requests    map[string]pendingCall
	threads     map[string]uint64
	approvals   map[string]uint64
}

// pendingCall restores a protocol's local request ID on the return path.
type pendingCall struct {
	client uint64
	id     json.RawMessage
	method string
}

// newServerRouter creates a routing table for a single project app-server.
func newServerRouter() *serverRouter {
	return &serverRouter{
		waiting: make(map[uint64]bool), requests: make(map[string]pendingCall),
		threads: make(map[string]uint64), approvals: make(map[string]uint64),
	}
}

// Route processes one complete app-server message under the transport lock.
func (r *serverRouter) Route(from uint64, line []byte, send func(uint64, []byte)) error {
	var e appServerEnvelope
	if err := json.Unmarshal(line, &e); err != nil {
		return fmt.Errorf("invalid app-server message: %w", err)
	}
	if from != 0 {
		return r.outgoing(from, e, line, send)
	}
	if e.Method == "" {
		return r.response(e, line, send)
	}
	ids := nativeIDs(e.Params)
	owner := r.threads[ids.ThreadID]
	if e.Method == "thread/started" && owner == 0 {
		var started appServerThreadStartedParams
		if json.Unmarshal(e.Params, &started) == nil {
			child := started.Thread
			if child.ParentThreadID != nil && (child.AgentNickname != nil || child.AgentRole != nil) {
				owner = r.threads[*child.ParentThreadID]
				if owner != 0 && child.ID != "" {
					r.threads[child.ID] = owner
				}
			}
		}
	}
	if e.Method == "serverRequest/resolved" {
		if client := r.approvals[ids.RequestID]; client != 0 {
			owner = client
		}
		delete(r.approvals, ids.RequestID)
	}
	if len(e.ID) > 0 {
		if owner == 0 {
			// Never guess which chat should see or authorize an unbound request.
			response, _ := json.Marshal(map[string]any{"id": e.ID, "error": map[string]any{"code": -32603, "message": "No active thread for request"}})
			send(0, append(response, '\n'))
			return nil
		}
		id, err := jsonRPCIDKey(e.ID)
		if err != nil {
			return err
		}
		r.approvals[id] = owner
	}
	if owner != 0 {
		send(owner, line)
	} else if e.Method == "account/rateLimits/updated" {
		sent := make(map[uint64]bool)
		for _, client := range r.threads {
			if !sent[client] {
				send(client, line)
				sent[client] = true
			}
		}
	}
	return nil
}

// outgoing coalesces initialization and assigns process-wide request IDs.
// Answers to server requests keep the original server-issued ID.
func (r *serverRouter) outgoing(client uint64, e appServerEnvelope, line []byte, send func(uint64, []byte)) error {
	switch e.Method {
	case "initialize":
		if r.handshake != nil {
			send(client, r.handshake)
			return nil
		}
		r.waiting[client] = true
		if r.next != 0 {
			return nil
		}
	case "initialized":
		if r.initialized {
			return nil
		}
		r.initialized = true
	case "":
		key, err := jsonRPCIDKey(e.ID)
		if err != nil || r.approvals[key] != client {
			return fmt.Errorf("app-server response belongs to another thread")
		}
		delete(r.approvals, key)
		send(0, line)
		return nil
	}
	if len(e.ID) == 0 {
		send(0, line)
		return nil
	}
	r.next++
	key := strconv.FormatUint(r.next, 10)
	r.requests[key] = pendingCall{client: client, id: e.ID, method: e.Method}
	send(0, withRequestID(line, json.RawMessage(key)))
	return nil
}

// response binds a thread only after the server returns its actual ID. A
// fork's request names its parent, which may be running on another client.
func (r *serverRouter) response(e appServerEnvelope, line []byte, send func(uint64, []byte)) error {
	key := string(e.ID)
	call, ok := r.requests[key]
	if !ok {
		return nil
	}
	delete(r.requests, key)
	reply := withRequestID(line, call.id)
	switch call.method {
	case "initialize":
		r.handshake = reply
		for client := range r.waiting {
			send(client, reply)
		}
		clear(r.waiting)
		return nil
	case "thread/start", "thread/resume", "thread/fork":
		var opened appServerThreadResult
		if json.Unmarshal(e.Result, &opened) == nil && opened.Thread.ID != "" {
			id := opened.Thread.ID
			if owner := r.threads[id]; owner != 0 && owner != call.client {
				failure, _ := json.Marshal(map[string]any{"id": call.id, "error": map[string]any{"code": -32603, "message": "Thread is already active"}})
				send(call.client, append(failure, '\n'))
				return nil
			}
			r.threads[id] = call.client
		}
	}
	send(call.client, reply)
	return nil
}

// Forget releases subscriptions when a sibling keeps the server alive.
// The shared handshake survives cancellation of the first requester.
func (r *serverRouter) Forget(client uint64) [][]byte {
	var cleanup [][]byte
	delete(r.waiting, client)
	for key, call := range r.requests {
		if call.client == client && call.method != "initialize" {
			delete(r.requests, key)
		}
	}
	for key, owner := range r.approvals {
		if owner == client {
			delete(r.approvals, key)
			reject, _ := json.Marshal(map[string]any{"id": json.RawMessage(key), "error": map[string]any{"code": -32603, "message": "Session ended"}})
			cleanup = append(cleanup, append(reject, '\n'))
		}
	}
	for thread, owner := range r.threads {
		if owner == client {
			delete(r.threads, thread)
			r.next++
			// Leave the response unbound. A late acknowledgment cannot
			// reach a later resume of the same thread.
			unsubscribe, _ := json.Marshal(map[string]any{"id": r.next, "method": "thread/unsubscribe", "params": map[string]string{"threadId": thread}})
			cleanup = append(cleanup, append(unsubscribe, '\n'))
		}
	}
	return cleanup
}

// withRequestID preserves unknown fields, including typed error details.
func withRequestID(line []byte, id json.RawMessage) []byte {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(line, &fields)
	fields["id"] = id
	b, _ := json.Marshal(fields)
	return append(b, '\n')
}
