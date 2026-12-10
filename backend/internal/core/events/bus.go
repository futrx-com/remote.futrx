package events

import (
	"context"
	"sync"
)

// Bus delivers events of one type asynchronously. Publish never waits on a
// subscriber: it snapshots the current subscribers and queues the event, and
// one worker delivers accepted events to their snapshots in order, so a
// callback can never run inline under the publisher's locks. The queue is
// bounded; when it is full the new event is dropped and BusConfig.OnDrop is
// told. Subscribers receive the bus's own context, not the publisher's, which
// is canceled when the bus closes.
type Bus[Event any] struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	queue  chan delivery[Event]
	close  sync.Once
	events Dispatcher[Event]
	config BusConfig[Event]
}

// BusConfig sets a Bus's queue size and what it does with each event.
type BusConfig[Event any] struct {
	// Capacity is how many accepted events may wait for the worker.
	Capacity int
	// Clone copies an event so the publisher and each subscriber get their
	// own, for events that carry mutable data such as a byte slice. Nil means
	// events are delivered as they are.
	Clone func(Event) Event
	// OnDrop is told about an event dropped because the queue was full.
	OnDrop func(event Event)
	// OnPanic is told about a subscriber that panicked. The worker recovers
	// and carries on with the next subscriber.
	OnPanic func(subscriberID uint64, event Event, failure any)
}

// delivery is one accepted event and the subscribers it goes to.
type delivery[Event any] struct {
	event         Event
	subscriptions []subscription[Event]
}

// NewBus starts a bus whose worker lives until ctx is canceled or Close is
// called. A nil ctx means context.Background.
func NewBus[Event any](ctx context.Context, config BusConfig[Event]) *Bus[Event] {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	bus := &Bus[Event]{
		ctx:    ctx,
		cancel: cancel,
		done:   make(chan struct{}),
		queue:  make(chan delivery[Event], config.Capacity),
		config: config,
	}
	go bus.run()
	return bus
}

// Publish snapshots the current subscribers and queues a copy of event
// without blocking. An event with no subscribers, or published after Close,
// is ignored. The publishing context is not retained: it may be canceled as
// soon as Publish returns.
func (b *Bus[Event]) Publish(_ context.Context, event Event) {
	if b.ctx.Err() != nil {
		return
	}
	accepted := delivery[Event]{
		event:         b.clone(event),
		subscriptions: b.events.snapshot(),
	}
	if len(accepted.subscriptions) == 0 {
		return
	}
	select {
	case <-b.ctx.Done():
		return
	case b.queue <- accepted:
	default:
		if b.config.OnDrop != nil {
			b.config.OnDrop(event)
		}
	}
}

// Subscribe registers a callback and returns an idempotent function that
// removes it. A queued event keeps the subscriber snapshot taken when it was
// published, even if a callback later unsubscribes. Each callback gets its
// own copy of the event.
func (b *Bus[Event]) Subscribe(subscriber func(context.Context, Event)) (unsubscribe func()) {
	return b.events.Subscribe(func(ctx context.Context, event Event) {
		subscriber(ctx, b.clone(event))
	})
}

// Close stops accepting events, cancels the context given to callbacks, and
// waits for the worker to exit. It is safe to call more than once.
// Subscribers must honor context cancellation and must not call Close from
// inside their own callback.
func (b *Bus[Event]) Close() {
	b.close.Do(b.cancel)
	<-b.done
}

// run delivers accepted events in order until the bus closes.
func (b *Bus[Event]) run() {
	defer close(b.done)
	for {
		if b.ctx.Err() != nil {
			return
		}
		select {
		case <-b.ctx.Done():
			return
		case accepted := <-b.queue:
			for _, subscription := range accepted.subscriptions {
				if b.ctx.Err() != nil {
					return
				}
				b.notify(subscription, accepted.event)
			}
		}
	}
}

// notify calls one subscriber, recovering and reporting a panic.
func (b *Bus[Event]) notify(subscription subscription[Event], event Event) {
	defer func() {
		if failure := recover(); failure != nil && b.config.OnPanic != nil {
			b.config.OnPanic(subscription.id, event, failure)
		}
	}()
	subscription.notify(b.ctx, event)
}

// clone copies event with BusConfig.Clone, if there is one.
func (b *Bus[Event]) clone(event Event) Event {
	if b.config.Clone == nil {
		return event
	}
	return b.config.Clone(event)
}
