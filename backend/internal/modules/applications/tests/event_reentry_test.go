package tests

import (
	"context"
	"sync"
	"testing"

	coreevents "github.com/futrx-com/remote.futrx.com/internal/core/events"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// svcReentryHost models the important process boundary: an application may
// publish while Remote is holding the instance read lock for Handle or
// OnEvent. A direct core event hook is then allowed to request a lifecycle
// write without forming a lock cycle with that publication.
type svcReentryHost struct {
	bus         *coreevents.ApplicationBus
	callEvent   *api.Event
	notifyEvent *api.Event
	notified    chan struct{}
	stopped     chan struct{}
	notifyOnce  sync.Once
	stopOnce    sync.Once
}

func (*svcReentryHost) Ensure(context.Context, api.Instance) (api.Descriptor, error) {
	return api.Descriptor{APIVersion: api.APIVersion}, nil
}

func (h *svcReentryHost) Call(ctx context.Context, _ api.Instance, _ api.Request) (api.Response, error) {
	if h.callEvent != nil {
		h.bus.Publish(ctx, *h.callEvent)
	}
	return api.Response{Status: 200}, nil
}

func (h *svcReentryHost) Notify(ctx context.Context, _ api.Instance, _ api.Event) error {
	if h.notifyEvent != nil {
		h.bus.Publish(ctx, *h.notifyEvent)
	}
	h.notifyOnce.Do(func() { close(h.notified) })
	return nil
}

func (h *svcReentryHost) Stop(context.Context, string) error {
	h.stopOnce.Do(func() { close(h.stopped) })
	return nil
}

func (*svcReentryHost) Remove(context.Context, string) error { return nil }
func (*svcReentryHost) InvalidateApplication(string)         {}

func TestBackendCallPublicationAllowsCoreLifecycleReentry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	bus := coreevents.NewApplicationBus(ctx)
	t.Cleanup(func() {
		cancel()
		bus.Close()
	})
	host := &svcReentryHost{
		bus:       bus,
		callEvent: svcReentryEvent("from-handle"),
		notified:  make(chan struct{}),
		stopped:   make(chan struct{}),
	}
	application := svcSubscriberApplication("consumer", "remote.applications", "installed")
	store := &svcFakeStore{global: []applications.Instance{svcRunningApplicationInstance("copy-1", "consumer")}}
	s := service.New(
		svcMapRegistry{"consumer": application},
		store,
		nil,
		nil,
		nil,
		service.WithBackendHost(host),
	)

	stopped := make(chan error, 1)
	bus.Subscribe(func(_ context.Context, event api.Event) {
		if event.Name != "from-handle" {
			return
		}
		_, err := s.Stop(context.Background(), "copy-1")
		stopped <- err
	})

	called := make(chan error, 1)
	go func() {
		_, err := s.CallBackend(
			context.Background(),
			"copy-1",
			api.Request{Path: "publish"},
			svcCaller("user@example.com", false),
		)
		called <- err
	}()
	if err := svcAwaitError(t, called, "backend publication to return"); err != nil {
		t.Fatalf("call backend: %v", err)
	}
	if err := svcAwaitError(t, stopped, "core lifecycle reentry after Handle"); err != nil {
		t.Fatalf("stop from core hook: %v", err)
	}
	svcAwaitSignal(t, host.stopped, "backend stop")
}

func TestBackendEventPublicationAllowsCoreLifecycleReentry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	bus := coreevents.NewApplicationBus(ctx)
	t.Cleanup(func() {
		cancel()
		bus.Close()
	})
	host := &svcReentryHost{
		bus:         bus,
		notifyEvent: svcReentryEvent("from-on-event"),
		notified:    make(chan struct{}),
		stopped:     make(chan struct{}),
	}
	application := svcSubscriberApplication(
		"consumer",
		"applications.producer.activity",
		"trigger",
	)
	store := &svcFakeStore{global: []applications.Instance{svcRunningApplicationInstance("copy-1", "consumer")}}
	s := service.New(
		svcMapRegistry{"consumer": application},
		store,
		nil,
		nil,
		nil,
		service.WithBackendHost(host),
		service.WithEventSource(ctx, bus),
	)

	stopped := make(chan error, 1)
	bus.Subscribe(func(_ context.Context, event api.Event) {
		if event.Name != "from-on-event" {
			return
		}
		_, err := s.Stop(context.Background(), "copy-1")
		stopped <- err
	})
	bus.Publish(context.Background(), api.Event{
		Source: api.EventSource{
			ApplicationID: "producer",
			InstanceID:    "producer-1",
			Scope:         applications.ScopeGlobal,
			Publisher:     "applications.producer.activity",
		},
		Name: "trigger", Version: 1,
	})

	svcAwaitSignal(t, host.notified, "OnEvent publication to return")
	if err := svcAwaitError(t, stopped, "core lifecycle reentry after OnEvent"); err != nil {
		t.Fatalf("stop from core hook: %v", err)
	}
	svcAwaitSignal(t, host.stopped, "backend stop")
}

func svcReentryEvent(name string) *api.Event {
	return &api.Event{
		Source: api.EventSource{
			ApplicationID: "consumer",
			InstanceID:    "copy-1",
			Scope:         applications.ScopeGlobal,
			Publisher:     "applications.consumer.events",
		},
		Name: name, Version: 1,
	}
}

func (*svcReentryHost) RemoveApplicationCache(string) error { return nil }
