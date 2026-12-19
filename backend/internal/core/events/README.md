# Events

In-process events that services publish to and subscribe through. A service
that wants to react to something another part of Remote did subscribes here
instead of being called directly, and a service that does something others may
care about publishes here instead of knowing who listens.

Everything is in memory. There is no persistence, replay, retry, cross-process
transport, or global registry: publishers and subscribers are ordinary values
connected explicitly by the wiring.

## What is here

| File | What it is |
| --- | --- |
| [dispatcher.go](dispatcher.go) | `Dispatcher[E]`: delivers one typed event stream synchronously |
| [bus.go](bus.go) | `Bus[E]`: delivers one typed event stream asynchronously through a bounded queue |
| [update.go](update.go) | Self-update events: `UpdatePublisher`, `UpdateEvent`, `UpdateSubscriber` |
| [application.go](application.go) | Application catalog and installed-copy events: `ApplicationPublisher` and its two subscriber interfaces |
| [application_bus.go](application_bus.go) | `ApplicationBus`, the bus of public application events, built by `NewApplicationBus` |
| [application_bridge.go](application_bridge.go) | `ApplicationEventBridge`: turns application lifecycle events into public application events |

Import the package as `coreevents` inside a module, because the module's own
layers share common names. A module's `service/` and `integration/` may import
it, and so may the wiring; `transport/` and `storage/` may not.

## Choosing a Dispatcher or a Bus

| | `Dispatcher` | `Bus` |
| --- | --- | --- |
| Subscribers run | On the publisher's goroutine, before `Publish` returns | On one worker goroutine, after `Publish` returns |
| Order | Subscription order | Publish order, then subscription order |
| A slow subscriber | Slows the publisher | Delays later events; when the queue is full, new events are dropped |
| A panicking subscriber | Panics in the publisher | Is recovered and reported to `OnPanic`; delivery carries on |
| Context given to subscribers | The publisher's | The bus's own, canceled by `Close` |
| Setup | The zero value is ready | `NewBus`, and `Close` on shutdown |

Use a **Dispatcher** when publishing is rare, subscribers are quick, and the
publisher may wait for them, as with self-update and application lifecycle
events. Use a **Bus** when the publisher must never wait for subscribers, for
example when it publishes while holding its own locks, as the application bus
does.

Both take a snapshot of the subscribers for each event, so a subscriber may
subscribe or unsubscribe while it is being notified, and both return an
idempotent `unsubscribe` function.

## Subscribing to an existing stream

Implement the stream's subscriber interface in your service:

```go
// UpdateLog logs every finished self-update.
type UpdateLog struct{}

// OnUpdate logs succeeded and failed updates and ignores the rest.
func (UpdateLog) OnUpdate(_ context.Context, event coreevents.UpdateEvent) {
	switch event.State {
	case coreevents.UpdateSucceeded, coreevents.UpdateFailed:
		log.Printf("update to %s by %s: %s", event.Target, event.StartedBy, event.State)
	}
}
```

Then subscribe it in the wiring, where the publisher is built, and unsubscribe
on shutdown:

```go
updateLifecycle := coreevents.NewUpdatePublisher()
unsubscribe := updateLifecycle.Subscribe(UpdateLog{})
defer unsubscribe()
```

A `Dispatcher` subscriber runs inside the publisher's call. Keep it quick, and
start a goroutine or use a `Bus` for slow work such as network calls.

## Publishing from a service

Declare the methods your service calls as a small interface next to the
service, and let the wiring pass in the publisher. Your tests can then pass a
fake that records what was published:

```go
// UpdateLifecyclePublisher reports update transitions.
// coreevents.UpdatePublisher implements it.
type UpdateLifecyclePublisher interface {
	PublishUpdateStarted(ctx context.Context, target, kind, startedBy string)
	PublishUpdateSucceeded(ctx context.Context, target, kind, startedBy string)
	PublishUpdateFailed(ctx context.Context, target, kind, startedBy string)
}
```

Publish only after the thing has actually happened, such as after the store
saved it, and never pass secrets, credentials, or raw user content in an
event: subscribers you do not know about will see it.

## Adding a new event stream

Add a file to this package with the event, its states, a subscriber interface,
and a publisher that wraps a `Dispatcher`. Subscribers then depend on precise
types and methods, never on the `Dispatcher` itself:

