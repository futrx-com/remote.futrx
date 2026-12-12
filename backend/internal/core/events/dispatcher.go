// Package events is the in-process event plumbing features share. A
// Dispatcher delivers one typed stream synchronously; a Bus delivers one
// asynchronously through a bounded queue. The feature that owns an event
// declares its type and the publish and subscribe methods around it, so
// subscribers stay typed and core holds no feature's events. Delivery is in
// memory only: there is no persistence, retry, or cross-process transport.
package events

import (
	"context"
	"sync"
)

// Dispatcher delivers events of one type to its subscribers synchronously,
// on the publisher's goroutine, in subscription order. Each publish works on
// a snapshot of the subscribers, so a subscriber may subscribe or
// unsubscribe while being notified, and concurrent publishes are safe. The
// zero value is ready to use.
type Dispatcher[Event any] struct {
	mu            sync.RWMutex
	nextID        uint64
	subscriptions []subscription[Event]
}

// subscription is one registered callback and the ID it was given, in
// subscription order starting at 0.
type subscription[Event any] struct {
	id     uint64
	notify func(context.Context, Event)
}

// Subscribe registers notify and returns an idempotent function that removes
// it.
func (d *Dispatcher[Event]) Subscribe(notify func(context.Context, Event)) (unsubscribe func()) {
	d.mu.Lock()
	id := d.nextID
	d.nextID++
	d.subscriptions = append(d.subscriptions, subscription[Event]{id: id, notify: notify})
	d.mu.Unlock()

	removed := false
	return func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		if removed {
			return
		}
		removed = true
		for index, subscription := range d.subscriptions {
			if subscription.id == id {
				d.subscriptions = append(d.subscriptions[:index], d.subscriptions[index+1:]...)
				return
			}
		}
	}
}

// Publish calls every current subscriber with event, in subscription order.
func (d *Dispatcher[Event]) Publish(ctx context.Context, event Event) {
	for _, subscription := range d.snapshot() {
		subscription.notify(ctx, event)
	}
}

// snapshot copies the current subscriptions.
func (d *Dispatcher[Event]) snapshot() []subscription[Event] {
	d.mu.RLock()
	defer d.mu.RUnlock()
	subscriptions := make([]subscription[Event], len(d.subscriptions))
	copy(subscriptions, d.subscriptions)
	return subscriptions
}
