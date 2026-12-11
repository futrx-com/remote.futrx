package service

import (
	"sync"

	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// Subscription is one client's stream of a chat's events from the Hub.
type Subscription struct {
	room   *room
	events chan servicechat.Event
	mu     sync.Mutex
	closed bool
}

// Events returns the stream. It is closed when the subscription is closed or
// falls too far behind.
func (s *Subscription) Events() <-chan servicechat.Event {
	return s.events
}

// Close stops the stream and closes its channel.
func (s *Subscription) Close() {
	s.room.mu.Lock()
	delete(s.room.subs, s)
	s.room.mu.Unlock()
	s.closeChannel()
}

// SendTransient sends ev to this subscriber only, without writing it, unless
// its buffer is full.
func (s *Subscription) SendTransient(ev servicechat.Event) {
	_ = s.trySend(ev)
}

// trySend queues ev and reports whether it fit.
func (s *Subscription) trySend(ev servicechat.Event) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	select {
	case s.events <- ev:
		return true
	default:
		return false
	}
}

// closeChannel closes the stream once.
func (s *Subscription) closeChannel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	close(s.events)
}
