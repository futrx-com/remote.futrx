// Package live passes news to everyone who has a screen open right now.
package live

import (
	"errors"
	"sync"
)

const room = 64

// ErrBehind means a receiver was too slow. It connects again and loads what it missed.
var ErrBehind = errors.New("the receiver could not keep up")

// Topic is something people can follow, such as one chat or one list. The zero value is ready to use.
// It remembers nothing: what has to last goes into the database first.
type Topic struct {
	mu        sync.Mutex
	followers map[chan any]bool
}

// Send tells everyone who follows, and never waits for them.
func (t *Topic) Send(message any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for follower := range t.followers {
		select {
		case follower <- message:
		default:
			delete(t.followers, follower)
			close(follower)
		}
	}
}

// Follow gives the messages from now on. The channel closes when the receiver falls behind. Call leave at the end.
func (t *Topic) Follow() (messages <-chan any, leave func()) {
	follower := make(chan any, room)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.followers == nil {
		t.followers = map[chan any]bool{}
	}
	t.followers[follower] = true
	return follower, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.followers, follower)
	}
}

// Followers says how many are connected.
func (t *Topic) Followers() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.followers)
}
