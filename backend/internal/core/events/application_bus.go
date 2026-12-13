package events

import (
	"context"
	"log"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

const applicationEventBusQueueCapacity = 256

// ApplicationBus is the bus of dynamically named application events: the
// public envelope applications publish and subscribe to through their
// manifests, and the canonical events Remote publishes about them.
type ApplicationBus = Bus[applications.Event]

// NewApplicationBus creates the bus of dynamically named application events
// inside the Remote process. Its worker lives until ctx is canceled or Close
// is called. Delivery is in-memory, bounded, and asynchronous so a core
// callback can never run inline under a producer-owned lifecycle or instance
// lock; a full queue drops the new event and logs it. It deliberately
// provides no persistence, retry, or cross-process transport.
func NewApplicationBus(ctx context.Context) *ApplicationBus {
	return newApplicationBus(ctx, applicationEventBusQueueCapacity)
}

// newApplicationBus creates an application event bus with a queue of capacity
// events. Each subscriber gets its own copy of the payload, and dropped events
// and panicking subscribers are logged.
func newApplicationBus(parent context.Context, capacity int) *ApplicationBus {
	return NewBus(parent, BusConfig[applications.Event]{
		Capacity: capacity,
		Clone:    cloneApplicationEvent,
		OnDrop: func(event applications.Event) {
			log.Printf(
				"lifecycle: application event queue full; dropping %s event %s",
				event.Source.Publisher,
				event.Name,
			)
		},
		OnPanic: func(subscriberID uint64, event applications.Event, failure any) {
			log.Printf(
				"lifecycle: application event subscriber %d panicked handling %s event %s: %v",
				subscriberID,
				event.Source.Publisher,
				event.Name,
				failure,
			)
		},
	})
}

// cloneApplicationEvent copies the event's payload so the publisher and each
// subscriber hold their own bytes.
func cloneApplicationEvent(event applications.Event) applications.Event {
	event.Payload = append(event.Payload[:0:0], event.Payload...)
	return event
}
