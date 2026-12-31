package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/coder/websocket"

	"app/internal/core/live"
)

const (
	beatText = "beat"
	refused  = 4000 // Added to the status, such as 4404. The screen shows the reason and stops trying.
)

// Socket talks with one screen in both directions (WebSocket).
type Socket struct {
	*connection
	w    http.ResponseWriter
	r    *http.Request
	mu   sync.Mutex
	conn *websocket.Conn
	err  error
}

// Socket opens a conversation. The handler reads in a loop until Read fails, and returns that error.
// Returning nil means it is finished. After any other end the screen connects again.
func (rt *Routes) Socket(path string, handler func(r *http.Request, socket *Socket) error) {
	rt.Raw("GET "+path, func(w http.ResponseWriter, r *http.Request) error {
		connection, leave, err := rt.live.add(r)
		if err != nil {
			return err
		}
		socket := &Socket{connection: connection, w: w, r: r}
		defer leave()
		defer func() {
			if socket.conn != nil {
				socket.conn.CloseNow()
			}
		}()
		err = handler(r.WithContext(connection.ctx), socket)
		// Browsers can't read an ordinary answer here, so even a refusal opens it first.
		conn, openError := socket.open()
		if openError != nil || connection.ctx.Err() != nil {
			return nil
		}
		if err == nil {
			conn.Close(websocket.StatusNormalClosure, "")
		} else if known := connection.refusal(r, err); known != nil {
			conn.Close(websocket.StatusCode(refused+known.Status), short(known.Message))
		} else {
			conn.Close(websocket.StatusGoingAway, "")
		}
		return nil
	})
}

func (s *Socket) open() (*websocket.Conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.conn != nil || s.err != nil {
		return s.conn, s.err
	}
	// It refuses other websites, which the browser would let through.
	conn, err := websocket.Accept(s.w, s.r, nil)
	if err != nil {
		s.err = errGone // Accept has answered already.
		return nil, s.err
	}
	conn.SetReadLimit(maxBody)
	s.conn = conn
	s.beat(func() error { return s.write(conn, websocket.MessageText, []byte(beatText)) })
	return conn, nil
}

// Read waits for the next message and fills target from its JSON. A *[]byte gets it as it is, for sound and other data.
func (s *Socket) Read(target any) error {
	conn, err := s.open()
	if err != nil {
		return err
	}
	for {
		ctx, cancel := context.WithTimeout(s.ctx, silence)
		_, text, err := conn.Read(ctx)
		cancel()
		if err != nil {
			return errGone
		}
		if string(text) == beatText {
			continue
		}
		if raw, ok := target.(*[]byte); ok {
			*raw = text
			return nil
		}
		return decode(bytes.NewReader(text), target)
	}
}

// Send sends one message as JSON, or a []byte as it is. It may be called from several places at once.
func (s *Socket) Send(message any) error {
	conn, err := s.open()
	if err != nil {
		return err
	}
	if raw, ok := message.([]byte); ok {
		return s.write(conn, websocket.MessageBinary, raw)
	}
	text, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("message as JSON: %w", err)
	}
	return s.write(conn, websocket.MessageText, text)
}

// Join sends everything the topic says from now on, while the handler goes on reading.
func (s *Socket) Join(topic *live.Topic) {
	messages, leave := topic.Follow()
	s.work.Go(func() {
		defer leave()
		if s.pass(messages, s.Send) != nil {
			s.end()
		}
	})
}

func (s *Socket) write(conn *websocket.Conn, kind websocket.MessageType, text []byte) error {
	ctx, cancel := context.WithTimeout(s.ctx, patience)
	defer cancel()
	if err := conn.Write(ctx, kind, text); err != nil {
		return errors.Join(errGone, err)
	}
	return nil
}

// A reason has room for 123 bytes.
func short(text string) string {
	for len(text) > 120 {
		runes := []rune(text)
		text = string(runes[:len(runes)-1])
	}
	return text
}
