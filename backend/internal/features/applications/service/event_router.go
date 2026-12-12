package service

import (
	"context"
	"log"
	"sort"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	applicationapi "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// applicationEventRouter separates event publication from backend delivery.
// The process event bus worker invokes enqueue inline, so this second bounded
// queue keeps backend startup and handlers from delaying that shared worker.
type applicationEventRouter struct {
	inventory *inventory
	host      BackendHost
	ctx       context.Context
	cancel    context.CancelFunc
	done      chan struct{}
	close     sync.Once
	queue     chan applicationapi.Event
}

// startEventRouter subscribes to source and starts routing its events to
// subscribed backends on host until ctx ends. It returns nil without a source.
func startEventRouter(ctx context.Context, source EventSource, inv *inventory, host BackendHost) *applicationEventRouter {
	if source == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	router := &applicationEventRouter{
		inventory: inv,
		host:      host,
		ctx:       ctx,
		cancel:    cancel,
		done:      make(chan struct{}),
		queue:     make(chan applicationapi.Event, applications.EventQueueCapacity),
	}
	unsubscribe := source.Subscribe(router.enqueue)
	go router.run(unsubscribe)
	return router
}

// Close stops routing and waits until the subscription and worker are gone.
// It is safe to call more than once.
func (r *applicationEventRouter) Close() {
	r.close.Do(r.cancel)
	<-r.done
}

// enqueue queues an event for routing, dropping it when the queue is full.
func (r *applicationEventRouter) enqueue(_ context.Context, event applicationapi.Event) {
	event = cloneRoutedEvent(event)
	select {
	case <-r.ctx.Done():
		return
	default:
	}
	select {
	case r.queue <- event:
	default:
		log.Printf(
			"applications: event queue full; dropping %s event %s",
			event.Source.Publisher,
			event.Name,
		)
	}
}

// run routes queued events until the router is closed.
func (r *applicationEventRouter) run(unsubscribe func()) {
	defer close(r.done)
	if unsubscribe != nil {
		defer unsubscribe()
	}
	for {
		select {
		case <-r.ctx.Done():
			return
		case event := <-r.queue:
			r.route(event)
		}
	}
}

// route delivers an event to every running instance subscribed to it.
func (r *applicationEventRouter) route(event applicationapi.Event) {
	if r.host == nil || !validEventOrigin(event.Source) {
		return
	}
	instances, err := r.inventory.store.ListAll(r.ctx)
	if err != nil {
		log.Printf(
			"applications: list event subscribers for %s event %s: %v",
			event.Source.Publisher,
			event.Name,
			err,
		)
		return
	}
	sort.Slice(instances, func(left, right int) bool {
		return instances[left].ID < instances[right].ID
	})
	for _, candidate := range instances {
		if r.ctx.Err() != nil {
			return
		}
		r.routeToInstance(event, candidate.ID)
	}
}

// routeToInstance reloads all eligibility under the same lock held through
// Notify. A ListAll result is only a candidate snapshot: Stop, Uninstall, or an
// upgrade may otherwise change the record and tear down its process before a
// stale routing decision lazily starts it again.
func (r *applicationEventRouter) routeToInstance(event applicationapi.Event, instanceID string) {
	unlock := r.inventory.locks.rlock(instanceID)
	defer unlock()

	if r.ctx.Err() != nil {
		return
	}
	instance, application, err := r.inventory.load(r.ctx, instanceID)
	if err != nil || instance.Status != applications.StatusRunning ||
		!eventVisibleToInstance(event.Source, instance) ||
		application.Backend == nil || !applicationSubscribes(application, event) {
		return
	}

	ctx, cancel := eventDeliveryDeadline(r.ctx, *application.Backend)
	err = r.host.Notify(
		ctx,
		backendInstanceDetails(application, instance),
		cloneRoutedEvent(event),
	)
	cancel()
	if err != nil {
		log.Printf(
			"applications: deliver %s event %s to instance %s: %v",
			event.Source.Publisher,
			event.Name,
			instance.ID,
			err,
		)
	}
}

// eventDeliveryDeadline keeps one slow subscriber from monopolizing the
// router's single ordered worker for the full duration of an unusually long
// browser-call timeout.
func eventDeliveryDeadline(
	ctx context.Context,
	backend ApplicationBackend,
) (context.Context, context.CancelFunc) {
	timeout := backend.Timeout()
	if timeout > applications.MaxEventDeliveryTimeoutMS {
		timeout = applications.MaxEventDeliveryTimeoutMS
	}
	return context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
}

// applicationSubscribes reports whether application subscribed to event.
func applicationSubscribes(application Application, event applicationapi.Event) bool {
	for _, subscription := range application.Subscriptions {
		if subscription.Publisher != event.Source.Publisher {
			continue
		}
		for _, name := range subscription.Events {
			if name == event.Name {
				return true
			}
		}
		return false
	}
	return false
}

// validEventOrigin reports whether an event's scope and project agree.
func validEventOrigin(source applicationapi.EventSource) bool {
	switch source.Scope {
	case "", string(applications.ScopeGlobal):
		return source.ProjectID == ""
	case string(applications.ScopeProject):
		return source.ProjectID != ""
	default:
		return false
	}
}

// eventVisibleToInstance reports whether instance may see an event: a
// project event only reaches copies in that project.
func eventVisibleToInstance(source applicationapi.EventSource, instance applications.Instance) bool {
	if source.Scope != string(applications.ScopeProject) {
		return true
	}
	return instance.Scope == applications.ScopeProject && instance.ProjectID == source.ProjectID
}

// cloneRoutedEvent copies an event's payload so no recipient shares it.
func cloneRoutedEvent(event applicationapi.Event) applicationapi.Event {
	event.Payload = append(event.Payload[:0:0], event.Payload...)
	return event
}