```go
// JobState identifies the transition a JobEvent represents.
type JobState string

const (
	JobStarted  JobState = "started"
	JobFinished JobState = "finished"
)

// JobEvent identifies one background job transition.
type JobEvent struct {
	State JobState
	JobID string
}

// JobSubscriber receives background job events.
type JobSubscriber interface {
	OnJob(context.Context, JobEvent)
}

// JobPublisher owns the job event subscribers.
type JobPublisher struct {
	events Dispatcher[JobEvent]
}

// NewJobPublisher creates a publisher with no subscribers.
func NewJobPublisher() *JobPublisher {
	return &JobPublisher{}
}

// Subscribe registers a subscriber and returns an idempotent function that
// removes it.
func (p *JobPublisher) Subscribe(subscriber JobSubscriber) (unsubscribe func()) {
	return p.events.Subscribe(func(ctx context.Context, event JobEvent) {
		subscriber.OnJob(ctx, event)
	})
}

// PublishJobStarted reports that a job has started.
func (p *JobPublisher) PublishJobStarted(ctx context.Context, jobID string) {
	p.events.Publish(ctx, JobEvent{State: JobStarted, JobID: jobID})
}
```

Every function and type in this package needs a doc comment, and every type
comes before the first function in its file; the architecture check enforces
both. Build one publisher per stream in the wiring and pass it to its
producers and subscribers.

## Using a Bus

```go
bus := coreevents.NewBus(ctx, coreevents.BusConfig[coreevents.JobEvent]{
	Capacity: 64,
	OnDrop: func(event coreevents.JobEvent) {
		log.Printf("jobs: queue full; dropping %s", event.JobID)
	},
	OnPanic: func(subscriberID uint64, event coreevents.JobEvent, failure any) {
		log.Printf("jobs: subscriber %d panicked on %s: %v", subscriberID, event.JobID, failure)
	},
})
defer bus.Close()

unsubscribe := bus.Subscribe(func(ctx context.Context, event coreevents.JobEvent) {
	// Runs on the bus worker. Return when ctx is canceled.
})
defer unsubscribe()

bus.Publish(ctx, coreevents.JobEvent{State: coreevents.JobStarted, JobID: "42"})
```

- **Capacity** bounds how many accepted events may wait. Size it for bursts;
  when it is full, new events are dropped and passed to `OnDrop`.
- **Clone** copies an event for the publisher and for each subscriber. Set it
  when an event carries slices, maps, or pointers a subscriber could change.
- **OnDrop** and **OnPanic** are where you log. Without them, drops and
  recovered panics are silent.
- **Close** stops accepting events, cancels the context subscribers receive,
  and waits for the worker. Subscribers must honor that context, and must not
  call `Close` from inside a callback.

## Application events

Remote's application lifecycle reaches installed applications in four steps:

1. The applications service reports catalog changes (added, updated, deleted)
   and installed-copy transitions (installed, uninstalled, started, stopped)
   to the `ApplicationPublisher`.
2. The `ApplicationEventBridge` subscribes to both streams and turns each
   event into a public `remote.applications` version-1 event.
3. It publishes those to the `ApplicationBus`, where applications also publish
   their own manifest-declared events.
4. The applications service routes bus events to the application backends
   whose manifests subscribe to them.

To react to application lifecycle inside Remote, subscribe to the
`ApplicationPublisher` with `SubscribeCatalog` or `SubscribeInstances`; you get
typed events. Remote code may also subscribe to the `ApplicationBus` directly to
see every public event, including the ones applications publish. That callback
runs on the bus worker, so keep it quick and move slow work behind a worker of
your own.

Remote code does not publish to the `ApplicationBus` itself. It publishes typed
events, and a bridge like `ApplicationEventBridge` gives them their one public
shape. The application bus holds up to 256 waiting events and drops new ones
when full. The [application events guide](../../../../docs/dev/installable-applications/05-agents-and-events.md#events)
covers manifests, routing, and delivery to application backends.

## Testing

Publishers are plain values, so a test builds one, subscribes a fake, and
publishes:

```go
// updateRecorder keeps every update event it receives.
type updateRecorder struct {
	events []coreevents.UpdateEvent
}

// OnUpdate keeps event.
func (r *updateRecorder) OnUpdate(_ context.Context, event coreevents.UpdateEvent) {
	r.events = append(r.events, event)
}

func TestUpdateStartedReachesSubscribers(t *testing.T) {
	publisher := coreevents.NewUpdatePublisher()
	recorder := &updateRecorder{}
	publisher.Subscribe(recorder)

	publisher.PublishUpdateStarted(context.Background(), "v1.2.3", "app", "admin@example.com")
	if len(recorder.events) != 1 || recorder.events[0].State != coreevents.UpdateStarted {
		t.Fatalf("events = %+v, want one started event", recorder.events)
	}
}
```

A `Bus` delivers on another goroutine, so wait on a channel the subscriber
sends to, with a timeout, rather than sleeping. Run event tests with the race
detector:

```sh
go test -race ./internal/core/events/
```

The [lifecycle events guide](../../../../docs/dev/01-architecture.md#lifecycle-events) goes
further into ownership, delivery guarantees, and adding new event families.
