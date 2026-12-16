package tests

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// svcEventSource is a process event stream a test publishes into directly.
type svcEventSource struct {
	mu           sync.Mutex
	subscriber   func(context.Context, api.Event)
	unsubscribed chan struct{}
	once         sync.Once
}

func svcNewEventSource() *svcEventSource {
	return &svcEventSource{unsubscribed: make(chan struct{})}
}

func (s *svcEventSource) Subscribe(subscriber func(context.Context, api.Event)) func() {
	s.mu.Lock()
	s.subscriber = subscriber
	s.mu.Unlock()
	return func() {
		s.once.Do(func() { close(s.unsubscribed) })
		s.mu.Lock()
		s.subscriber = nil
		s.mu.Unlock()
	}
}

func (s *svcEventSource) publish(event api.Event) {
	s.mu.Lock()
	subscriber := s.subscriber
	s.mu.Unlock()
	if subscriber != nil {
		subscriber(context.Background(), event)
	}
}

type svcRoutedNotification struct {
	instance  api.Instance
	event     api.Event
	deadline  bool
	remaining time.Duration
}

// svcRoutingHost records every delivery, failing or holding the ones a test
// asks it to.
type svcRoutingHost struct {
	mu            sync.Mutex
	notifications []svcRoutedNotification
	notified      chan svcRoutedNotification
	errors        map[string]error
	blocks        map[string]<-chan struct{}
	ensureCalls   int
}

func svcNewRoutingHost() *svcRoutingHost {
	return &svcRoutingHost{notified: make(chan svcRoutedNotification, 32)}
}

func (h *svcRoutingHost) Ensure(_ context.Context, instance api.Instance) (api.Descriptor, error) {
	h.mu.Lock()
	h.ensureCalls++
	h.mu.Unlock()
	return api.Descriptor{Name: instance.ApplicationName, APIVersion: api.APIVersion}, nil
}

func (*svcRoutingHost) Call(context.Context, api.Instance, api.Request) (api.Response, error) {
	return api.Response{}, nil
}

func (h *svcRoutingHost) Notify(ctx context.Context, instance api.Instance, event api.Event) error {
	deadlineAt, deadline := ctx.Deadline()
	event.Payload = append([]byte(nil), event.Payload...)
	notification := svcRoutedNotification{
		instance: instance,
		event:    event,
		deadline: deadline,
	}
	if deadline {
		notification.remaining = time.Until(deadlineAt)
	}
	h.mu.Lock()
	h.notifications = append(h.notifications, notification)
	h.mu.Unlock()
	h.notified <- notification
	if block := h.blocks[instance.ID]; block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return h.errors[instance.ID]
}

func (*svcRoutingHost) Stop(context.Context, string) error   { return nil }
func (*svcRoutingHost) Remove(context.Context, string) error { return nil }
func (*svcRoutingHost) InvalidateApplication(string)         {}

func (h *svcRoutingHost) ensureCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ensureCalls
}

func TestEventRouterMatchesExactSubscriptionsAndSkipsStoppedInstances(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	registry := svcMapRegistry{
		"matching": svcSubscriberApplication(
			"matching", "remote.applications", "installed"),
		"wrong-event": svcSubscriberApplication(
			"wrong-event", "remote.applications", "stopped"),
		"wrong-publisher": svcSubscriberApplication(
			"wrong-publisher", "applications.other.events", "installed"),
		"stopped": svcSubscriberApplication(
			"stopped", "remote.applications", "installed"),
	}
	store := &svcFakeStore{global: []applications.Instance{
		svcRunningApplicationInstance("match-1", "matching"),
		svcRunningApplicationInstance("wrong-event-1", "wrong-event"),
		svcRunningApplicationInstance("wrong-publisher-1", "wrong-publisher"),
		{ID: "stopped-1", ApplicationID: "stopped", Scope: applications.ScopeGlobal, Status: applications.StatusStopped},
	}}
	svcNewEventRoutingService(ctx, registry, store, host, source)

	payload := []byte(`{"applicationId":"demo"}`)
	source.publish(api.Event{
		Source:  api.EventSource{ApplicationID: "remote", Publisher: "remote.applications"},
		Name:    "installed",
		Version: 1,
		Payload: payload,
	})
	payload[0] = '['

	notification := svcAwaitNotification(t, host.notified)
	if notification.instance.ID != "match-1" {
		t.Fatalf("notified instance = %q, want match-1", notification.instance.ID)
	}
	if string(notification.event.Payload) != `{"applicationId":"demo"}` {
		t.Fatalf("payload = %s, want an enqueue-time copy", notification.event.Payload)
	}
	if !notification.deadline {
		t.Fatal("backend notification has no application timeout")
	}
	svcAssertNoNotification(t, host.notified)
	if host.ensureCount() != 0 {
		t.Fatalf("router called Ensure %d times; Notify owns lazy startup", host.ensureCount())
	}
}

