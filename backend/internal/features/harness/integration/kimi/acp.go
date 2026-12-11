package kimi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// acpClient is the client side of one `kimi acp` conversation, run through
// Machine.Converse as an adapter.Pusher. A caller's request is written
// through Pushes and waits for the reply Decode hands it, so the caller can
// read files or start other commands between requests while Converse keeps
// draining kimi's output. Decode also collects the agent's text while a
// prompt runs and notes Kimi's notices that a compaction ended.
type acpClient struct {
	pushes chan adapter.Output
	// compaction receives a value when Kimi says a compaction completed or
	// was cancelled.
	compaction chan struct{}
	// done is closed once the conversation ended, and err says why.
	done chan struct{}
	err  error

	mu      sync.Mutex
	pending map[int]chan acpFrame
	receipt *strings.Builder
}

// acpFrame is one JSON-RPC message from kimi: a reply to a request (ID
// with Result or Error) or a notification (Method and Params), of which
// only session/update text chunks are read.
type acpFrame struct {
	ID            int
	Method        string
	Result, Error json.RawMessage
	Params        struct {
		Update struct {
			SessionUpdate string
			Content       struct{ Text string }
		}
	}
}

// acpError is kimi's refusal of a request.
type acpError struct {
	Method  string
	Code    int
	Message string
	Data    json.RawMessage
}

// newACPClient returns a client for a conversation not started yet.
func newACPClient() *acpClient {
	return &acpClient{
		pushes:     make(chan adapter.Output),
		compaction: make(chan struct{}, 1),
		done:       make(chan struct{}),
		pending:    map[int]chan acpFrame{},
	}
}

// Start writes nothing: requests go through Pushes.
func (c *acpClient) Start() (adapter.Output, error) {
	return adapter.Output{}, nil
}

// Decode hands a reply to the request waiting for it, adds an agent text
// chunk to the prompt's receipt, and notes the notice of a compaction's
// end. Requests kimi makes of the client are not answered; a context
// export makes none happen.
func (c *acpClient) Decode(line []byte) (adapter.Output, error) {
	var frame acpFrame
	if err := json.Unmarshal(line, &frame); err != nil {
		return adapter.Output{}, err
	}
	switch {
	case frame.Method == acpUpdate && frame.Params.Update.SessionUpdate == acpMessageChunk:
		text := frame.Params.Update.Content.Text
		c.mu.Lock()
		if c.receipt != nil {
			c.receipt.WriteString(text)
		}
		c.mu.Unlock()
		if strings.HasPrefix(text, compactionCompletedNotice) || strings.HasPrefix(text, compactionCancelledNotice) {
			select {
			case c.compaction <- struct{}{}:
			default:
			}
		}
	case frame.ID != 0 && frame.Method == "":
		c.mu.Lock()
		reply, ok := c.pending[frame.ID]
		delete(c.pending, frame.ID)
		c.mu.Unlock()
		if ok {
			reply <- frame
		}
	}
	return adapter.Output{}, nil
}

// Send refuses input; the client writes through Pushes.
func (c *acpClient) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// Pushes returns the client's requests.
func (c *acpClient) Pushes() <-chan adapter.Output {
	return c.pushes
}

// run holds the conversation with `kimi acp` on machine until it ends, then
// records why and closes done.
func (c *acpClient) run(ctx context.Context, machine adapter.Machine) {
	c.err = machine.Converse(ctx, c, "acp")
	close(c.done)
}

// request sends one JSON-RPC call and blocks until its reply arrives, ctx
// ends, or the conversation ends, decoding the reply into result when it
// is non-nil. For a prompt it returns the agent text sent during the call.
// A refusal is an *acpError.
func (c *acpClient) request(ctx context.Context, id int, method string, params, result any) (string, error) {
	line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return "", err
	}
	reply := make(chan acpFrame, 1)
	c.mu.Lock()
	c.pending[id] = reply
	if method == acpPrompt {
		c.receipt = &strings.Builder{}
	}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		if method == acpPrompt {
			c.receipt = nil
		}
		c.mu.Unlock()
	}()
	select {
	case c.pushes <- adapter.Output{Writes: [][]byte{append(line, '\n')}}:
	case <-c.done:
		return "", fmt.Errorf("Kimi ACP closed before %s: %v", method, c.err)
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-c.done:
		return "", fmt.Errorf("Kimi ACP closed during %s: %v", method, c.err)
	case frame := <-reply:
		if frame.Error != nil {
			refusal := &acpError{Method: method}
			_ = json.Unmarshal(frame.Error, refusal)
			return "", refusal
		}
		if result != nil {
			if err := json.Unmarshal(frame.Result, result); err != nil {
				return "", err
			}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.receipt == nil {
			return "", nil
		}
		return c.receipt.String(), nil
	}
}

// close closes kimi's input, which makes `kimi acp` exit, and waits up to
// timeout for the conversation to end.
func (c *acpClient) close(timeout time.Duration) {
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

// Error names the refused method and kimi's reason.
func (e *acpError) Error() string {
	if e.Message == "" {
		return "Kimi rejected " + e.Method
	}
	return fmt.Sprintf("Kimi rejected %s: %s", e.Method, e.Message)
}

// missingSource reports whether err is kimi refusing to fork source because
// the session does not exist: invalid params naming the session, as Kimi
// 2.7.3 answers, or an older Kimi's "Session not found".
func missingSource(err error, source string) bool {
	var refusal *acpError
	if !errors.As(err, &refusal) || refusal.Method != acpFork || refusal.Code != acpInvalidParams {
		return false
	}
	var data struct {
		SessionID string `json:"sessionId"`
		Legacy    string `json:"session_id"`
	}
	if json.Unmarshal(refusal.Data, &data) != nil {
		return false
	}
	return data.SessionID == source || data.Legacy == acpLegacyMissingSession
}
