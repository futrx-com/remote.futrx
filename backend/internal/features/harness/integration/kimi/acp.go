package kimi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// acpFrame is one JSON-RPC message read from `kimi acp` stdout: either a reply
// to a request (ID with Result or Error) or a notification (Method and Params),
// of which only session/update text chunks are used.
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

// ACP sends updates while the CLI is compacting in the background. Keep its
// stdout drained even while the adapter waits on the main-agent journal.
type acpClient struct {
	input   io.WriteCloser
	replies chan acpFrame
	done    chan struct{}
	err     error
	mu      sync.Mutex
	receipt *strings.Builder
}

// startACP starts cmd (a `kimi acp` server) with piped stdin and stdout and
// returns a client for it. A background goroutine reads stdout until EOF,
// collecting agent message chunks for the active prompt and handing replies to
// request; on a decode error it kills the process. When the process exits its
// error is recorded and done is closed.
func startACP(ctx context.Context, cmd *exec.Cmd) (*acpClient, error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	harnessruntime.TerminateOnCancel(cmd)
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	c := &acpClient{input: in, replies: make(chan acpFrame, 1), done: make(chan struct{})}
	go func() {
		dec := json.NewDecoder(out)
		for {
			var f acpFrame
			err := dec.Decode(&f)
			if err != nil {
				if err != io.EOF {
					c.err = err
					_ = cmd.Process.Kill()
				}
				break
			}
			if f.Method == "session/update" && f.Params.Update.SessionUpdate == "agent_message_chunk" {
				c.mu.Lock()
				if c.receipt != nil {
					c.receipt.WriteString(f.Params.Update.Content.Text)
				}
				c.mu.Unlock()
			} else if f.ID != 0 && f.Method == "" {
				select {
				case c.replies <- f:
				case <-ctx.Done():
				}
			}
		}
		out.Close()
		c.err = errors.Join(c.err, cmd.Wait())
		close(c.done)
	}()
	return c, nil
}

// request sends one JSON-RPC call and blocks until its reply arrives, ctx ends,
// or the ACP process exits, decoding the reply into result when it is non-nil.
// For session/prompt it returns the agent text streamed during the call;
// otherwise the text is empty. Calls must not overlap: replies with another id
// are discarded. A Kimi error reply fails the call, and a session/fork of a
// missing source session wraps service.ErrCompactionUnavailable.
func (c *acpClient) request(ctx context.Context, id int, method string, params any, result any) (string, error) {
	if method == "session/prompt" {
		c.mu.Lock()
		c.receipt = &strings.Builder{}
		c.mu.Unlock()
		defer func() { c.mu.Lock(); c.receipt = nil; c.mu.Unlock() }()
	}
	err := json.NewEncoder(c.input).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		return "", err
	}
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-c.done:
			return "", fmt.Errorf("Kimi ACP closed during %s: %v", method, c.err)
		case reply := <-c.replies:
			if reply.ID != id {
				continue
			}
			if reply.Error != nil {
				var failure struct {
					Code int
					Data struct {
						Session string `json:"session_id"`
					}
				}
				if method == "session/fork" && json.Unmarshal(reply.Error, &failure) == nil && failure.Code == -32602 && failure.Data.Session == "Session not found" {
					return "", fmt.Errorf("%w: Kimi source session is missing", service.ErrCompactionUnavailable)
				}
				return "", fmt.Errorf("Kimi rejected %s", method)
			}
			if result != nil {
				if err := json.Unmarshal(reply.Result, result); err != nil {
					return "", err
				}
			}
			c.mu.Lock()
			var text string
			if c.receipt != nil {
				text = c.receipt.String()
			}
			c.mu.Unlock()
			return text, nil
		}
	}
}