func TestEventRouterNameSubscriptionsDeliverEveryEventVersion(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	registry := svcMapRegistry{
		"consumer": svcSubscriberApplication(
			"consumer",
			api.RemoteApplicationsPublisher,
			api.RemoteApplicationInstalled,
		),
	}
	store := &svcFakeStore{global: []applications.Instance{
		svcRunningApplicationInstance("consumer-1", "consumer"),
	}}
	svcNewEventRoutingService(ctx, registry, store, host, source)

	source.publish(api.Event{
		Source: api.EventSource{
			ApplicationID: "remote",
			Publisher:     api.RemoteApplicationsPublisher,
		},
		Name:    api.RemoteApplicationInstalled,
		Version: 2,
	})

	notification := svcAwaitNotification(t, host.notified)
	if notification.event.Version != 2 {
		t.Fatalf("delivered version = %d, want 2", notification.event.Version)
	}
}

func TestEventRouterDeliversRecipientsInInstanceIDOrder(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	application := svcSubscriberApplication("consumer", "remote.applications", "installed")
	store := &svcFakeStore{global: []applications.Instance{
		svcRunningApplicationInstance("z-copy", "consumer"),
		svcRunningApplicationInstance("a-copy", "consumer"),
		svcRunningApplicationInstance("m-copy", "consumer"),
	}}
	svcNewEventRoutingService(
		ctx, svcMapRegistry{"consumer": application}, store, host, source)

	source.publish(api.Event{
		Source: api.EventSource{
			ApplicationID: "remote", Publisher: "remote.applications",
		},
		Name: "installed", Version: 1,
	})

	got := make([]string, 0, 3)
	for range 3 {
		got = append(got, svcAwaitNotification(t, host.notified).instance.ID)
	}
	if want := []string{"a-copy", "m-copy", "z-copy"}; !slices.Equal(got, want) {
		t.Fatalf("delivery order = %v, want %v", got, want)
	}
}

func TestEventRouterKeepsProjectEventsInsideTheirProject(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	application := svcSubscriberApplication(
		"consumer", "applications.producer.activity", "changed")
	store := &svcFakeStore{
		global: []applications.Instance{svcRunningApplicationInstance("global", "consumer")},
		byProject: map[string][]applications.Instance{
			"project-a": {svcRunningProjectApplicationInstance("project-a-copy", "consumer", "project-a")},
			"project-b": {svcRunningProjectApplicationInstance("project-b-copy", "consumer", "project-b")},
		},
	}
	svcNewEventRoutingService(
		ctx, svcMapRegistry{"consumer": application}, store, host, source)

	source.publish(api.Event{
		Source: api.EventSource{
			ApplicationID: "producer",
			InstanceID:    "producer-a",
			Scope:         applications.ScopeProject,
			ProjectID:     "project-a",
			Publisher:     "applications.producer.activity",
		},
		Name: "changed", Version: 1,
	})
	if got := svcAwaitNotification(t, host.notified).instance.ID; got != "project-a-copy" {
		t.Fatalf("project event reached %q, want project-a-copy", got)
	}
	svcAssertNoNotification(t, host.notified)

	// A global source applies server-wide, including matching project installs.
	source.publish(api.Event{
		Source: api.EventSource{
			ApplicationID: "producer",
			InstanceID:    "producer-global",
			Scope:         applications.ScopeGlobal,
			Publisher:     "applications.producer.activity",
		},
		Name: "changed", Version: 1,
	})
	got := map[string]bool{}
	for range 3 {
		got[svcAwaitNotification(t, host.notified).instance.ID] = true
	}
	for _, id := range []string{"global", "project-a-copy", "project-b-copy"} {
		if !got[id] {
			t.Errorf("global event did not reach %s; reached %v", id, got)
		}
	}
}

func TestEventRouterRejectsInconsistentOriginScope(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	application := svcSubscriberApplication("consumer", "remote.applications", "installed")
	store := &svcFakeStore{global: []applications.Instance{
		svcRunningApplicationInstance("global", "consumer"),
	}}
	svcNewEventRoutingService(
		ctx, svcMapRegistry{"consumer": application}, store, host, source)

	for _, origin := range []api.EventSource{
		{ApplicationID: "remote", ProjectID: "project-a", Publisher: "remote.applications"},
		{ApplicationID: "remote", Scope: applications.ScopeGlobal, ProjectID: "project-a", Publisher: "remote.applications"},
		{ApplicationID: "remote", Scope: applications.ScopeProject, Publisher: "remote.applications"},
		{ApplicationID: "remote", Scope: "unknown", Publisher: "remote.applications"},
	} {
		source.publish(api.Event{Source: origin, Name: "installed", Version: 1})
	}
	svcAssertNoNotification(t, host.notified)
}

