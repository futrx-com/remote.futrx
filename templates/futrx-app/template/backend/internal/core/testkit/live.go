package testkit

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coder/websocket"
)

const patience = 5 * time.Second

// Stream is a screen that listens to a Routes.Stream address.
type Stream struct {
	k     *Kit
	lines *bufio.Scanner
	Close func()
}

// Stream opens one and waits until it is ready.
func (k *Kit) Stream(path string) *Stream {
	k.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	request, err := http.NewRequestWithContext(ctx, "GET", k.URL+path, nil)
	must(k.t, err)
	response, err := http.DefaultClient.Do(request)
	must(k.t, err)
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" {
		k.t.Fatalf("%s answered %d without a stream", path, response.StatusCode)
	}
	stream := &Stream{k: k, lines: bufio.NewScanner(response.Body), Close: func() {
		cancel()
		response.Body.Close()
	}}
	k.t.Cleanup(stream.Close)
	return stream
}

// Next fills target with the next message and says what kind it was: message, done, problem, or "" when it was cut off.
func (s *Stream) Next(target any) string {
	s.k.t.Helper()
	late := time.AfterFunc(patience, s.Close)
	defer late.Stop()
	event := ""
	for s.lines.Scan() {
		if name, ok := strings.CutPrefix(s.lines.Text(), "event: "); ok {
			event = name
		} else if text, ok := strings.CutPrefix(s.lines.Text(), "data: "); ok && event != "beat" {
			if target != nil {
				must(s.k.t, json.Unmarshal([]byte(text), target))
			}
			return event
		}
	}
	return ""
}

// Socket is a screen that talks to a Routes.Socket address.
type Socket struct {
	k    *Kit
	conn *websocket.Conn
}

// Socket opens one.
func (k *Kit) Socket(path string) *Socket {
	k.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, k.URL+path, nil)
	must(k.t, err)
	k.t.Cleanup(func() { conn.CloseNow() })
	return &Socket{k, conn}
}

// Send sends message as JSON, or a []byte as it is.
func (s *Socket) Send(message any) {
	s.k.t.Helper()
	kind := websocket.MessageBinary
	text, raw := message.([]byte)
	if !raw {
		var err error
		text, err = json.Marshal(message)
		must(s.k.t, err)
		kind = websocket.MessageText
	}
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	must(s.k.t, s.conn.Write(ctx, kind, text))
}

// Next fills target with the next message. A *[]byte gets it as it is.
func (s *Socket) Next(target any) {
	s.k.t.Helper()
	text, err := s.read()
	must(s.k.t, err)
	if raw, ok := target.(*[]byte); ok {
		*raw = text
		return
	}
	must(s.k.t, json.Unmarshal(text, target))
}

// Closed waits for the end and gives its number and reason. The number is -1 when it was cut off.
func (s *Socket) Closed() (int, string) {
	s.k.t.Helper()
	for {
		if _, err := s.read(); err != nil {
			var end websocket.CloseError
			errors.As(err, &end)
			return int(websocket.CloseStatus(err)), end.Reason
		}
	}
}

// Close leaves, like closing the screen.
func (s *Socket) Close() { s.conn.CloseNow() }

func (s *Socket) read() ([]byte, error) {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), patience)
		_, text, err := s.conn.Read(ctx)
		cancel()
		if err != nil || string(text) != "beat" {
			return text, err
		}
	}
}
