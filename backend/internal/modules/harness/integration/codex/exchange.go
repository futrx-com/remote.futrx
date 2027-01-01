package codex

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
)

// Exchange is an adapter.Protocol, for Machine.Converse with the app
// server, that completes the handshake, sends its calls, and gathers their
// answers, following a call's pages, then closes the input. It performs no
// I/O, and is used once.
type Exchange struct {
	calls []Call
	// pages holds each call's answers, by call index; failures each
	// call's error answer.
	pages    [][]json.RawMessage
	failures []error
	// waiting maps the ID of each request not yet answered to its call.
	waiting map[int]int
	nextID  int
	out     adapter.Output
}

// Call is one request an Exchange sends.
type Call struct {
	Method string
	Params any
	// Next, when set, returns the params of the request for the page after
	// result, or nil when result was the last page.
	Next func(result json.RawMessage) any
	// FirstPageEnough keeps the pages already answered when a later one
	// fails or never comes, instead of failing the call.
	FirstPageEnough bool
}

var _ adapter.Protocol = (*Exchange)(nil)

// NewExchange returns an Exchange that sends calls once the server has
// answered the handshake.
func NewExchange(calls ...Call) *Exchange {
	return &Exchange{
		calls: calls, pages: make([][]json.RawMessage, len(calls)), failures: make([]error, len(calls)),
		waiting: map[int]int{}, nextID: exchangeFirstCallID,
	}
}

// Results returns the answers to the call of method, a page each, or the
// error the server answered it with, or ErrExchangeUnanswered when the
// server ended without answering it. A call whose FirstPageEnough returns
// the pages it has once the first is answered.
func (e *Exchange) Results(method string) ([]json.RawMessage, error) {
	for index, call := range e.calls {
		if call.Method != method {
			continue
		}
		if call.FirstPageEnough && len(e.pages[index]) > 0 {
			return e.pages[index], nil
		}
		if e.failures[index] != nil {
			return nil, e.failures[index]
		}
		if e.unanswered(index) {
			return nil, fmt.Errorf("%w: %s", ErrExchangeUnanswered, method)
		}
		return e.pages[index], nil
	}
	return nil, fmt.Errorf("%w: %s", ErrExchangeUnanswered, method)
}

// Start sends the initialize request.
func (e *Exchange) Start() (adapter.Output, error) {
	e.write(map[string]any{"method": "initialize", "id": exchangeInitializeID, "params": initializeParams()})
	return e.flush(), nil
}

// Decode reads one answer: the handshake's sends the calls, a call's is
// kept, with a request for its next page when there is one. Requests and
// notifications from the server are ignored.
func (e *Exchange) Decode(line []byte) (adapter.Output, error) {
	var envelope appServerEnvelope
	if err := json.Unmarshal(line, &envelope); err != nil {
		return adapter.Output{}, err
	}
	if envelope.Method != "" || len(envelope.ID) == 0 {
		return adapter.Output{}, nil
	}
	var id int
	if json.Unmarshal(envelope.ID, &id) != nil {
		return adapter.Output{}, nil
	}
	if id == exchangeInitializeID {
		if envelope.Error != nil {
			for index := range e.calls {
				e.failures[index] = fmt.Errorf("initialize: %s", envelope.Error.Message)
			}
			e.out.CloseInput = true
			return e.flush(), nil
		}
		e.write(map[string]any{"method": "initialized", "params": map[string]any{}})
		for index, call := range e.calls {
			e.send(index, call.Params)
		}
		e.finishWhenAnswered()
		return e.flush(), nil
	}
	index, ok := e.waiting[id]
	if !ok {
		return adapter.Output{}, nil
	}
	delete(e.waiting, id)
	call := e.calls[index]
	switch {
	case envelope.Error != nil:
		e.failures[index] = errors.New(envelope.Error.Message)
	default:
		e.pages[index] = append(e.pages[index], cloneRaw(envelope.Result))
		if call.Next != nil {
			if params := call.Next(envelope.Result); params != nil {
				e.send(index, params)
			}
		}
	}
	e.finishWhenAnswered()
	return e.flush(), nil
}

// Send refuses input: an exchange takes none.
func (e *Exchange) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// send writes the request of call index with params.
func (e *Exchange) send(index int, params any) {
	id := e.nextID
	e.nextID++
	e.waiting[id] = index
	e.write(map[string]any{"method": e.calls[index].Method, "id": id, "params": params})
}

// finishWhenAnswered closes the input once every request is answered.
func (e *Exchange) finishWhenAnswered() {
	if len(e.waiting) == 0 {
		e.out.CloseInput = true
	}
}

// unanswered reports whether call index never got an answer.
func (e *Exchange) unanswered(index int) bool {
	if len(e.pages[index]) == 0 {
		return true
	}
	for _, waiting := range e.waiting {
		if waiting == index {
			return true
		}
	}
	return false
}

// write adds message, as one JSON line, to the current output.
func (e *Exchange) write(message any) {
	line, err := json.Marshal(message)
	if err != nil {
		return
	}
	e.out.Writes = append(e.out.Writes, append(line, '\n'))
}

// flush returns the current output and starts a new one.
func (e *Exchange) flush() adapter.Output {
	out := e.out
	e.out = adapter.Output{}
	return out
}

// initializeParams identifies Remote as the app server's client and turns
// on its experimental API.
func initializeParams() map[string]any {
	return map[string]any{
		"clientInfo":   map[string]string{"name": "remote-futrx", "title": "Remote", "version": "1"},
		"capabilities": map[string]bool{"experimentalApi": true},
	}
}