func TestEventRouterIsolatesBackendFailuresAndTimeouts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	host.errors = map[string]error{"failing": errors.New("subscriber failed")}
	host.blocks = map[string]<-chan struct{}{"timed-out": make(chan struct{})}
	registry := svcMapRegistry{
		"fails": svcSubscriberApplication("fails", "remote.applications", "started"),
		"times-out": svcSubscriberApplicationWithTimeout(
			"times-out", "remote.applications", "started", 10),
		"healthy": svcSubscriberApplication("healthy", "remote.applications", "started"),
	}
	store := &svcFakeStore{global: []applications.Instance{
		svcRunningApplicationInstance("failing", "fails"),
		svcRunningApplicationInstance("timed-out", "times-out"),
		svcRunningApplicationInstance("z-healthy", "healthy"),
	}}
	svcNewEventRoutingService(ctx, registry, store, host, source)

	published := make(chan struct{})
	go func() {
		source.publish(api.Event{
			Source: api.EventSource{ApplicationID: "remote", Publisher: "remote.applications"},
			Name:   "started", Version: 1,
		})
		close(published)
	}()
	select {
	case <-published:
	case <-time.After(time.Second):
		t.Fatal("event publication waited on a backend subscriber")
	}

	got := make([]string, 0, 3)
	for range 3 {
		got = append(got, svcAwaitNotification(t, host.notified).instance.ID)
	}
	if want := []string{"failing", "timed-out", "z-healthy"}; !slices.Equal(got, want) {
		t.Fatalf("delivery order = %v, want %v", got, want)
	}
}

func TestEventRouterCapsDeliveryBelowLongBackendTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	application := svcSubscriberApplicationWithTimeout(
		"consumer",
		"remote.applications",
		"started",
		applications.MaxBackendTimeoutMS,
	)
	store := &svcFakeStore{global: []applications.Instance{
		svcRunningApplicationInstance("consumer-1", "consumer"),
	}}
	svcNewEventRoutingService(
		ctx,
		svcMapRegistry{"consumer": application},
		store,
		host,
		source,
	)

	source.publish(api.Event{
		Source: api.EventSource{
			ApplicationID: "remote",
			Publisher:     "remote.applications",
		},
		Name: "started", Version: 1,
	})
	notification := svcAwaitNotification(t, host.notified)
	maximum := time.Duration(applications.MaxEventDeliveryTimeoutMS) * time.Millisecond
	if notification.remaining > maximum || notification.remaining < maximum-time.Second {
		t.Fatalf(
			"delivery deadline remaining = %v, want approximately %v",
			notification.remaining,
			maximum,
		)
	}
}

func TestEventRouterPassesCompleteManifestDetailsToLazyNotify(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	application := svcSubscriberApplication("consumer", "remote.applications", "deleted")
	application.Publishers = []api.PublisherDeclaration{{
		Name: "audit",
		Events: []api.EventDeclaration{{
			Name: "recorded", Version: 1,
		}},
	}}
	store := &svcFakeStore{global: []applications.Instance{svcRunningApplicationInstance("consumer-1", "consumer")}}
	svcNewEventRoutingService(
		ctx, svcMapRegistry{"consumer": application}, store, host, source)

	source.publish(api.Event{
		Source: api.EventSource{ApplicationID: "remote", Publisher: "remote.applications"},
		Name:   "deleted", Version: 1,
	})
	notification := svcAwaitNotification(t, host.notified)
	if host.ensureCount() != 0 {
		t.Fatal("the service eagerly ensured a backend instead of using Notify")
	}
	if len(notification.instance.Publishers) != 1 ||
		notification.instance.Publishers[0].Name != "audit" {
		t.Fatalf("publishers = %+v", notification.instance.Publishers)
	}
	if len(notification.instance.Subscriptions) != 1 ||
		notification.instance.Subscriptions[0].Publisher != "remote.applications" {
		t.Fatalf("subscriptions = %+v", notification.instance.Subscriptions)
	}
}

