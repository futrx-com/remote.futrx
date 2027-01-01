package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"app/internal/core/live"
)

// Stream sends messages to one screen for as long as it is open (server-sent events).
type Stream struct {
	*connection
	w      http.ResponseWriter
	mu     sync.Mutex
	opened bool
}

// Stream keeps a request open and sends messages as they happen. It opens with the first Send or Follow; an error
// before that is an ordinary answer. Returning nil means it is finished. After any other end the screen connects again.
func (rt *Routes) Stream(path string, handler func(r *http.Request, stream *Stream) error) {
	rt.Raw("GET "+path, func(w http.ResponseWriter, r *http.Request) error {
		connection, leave, err := rt.live.add(r)
		if err != nil {
			return err
		}
		stream := &Stream{connection: connection, w: w}
		defer leave()
		err = handler(r.WithContext(connection.ctx), stream)
		if err == nil {
			stream.write("done", struct{}{})
			return nil
		}
		if !stream.isOpen() {
			return err
		}
		if refused := connection.refusal(r, err); refused != nil {
			stream.write("problem", shown(refused))
		}
		return nil
	})
}

// Send sends one message as JSON.
func (s *Stream) Send(message any) error { return s.write("message", message) }

// Follow sends everything the topic says from now on. It returns when the screen is closed.
func (s *Stream) Follow(topic *live.Topic) error {
	messages, leave := topic.Follow()
	defer leave()
	if err := s.write("beat", struct{}{}); err != nil { // Now the screen knows it misses nothing anymore.
		return err
	}
	return s.pass(messages, s.Send)
}

func (s *Stream) isOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opened
}

func (s *Stream) write(event string, message any) error {
	text, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("message as JSON: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return errGone
	}
	control := http.NewResponseController(s.w)
	if !s.opened {
		s.opened = true
		s.w.Header().Set("Content-Type", "text/event-stream")
		s.w.Header().Set("Cache-Control", "no-store, no-transform") // Compressing a stream costs the proxy memory for nothing.
		s.w.Header().Set("X-Accel-Buffering", "no")                 // Some proxies would collect messages first.
		s.beat(func() error { return s.write("beat", struct{}{}) })
	}
	if err := control.SetWriteDeadline(time.Now().Add(patience)); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, text); err != nil {
		return errGone
	}
	if control.Flush() != nil {
		return errGone
	}
	return nil
}
