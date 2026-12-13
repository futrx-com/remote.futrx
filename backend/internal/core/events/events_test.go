package events_test

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/core/events"
)

// note is the event the tests publish.
type note struct {
	Name string
	Data []byte
}

type busContextKey struct{}

func TestDispatcherDeliversInSubscriptionOrder(t *testing.T) {
	var dispatcher events.Dispatcher[note] // the zero value is ready to use
	var got []string
	dispatcher.Subscribe(func(_ context.Context, n note) { got = append(got, "one:"+n.Name) })
	dispatcher.Subscribe(func(_ context.Context, n note) { got = append(got, "two:"+n.Name) })

	dispatcher.Publish(context.Background(), note{Name: "a"})
	dispatcher.Publish(context.Background(), note{Name: "b"})
	if want := []string{"one:a", "two:a", "one:b", "two:b"}; !slices.Equal(got, want) {
		t.Fatalf("deliveries = %v, want %v", got, want)
	}
}

func TestDispatcherUnsubscribeIsIdempotent(t *testing.T) {
	var dispatcher events.Dispatcher[note]
	var first, second int
	unsubscribe := dispatcher.Subscribe(func(context.Context, note) { first++ })
	dispatcher.Subscribe(func(context.Context, note) { second++ })

	unsubscribe()
	unsubscribe()
	dispatcher.Publish(context.Background(), note{})
	if first != 0 || second != 1 {
		t.Fatalf("first = %d, second = %d; want 0 and 1", first, second)
	}
}

func TestDispatcherSubscribersMayChangeSubscriptionsWhileNotified(t *testing.T) {
	var dispatcher events.Dispatcher[note]
	var late int
	var unsubscribeSelf func()
	unsubscribeSelf = dispatcher.Subscribe(func(context.Context, note) {
		unsubscribeSelf()
		dispatcher.Subscribe(func(context.Context, note) { late++ })
	})

	dispatcher.Publish(context.Background(), note{}) // the late subscriber is not in this snapshot
	dispatcher.Publish(context.Background(), note{})
	if late != 1 {
		t.Fatalf("late subscriber ran %d times, want 1", late)
	}
}

func TestDispatcherAllowsConcurrentPublishAndSubscribe(t *testing.T) {
	var dispatcher events.Dispatcher[note]
	var mu sync.Mutex
	count := 0
	dispatcher.Subscribe(func(context.Context, note) {
		mu.Lock()
		count++
		mu.Unlock()
	})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() { defer wg.Done(); dispatcher.Publish(context.Background(), note{}) }()
		go func() { defer wg.Done(); dispatcher.Subscribe(func(context.Context, note) {})() }()
	}
	wg.Wait()
	if count != 8 {
		t.Fatalf("deliveries = %d, want 8", count)
	}
}

func TestBusQueuesWithoutWaitingAndDeliversInOrder(t *testing.T) {
	parent := context.WithValue(context.Background(), busContextKey{}, "bus")
	bus := events.NewBus(parent, events.BusConfig[note]{Capacity: 4})
	t.Cleanup(bus.Close)
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	order := make(chan string, 4)
	bus.Subscribe(func(ctx context.Context, n note) {
		if got := ctx.Value(busContextKey{}); got != "bus" {
			t.Errorf("subscriber context value = %v, want the bus's context", got)
		}
		if n.Name == "first" {
			close(firstEntered)
			<-releaseFirst
		}
		order <- "one:" + n.Name
	})
	bus.Subscribe(func(_ context.Context, n note) { order <- "two:" + n.Name })

	bus.Publish(context.Background(), note{Name: "first"})
	await(t, firstEntered, "first subscriber")
	published := make(chan struct{})
	go func() {
		bus.Publish(context.Background(), note{Name: "second"})
		close(published)
	}()
	await(t, published, "publish while a subscriber is busy")
	close(releaseFirst)

	var got []string
	for range 4 {
		got = append(got, receive(t, order, "delivery"))
	}
	if want := []string{"one:first", "two:first", "one:second", "two:second"}; !slices.Equal(got, want) {
		t.Fatalf("deliveries = %v, want %v", got, want)
	}
}

func TestBusClonesForThePublisherAndEachSubscriber(t *testing.T) {
	bus := events.NewBus(context.Background(), events.BusConfig[note]{
		Capacity: 4,
		Clone: func(n note) note {
			n.Data = append([]byte(nil), n.Data...)
			return n
		},
	})
	t.Cleanup(bus.Close)
	original := []byte("original")
	second := make(chan string, 1)
	bus.Subscribe(func(_ context.Context, n note) { n.Data[0] = '!' })
	bus.Subscribe(func(_ context.Context, n note) { second <- string(n.Data) })

	bus.Publish(context.Background(), note{Data: original})
	if got := receive(t, second, "second subscriber"); got != "original" {
		t.Fatalf("second subscriber saw %q, want the first subscriber's change kept to itself", got)
	}
	if string(original) != "original" {
		t.Fatalf("publisher's data changed to %q", original)
	}
}