// The router's queue holds applications.EventQueueCapacity events behind the
// one being delivered. With delivery held open and the queue full, the next
// publication returns at once and its event is dropped; the queued ones are
// still delivered, in order, once delivery resumes.
func TestEventRouterUsesABoundedNonblockingQueue(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	host.notified = make(chan svcRoutedNotification, applications.EventQueueCapacity+8)
	release := make(chan struct{})
	host.blocks = map[string]<-chan struct{}{"consumer-1": release}
	application := svcSubscriberApplication("consumer", "remote.applications", "started")
	store := &svcFakeStore{global: []applications.Instance{svcRunningApplicationInstance("consumer-1", "consumer")}}
	svcNewEventRoutingService(ctx, svcMapRegistry{"consumer": application}, store, host, source)

	event := func(index int) api.Event {
		return api.Event{
			Source:  api.EventSource{ApplicationID: "remote", Publisher: "remote.applications"},
			Name:    "started",
			Version: 1,
			Payload: []byte(strconv.Itoa(index)),
		}
	}
	source.publish(event(-1))
	if got := string(svcAwaitNotification(t, host.notified).event.Payload); got != "-1" {
		t.Fatalf("first delivery = %s", got)
	}

	// A full queue drops the next event synchronously instead of waiting for a
	// worker or subscriber to make space.
	published := make(chan struct{})
	go func() {
		for index := 0; index <= applications.EventQueueCapacity; index++ {
			source.publish(event(index))
		}
		close(published)
	}()
	svcAwaitSignal(t, published, "publication into a full queue to return")

	close(release)
	for index := 0; index < applications.EventQueueCapacity; index++ {
		if got := string(svcAwaitNotification(t, host.notified).event.Payload); got != strconv.Itoa(index) {
			t.Fatalf("delivery %d carried event %s", index, got)
		}
	}
	svcAssertNoNotification(t, host.notified)
}

func TestEventRouterUnsubscribesWhenItsContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	source := svcNewEventSource()
	svcNewEventRoutingService(
		ctx,
		svcMapRegistry{},
		&svcFakeStore{},
		svcNewRoutingHost(),
		source,
	)
	cancel()
	select {
	case <-source.unsubscribed:
	case <-time.After(time.Second):
		t.Fatal("event source was not unsubscribed on cancellation")
	}
}

func TestEventRouterCloseWaitsForActiveDeliveryAndUnsubscribe(t *testing.T) {
	ctx := context.Background()
	source := svcNewEventSource()
	host := svcNewRoutingHost()
	host.blocks = map[string]<-chan struct{}{"consumer-1": make(chan struct{})}
	application := svcSubscriberApplication("consumer", "remote.applications", "started")
	store := &svcFakeStore{global: []applications.Instance{
		svcRunningApplicationInstance("consumer-1", "consumer"),
	}}
	s := svcNewEventRoutingService(
		ctx,
		svcMapRegistry{"consumer": application},
		store,
		host,
		source,
	)

	source.publish(api.Event{
		Source: api.EventSource{
			ApplicationID: "remote", Publisher: "remote.applications",
		},
		Name: "started", Version: 1,
	})
	svcAwaitNotification(t, host.notified)

	closed := make(chan struct{})
	go func() {
		s.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("service close did not cancel and join active event delivery")
	}
	select {
	case <-source.unsubscribed:
	case <-time.After(time.Second):
		t.Fatal("service close returned before the event router unsubscribed")
	}

	// Close remains safe after the worker is already gone.
	s.Close()
}

func svcNewEventRoutingService(
	ctx context.Context,
	registry service.Registry,
	store service.Store,
	host service.BackendHost,
	source service.EventSource,
) *service.Service {
	return service.New(
		registry,
		store,
		nil,
		nil,
		nil,
		service.WithBackendHost(host),
		service.WithEventSource(ctx, source),
	)
}

func svcSubscriberApplication(id, publisher, event string) service.Application {
	return svcSubscriberApplicationWithTimeout(id, publisher, event, applications.DefaultBackendTimeoutMS)
}

func svcSubscriberApplicationWithTimeout(id, publisher, event string, timeoutMS int) service.Application {
	return service.Application{
		ID:      id,
		Name:    id,
		Version: "1",
		Scopes:  []applications.Scope{applications.ScopeGlobal, applications.ScopeProject},
		Backend: &service.ApplicationBackend{TimeoutMS: timeoutMS},
		Subscriptions: []api.Subscription{{
			Publisher: publisher,
			Events:    []string{event},
		}},
	}
}

func svcRunningApplicationInstance(id, applicationID string) applications.Instance {
	return applications.Instance{
		ID: id, ApplicationID: applicationID, Scope: applications.ScopeGlobal, Status: applications.StatusRunning,
	}
}

func svcRunningProjectApplicationInstance(id, applicationID, projectID string) applications.Instance {
	return applications.Instance{
		ID: id, ApplicationID: applicationID, Scope: applications.ScopeProject,
		ProjectID: projectID, Status: applications.StatusRunning,
	}
}

func svcAwaitNotification(t *testing.T, notifications <-chan svcRoutedNotification) svcRoutedNotification {
	t.Helper()
	select {
	case notification := <-notifications:
		return notification
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for event delivery")
		return svcRoutedNotification{}
	}
}

func svcAssertNoNotification(t *testing.T, notifications <-chan svcRoutedNotification) {
	t.Helper()
	select {
	case notification := <-notifications:
		t.Fatalf("unexpected event delivery to %s", notification.instance.ID)
	case <-time.After(50 * time.Millisecond):
	}
}

func (*svcRoutingHost) RemoveApplicationCache(string) error { return nil }
