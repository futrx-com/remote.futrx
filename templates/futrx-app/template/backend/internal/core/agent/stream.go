package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"strings"
)

// Function exposes one app-owned operation. Invoke is never serialized.
type Function struct {
	Name        string                               `json:"name"`
	Description string                               `json:"description"`
	Parameters  json.RawMessage                      `json:"parameters"`
	Invoke      func(json.RawMessage) (string, bool) `json:"-"`
}

type event struct {
	Type      string          `json:"type"`
	ChatID    string          `json:"chatId"`
	TurnID    string          `json:"turnId"`
	Text      string          `json:"text"`
	CallID    string          `json:"callId"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (a *Agent) stream(ctx context.Context, turn request) (Reply, error) {
	response, err := a.request(ctx, "complete", turn)
	if err != nil {
		return Reply{}, err
	}
	defer response.Body.Close()
	var reply Reply
	var output strings.Builder
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(nil, maxAnswer)
	for scanner.Scan() {
		line, ok := strings.CutPrefix(scanner.Text(), "data:")
		if !ok {
			continue
		}
		var e event
		if json.Unmarshal([]byte(line), &e) != nil {
			return Reply{}, ErrFailed
		}
		if reply.ChatID == "" && e.Type != "start" {
			return Reply{}, ErrFailed
		}
		switch e.Type {
		case "start":
			if reply.ChatID != "" || e.ChatID == "" || e.TurnID == "" || (turn.ChatID != "" && e.ChatID != turn.ChatID) {
				return Reply{}, ErrFailed
			}
			reply.ChatID = e.ChatID
			reply.TurnID = e.TurnID
		case "delta":
			if output.Len()+len(e.Text) > maxAnswer {
				return Reply{}, ErrFailed
			}
			output.WriteString(e.Text)
		case "tool_call":
			// After admission, even a busy tool connection must not replay the turn.
			if !a.result(ctx, e, turn.Tools) {
				return Reply{}, ErrFailed
			}
		case "done":
			if reply.ChatID != e.ChatID || reply.TurnID != e.TurnID {
				return Reply{}, ErrFailed
			}
			reply.Output = output.String()
			return reply, nil
		case "error":
			return Reply{}, ErrFailed
		}
	}
	if ctx.Err() != nil {
		return Reply{}, ctx.Err()
	}
	return Reply{}, ErrFailed // Only a matching done event completes a turn.
}

func (a *Agent) result(ctx context.Context, e event, functions []Function) bool {
	if e.CallID == "" || len(e.Arguments) > 64<<10 {
		return false
	}
	output, ok := "Unknown function or invalid arguments.", false
	for _, f := range functions {
		if f.Name == e.Name && f.Invoke != nil {
			if result, valid := f.Invoke(e.Arguments); valid && len(result) <= 64<<10 {
				output, ok = result, true
			}
			break
		}
	}
	// The event stream is still open, so the HTTP transport uses another connection.
	response, err := a.request(ctx, "tool-result", map[string]any{"callId": e.CallID, "output": output, "isError": !ok})
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == 204
}
