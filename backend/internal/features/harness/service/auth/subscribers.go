package auth

import "sync"

// subscribers is the set of status channels a login service fans its latest
// status out to. It has no lock of its own: the owning service guards it with
// the mutex that also guards the status, so a new subscriber's first status
// and every broadcast are read under that one lock. The zero value is ready to
// use.
type subscribers[T any] struct {
	chans map[chan T]struct{}
}

// subscribe registers a channel with room for buffer statuses and delivers
// current() to it. It takes mu to register the channel and read current, then
// releases mu before the first send. The returned function unsubscribes and
// closes the channel unless a broadcast already dropped it.
func (s *subscribers[T]) subscribe(mu sync.Locker, buffer int, current func() T) (<-chan T, func()) {
	ch := make(chan T, buffer)
	mu.Lock()
	if s.chans == nil {
		s.chans = map[chan T]struct{}{}
	}
	s.chans[ch] = struct{}{}
	status := current()
	mu.Unlock()
	ch <- status

	cancel := func() {
		mu.Lock()
		s.unsubscribe(ch)
		mu.Unlock()
	}
	return ch, cancel
}

// unsubscribe removes ch and closes it if it is still registered. The caller
// must hold the owner's lock.
func (s *subscribers[T]) unsubscribe(ch chan T) {
	if _, ok := s.chans[ch]; ok {
		delete(s.chans, ch)
		close(ch)
	}
}

// broadcast sends status to every subscriber without blocking, dropping and
// closing any whose buffer is full. The caller must hold the owner's lock.
func (s *subscribers[T]) broadcast(status T) {
	for ch := range s.chans {
		select {
		case ch <- status:
		default:
			delete(s.chans, ch)
			close(ch)
		}
	}
}
