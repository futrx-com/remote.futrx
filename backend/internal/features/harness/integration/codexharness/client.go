package codexharness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// client is the client side of one app-server conversation run through
// Machine.Converse as an adapter.Pusher. A caller's request is written
// through Pushes and waits for the reply Decode hands it, so the caller
// can read the CLI's files between requests while Converse keeps draining
// the server's output. Notifications go to notify, on Converse's
// goroutine. Requests the server makes of the client are refused: the
// conversations it runs ask nothing of the user.
type client struct {
	label  string
	notify func(method string, params json.RawMessage)
	pushes chan adapter.Output
	// done is closed once the conversation ended, and err says why.
	done chan struct{}
	err  error

	mu      sync.Mutex
	nextID  int
	pending map[int]chan appServerEnvelope
}

// rpcError is the server's refusal of a request.
type rpcError struct {
	Method  string
	Message string
}

var _ adapter.Pusher = (*client)(nil)

// newClient returns a client for a conversation not started yet, whose
// notifications go to notify.
func newClient(label string, notify func(method string, params json.RawMessage)) *client {
	return &client{
		label: label, notify: notify, pushes: make(chan adapter.Output), done: make(chan struct{}),
		nextID: exchangeInitializeID, pending: map[int]chan appServerEnvelope{},
	}
}

// Start writes nothing: requests go through Pushes.
func (c *client) Start() (adapter.Output, error) {
	return adapter.Output{}, nil
}

// Decode hands a reply to the request waiting for it, a notification to
// notify, and refuses a request from the server.
func (c *client) Decode(line []byte) (adapter.Output, error) {
	var envelope appServerEnvelope
	if err := json.Unmarshal(line, &envelope); err != nil {
		return adapter.Output{}, err
	}
	switch {
	case envelope.Method != "" && len(envelope.ID) > 0:
		refusal, err := json.Marshal(map[string]any{"id": envelope.ID, "error": map[string]any{"code": -32601, "message": "Remote answers no requests here"}})
		if err != nil {
			return adapter.Output{}, err
		}
		return adapter.Output{Writes: [][]byte{append(refusal, '\n')}}, nil
	case envelope.Method != "":
		c.notify(envelope.Method, envelope.Params)
	default:
		var id int
		if json.Unmarshal(envelope.ID, &id) != nil {
			return adapter.Output{}, nil
		}
		c.mu.Lock()
		reply, ok := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ok {
			reply <- envelope
		}
	}
	return adapter.Output{}, nil
}

// Send refuses input; the client writes through Pushes.
func (c *client) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// Pushes returns the client's requests.
func (c *client) Pushes() <-chan adapter.Output {
	return c.pushes
}

// run holds the conversation with the app server, started with args on
// machine, until it ends, then records why and closes done.
func (c *client) run(ctx context.Context, machine adapter.Machine, args []string) {
	c.err = machine.Converse(ctx, c, args...)
	close(c.done)
}

// call sends one request and blocks until its reply arrives, ctx ends, or
// the conversation ends, decoding the reply into result when it is not
// nil. A refusal is an *rpcError.
func (c *client) call(ctx context.Context, method string, params, result any) error {
	c.mu.Lock()
	id := c.nextID
	c.nextID++
	reply := make(chan appServerEnvelope, 1)
	c.pending[id] = reply
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()
	if err := c.push(ctx, method, map[string]any{"method": method, "id": id, "params": params}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.done:
		return fmt.Errorf("%s app-server closed during %s: %v", c.label, method, c.err)
	case envelope := <-reply:
		if envelope.Error != nil {
			return &rpcError{Method: method, Message: envelope.Error.Message}
		}
		if result != nil {
			if err := json.Unmarshal(envelope.Result, result); err != nil {
				return fmt.Errorf("decode %s %s response: %w", c.label, method, err)
			}
		}
		return nil
	}
}

// notification sends a notification.
func (c *client) notification(ctx context.Context, method string, params any) error {
	return c.push(ctx, method, map[string]any{"method": method, "params": params})
}

// push writes message, unless ctx or the conversation ends first.
func (c *client) push(ctx context.Context, method string, message any) error {
	line, err := json.Marshal(message)
	if err != nil {
		return err
	}
	select {
	case c.pushes <- adapter.Output{Writes: [][]byte{append(line, '\n')}}:
		return nil
	case <-c.done:
		return fmt.Errorf("%s app-server closed before %s: %v", c.label, method, c.err)
	case <-ctx.Done():
		return ctx.Err()
	}
}

// close closes the server's input, which makes it exit, and waits up to
// timeout for the conversation to end.
func (c *client) close(timeout time.Duration) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case c.pushes <- adapter.Output{CloseInput: true}:
	case <-c.done:
		return
	case <-timer.C:
		return
	}
	select {
	case <-c.done:
	case <-timer.C:
	}
}

// Error names the refused method and the server's reason.
func (e *rpcError) Error() string {
	return fmt.Sprintf("app-server rejected %s: %s", e.Method, e.Message)
}

// refusalMessage returns the server's reason when err is its refusal.
func refusalMessage(err error) (string, bool) {
	var refusal *rpcError
	if !errors.As(err, &refusal) {
		return "", false
	}
	return refusal.Message, true
}