func TestBusDropsNewEventsWhenFullAndReportsThem(t *testing.T) {
	dropped := make(chan string, 4)
	bus := events.NewBus(context.Background(), events.BusConfig[note]{
		Capacity: 2,
		OnDrop:   func(n note) { dropped <- n.Name },
	})
	t.Cleanup(bus.Close)
	entered := make(chan struct{})
	release := make(chan struct{})
	received := make(chan string, 4)
	bus.Subscribe(func(_ context.Context, n note) {
		if n.Name == "active" {
			close(entered)
			<-release
		}
		received <- n.Name
	})

	bus.Publish(context.Background(), note{Name: "active"})
	await(t, entered, "active subscriber")
	bus.Publish(context.Background(), note{Name: "queued-one"})
	bus.Publish(context.Background(), note{Name: "queued-two"})
	bus.Publish(context.Background(), note{Name: "dropped"})
	if got := receive(t, dropped, "drop report"); got != "dropped" {
		t.Fatalf("dropped = %q, want the newest event", got)
	}
	close(release)
	var got []string
	for range 3 {
		got = append(got, receive(t, received, "accepted event"))
	}
	if want := []string{"active", "queued-one", "queued-two"}; !slices.Equal(got, want) {
		t.Fatalf("accepted = %v, want %v", got, want)
	}
}

func TestBusRecoversPanicsAndReportsThem(t *testing.T) {
	type report struct {
		id   uint64
		name string
	}
	panics := make(chan report, 2)
	bus := events.NewBus(context.Background(), events.BusConfig[note]{
		Capacity: 4,
		OnPanic:  func(id uint64, n note, _ any) { panics <- report{id, n.Name} },
	})
	t.Cleanup(bus.Close)
	received := make(chan string, 2)
	bus.Subscribe(func(context.Context, note) { panic("broken subscriber") })
	bus.Subscribe(func(_ context.Context, n note) { received <- n.Name })

	bus.Publish(context.Background(), note{Name: "first"})
	bus.Publish(context.Background(), note{Name: "second"})
	for _, want := range []string{"first", "second"} {
		if got := receive(t, received, "subscriber after the panic"); got != want {
			t.Fatalf("delivered %q, want %q", got, want)
		}
		if got := receive(t, panics, "panic report"); got != (report{0, want}) {
			t.Fatalf("panic report = %+v, want subscriber 0 on %q", got, want)
		}
	}
}

func TestBusIgnoresEventsWithoutSubscribersOrAfterClose(t *testing.T) {
	dropped := make(chan string, 1)
	// A nil context means context.Background.
	bus := events.NewBus(nil, events.BusConfig[note]{Capacity: 1, OnDrop: func(n note) { dropped <- n.Name }})
	bus.Publish(context.Background(), note{Name: "nobody listening"})
	bus.Publish(context.Background(), note{Name: "still nobody"})
	select {
	case name := <-dropped:
		t.Fatalf("%q was reported dropped; events without subscribers are ignored", name)
	case <-time.After(50 * time.Millisecond):
	}

	started := make(chan struct{})
	exited := make(chan struct{})
	bus.Subscribe(func(ctx context.Context, _ note) {
		close(started)
		<-ctx.Done()
		close(exited)
	})
	bus.Publish(context.Background(), note{Name: "active"})
	await(t, started, "active subscriber")
	closed := make(chan struct{})
	go func() {
		bus.Close()
		close(closed)
	}()
	await(t, exited, "subscriber sees the bus close")
	await(t, closed, "Close returns")
	bus.Close()
	bus.Publish(context.Background(), note{Name: "after close"})
}

// await fails the test unless signal closes within two seconds.
func await(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// receive returns the next value from values, failing the test after two
// seconds.
func receive[T any](t *testing.T, values <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

// Closing the bus while it delivers an event stops the delivery: subscribers
// after the one that was running do not get it.
func TestBusCloseStopsADeliveryPartWay(t *testing.T) {
	bus := events.NewBus(context.Background(), events.BusConfig[note]{Capacity: 1})
	started := make(chan struct{})
	later := make(chan string, 1)
	bus.Subscribe(func(ctx context.Context, _ note) {
		close(started)
		<-ctx.Done()
	})
	bus.Subscribe(func(_ context.Context, n note) { later <- n.Name })

	bus.Publish(context.Background(), note{Name: "interrupted"})
	await(t, started, "first subscriber")
	bus.Close()
	select {
	case name := <-later:
		t.Fatalf("second subscriber got %q after the bus closed", name)
	case <-time.After(50 * time.Millisecond):
	}
}

// A bus with no hooks still recovers a panicking subscriber and still drops
// an event that does not fit; it just reports neither.
func TestBusWithoutHooksStillRecoversAndDrops(t *testing.T) {
	bus := events.NewBus(context.Background(), events.BusConfig[note]{Capacity: 1})
	t.Cleanup(bus.Close)
	entered := make(chan struct{})
	release := make(chan struct{})
	handled := make(chan string, 4)
	bus.Subscribe(func(_ context.Context, n note) {
		// Deferred, so a panicking delivery is reported as handled too.
		defer func() { handled <- n.Name }()
		switch n.Name {
		case "panic":
			panic("broken subscriber")
		case "block":
			close(entered)
			<-release
		}
	})

	bus.Publish(context.Background(), note{Name: "panic"})
	if got := receive(t, handled, "the panicking delivery"); got != "panic" {
		t.Fatalf("handled %q, want panic", got)
	}
	bus.Publish(context.Background(), note{Name: "block"})
	await(t, entered, "blocking subscriber after the panic")
	bus.Publish(context.Background(), note{Name: "queued"})
	bus.Publish(context.Background(), note{Name: "dropped"})
	close(release)
	for _, want := range []string{"block", "queued"} {
		if got := receive(t, handled, "delivery"); got != want {
			t.Fatalf("handled %q, want %q", got, want)
		}
	}
	select {
	case name := <-handled:
		t.Fatalf("%q was delivered; it should have been dropped", name)
	case <-time.After(50 * time.Millisecond):
	}
}
