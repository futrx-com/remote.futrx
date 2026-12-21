package tests

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// svcGate holds an operation open: entered closes when the first caller
// arrives, and every caller waits until release is closed.
type svcGate struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func svcNewGate() *svcGate {
	return &svcGate{entered: make(chan struct{}), release: make(chan struct{})}
}

func (g *svcGate) wait(ctx context.Context) error {
	if g == nil {
		return nil
	}
	g.once.Do(func() { close(g.entered) })
	select {
	case <-g.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// svcGatedInstaller records like svcRecordingInstaller, holding Install,
// Stop, and Uninstall open at the gates a test sets.
type svcGatedInstaller struct {
	svcRecordingInstaller
	gates     sync.Mutex
	install   *svcGate
	stop      *svcGate
	uninstall *svcGate
}

func (i *svcGatedInstaller) gate(which **svcGate) *svcGate {
	i.gates.Lock()
	defer i.gates.Unlock()
	return *which
}

// setStop replaces the Stop gate between operations.
func (i *svcGatedInstaller) setStop(gate *svcGate) {
	i.gates.Lock()
	defer i.gates.Unlock()
	i.stop = gate
}

func (i *svcGatedInstaller) Install(ctx context.Context, spec service.InstallSpec) error {
	if err := i.gate(&i.install).wait(ctx); err != nil {
		return err
	}
	return i.svcRecordingInstaller.Install(ctx, spec)
}

func (i *svcGatedInstaller) Stop(ctx context.Context, spec service.InstallSpec) error {
	if err := i.gate(&i.stop).wait(ctx); err != nil {
		return err
	}
	return i.svcRecordingInstaller.Stop(ctx, spec)
}

func (i *svcGatedInstaller) Uninstall(ctx context.Context, spec service.InstallSpec) error {
	if err := i.gate(&i.uninstall).wait(ctx); err != nil {
		return err
	}
	return i.svcRecordingInstaller.Uninstall(ctx, spec)
}

// installedCount returns how many installs and starts completed.
func (i *svcGatedInstaller) installedCount() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return len(i.installed)
}

// svcSerializationHost holds backend calls open at its gate and reports every
// notification it receives.
type svcSerializationHost struct {
	call     *svcGate
	notified chan api.Instance
}

func (h *svcSerializationHost) Ensure(context.Context, api.Instance) (api.Descriptor, error) {
	return api.Descriptor{APIVersion: api.APIVersion}, nil
}

func (h *svcSerializationHost) Call(ctx context.Context, _ api.Instance, _ api.Request) (api.Response, error) {
	if err := h.call.wait(ctx); err != nil {
		return api.Response{}, err
	}
	return api.Response{Status: 200}, nil
}

func (h *svcSerializationHost) Notify(_ context.Context, instance api.Instance, _ api.Event) error {
	h.notified <- instance
	return nil
}

func (*svcSerializationHost) Stop(context.Context, string) error   { return nil }
func (*svcSerializationHost) Remove(context.Context, string) error { return nil }
func (*svcSerializationHost) InvalidateApplication(string)         {}

// svcGatedCallHost holds every backend call open until the test releases it,
// one release per call.
type svcGatedCallHost struct {
	svcRecordingHost
	entered chan struct{}
	release chan struct{}
}

func svcNewGatedCallHost() *svcGatedCallHost {
	return &svcGatedCallHost{entered: make(chan struct{}, 8), release: make(chan struct{})}
}

func (h *svcGatedCallHost) Call(ctx context.Context, instance api.Instance, request api.Request) (api.Response, error) {
	h.entered <- struct{}{}
	select {
	case <-h.release:
	case <-ctx.Done():
		return api.Response{}, ctx.Err()
	}
	return h.svcRecordingHost.Call(ctx, instance, request)
}

// svcBlockingStoppedPublisher holds the first stopped publication open.
type svcBlockingStoppedPublisher struct {
	*svcRecordingPublisher
	stoppedEntered chan struct{}
	releaseStopped chan struct{}
	once           sync.Once
}

func (p *svcBlockingStoppedPublisher) PublishApplicationStopped(
	ctx context.Context,
	applicationID, instanceID, scope, projectID string,
) {
	p.svcRecordingPublisher.PublishApplicationStopped(
		ctx, applicationID, instanceID, scope, projectID)
	p.once.Do(func() { close(p.stoppedEntered) })
	<-p.releaseStopped
}

// svcObservedGetStore exposes deterministic barriers around the router's stale
// ListAll snapshot and its later locked Get. listed closes on the listAt-th
// ListAll; reloaded closes on the second Get — the lifecycle operation
// performs the first, the recheck under the instance lock the second.
type svcObservedGetStore struct {
	*svcFakeStore

	mu         sync.Mutex
	lists      int
	listAt     int
	gets       int
	listed     chan struct{}
	reloaded   chan struct{}
	listedOnce sync.Once
	reloadOnce sync.Once
}

func svcNewObservedGetStore(instance applications.Instance) *svcObservedGetStore {
	return &svcObservedGetStore{
		svcFakeStore: &svcFakeStore{global: []applications.Instance{instance}},
		listAt:       1,
		listed:       make(chan struct{}),
		reloaded:     make(chan struct{}),
	}
}

func (s *svcObservedGetStore) ListAll(ctx context.Context) ([]applications.Instance, error) {
	instances, err := s.svcFakeStore.ListAll(ctx)
	s.mu.Lock()
	s.lists++
	if s.lists >= s.listAt {
		s.listedOnce.Do(func() { close(s.listed) })
	}
	s.mu.Unlock()
	return instances, err
}

func (s *svcObservedGetStore) Get(ctx context.Context, id string) (applications.Instance, bool, error) {
	instance, found, err := s.svcFakeStore.Get(ctx, id)
	s.mu.Lock()
	s.gets++
	if s.gets >= 2 {
		s.reloadOnce.Do(func() { close(s.reloaded) })
	}
	s.mu.Unlock()
	return instance, found, err
}

func TestEventRoutingWaitsForStopThenRechecksStoppedState(t *testing.T) {
	stop := svcNewGate()
	installer := &svcGatedInstaller{stop: stop}
	s, source, host, store, cancel := svcNewSerializedRoutingFixture(
		t, installer, "1", "1", applications.StatusRunning)
	defer cancel()

	stopped := make(chan error, 1)
	go func() {
		_, err := s.Stop(context.Background(), "copy-1")
		stopped <- err
	}()
	svcAwaitSignal(t, stop.entered, "stop to enter installer")

	svcPublishRoutingTestEvent(source)
	svcAwaitSignal(t, store.listed, "router to capture candidates")
	svcAssertNoSerializedNotification(t, host.notified)

	close(stop.release)
	if err := svcAwaitError(t, stopped, "stop"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	svcAwaitSignal(t, store.reloaded, "router to reload stopped instance")
	svcAssertNoSerializedNotification(t, host.notified)
}

func TestEventRoutingWaitsForUninstallThenSkipsDeletedInstance(t *testing.T) {
	uninstall := svcNewGate()
	installer := &svcGatedInstaller{uninstall: uninstall}
	s, source, host, store, cancel := svcNewSerializedRoutingFixture(
		t, installer, "1", "1", applications.StatusRunning)
	defer cancel()

	removed := make(chan error, 1)
	go func() { removed <- s.Uninstall(context.Background(), "copy-1") }()
	svcAwaitSignal(t, uninstall.entered, "uninstall to enter installer")

	svcPublishRoutingTestEvent(source)
	svcAwaitSignal(t, store.listed, "router to capture candidates")
	svcAssertNoSerializedNotification(t, host.notified)

	close(uninstall.release)
	if err := svcAwaitError(t, removed, "uninstall"); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	svcAwaitSignal(t, store.reloaded, "router to reload deleted instance")
	svcAssertNoSerializedNotification(t, host.notified)
}

// The upgrade is the startup sweep over outdated copies. Its own ListAll is
// the first; the router's candidate snapshot is the second.
func TestEventRoutingWaitsForUpgradeInstallBeforeNotify(t *testing.T) {
	install := svcNewGate()
	installer := &svcGatedInstaller{install: install}
	s, source, host, store, cancel := svcNewSerializedRoutingFixture(
		t, installer, "2", "1", applications.StatusRunning)
	defer cancel()
	store.listAt = 2

	upgraded := make(chan []service.UpgradeOutcome, 1)
	go func() {
		upgraded <- s.UpgradeOutdated(context.Background())
	}()
	svcAwaitSignal(t, install.entered, "upgrade to enter installer")

	svcPublishRoutingTestEvent(source)
	svcAwaitSignal(t, store.listed, "router to capture candidates")
	svcAssertNoSerializedNotification(t, host.notified)

	close(install.release)
	select {
	case outcomes := <-upgraded:
		if len(outcomes) != 1 || outcomes[0].Error != "" {
			t.Fatalf("upgrade outcomes = %+v", outcomes)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for upgrade")
	}
	svcAwaitSignal(t, store.reloaded, "router to reload upgraded instance")
	select {
	case instance := <-host.notified:
		if instance.ApplicationVersion != "2" {
			t.Fatalf("notified with application version %q, want 2", instance.ApplicationVersion)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for post-upgrade notification")
	}
}

// The upgrade's candidate snapshot is taken while the copy still runs, and
// its work then waits behind a Stop. Once the stop commits, the upgrade must
// reload the copy under its lock and leave it stopped.
func TestUpgradeReloadsAfterConcurrentStopAndLeavesInstanceStopped(t *testing.T) {
	stop := svcNewGate()
	install := svcNewGate()
	installer := &svcGatedInstaller{stop: stop, install: install}
	s, _, _, store, cancel := svcNewSerializedRoutingFixture(
		t, installer, "2", "1", applications.StatusRunning)
	defer cancel()

	stopped := make(chan error, 1)
	go func() {
		_, err := s.Stop(context.Background(), "copy-1")
		stopped <- err
	}()
	svcAwaitSignal(t, stop.entered, "stop to enter installer")

	upgraded := make(chan []service.UpgradeOutcome, 1)
	go func() {
		upgraded <- s.UpgradeOutdated(context.Background())
	}()
	svcAwaitSignal(t, store.listed, "upgrade to snapshot the running copy")
	close(stop.release)
	if err := svcAwaitError(t, stopped, "stop"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	select {
	case outcomes := <-upgraded:
		if len(outcomes) != 0 {
			t.Fatalf("upgrade outcomes = %+v, want none for stopped instance", outcomes)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for skipped upgrade")
	}
	svcAwaitSignal(t, store.reloaded, "upgrade to reload stopped instance")
	svcAssertNotSignaled(t, install.entered, "stale upgrade reinstalled a stopped instance")
}

func TestBackendCallReadLockKeepsStopOutOfLazyLaunch(t *testing.T) {
	call := svcNewGate()
	stop := svcNewGate()
	application := svcSerializedSubscriberApplication("1")
	instance := svcSerializedSubscriberInstance("1", applications.StatusRunning)
	store := &svcFakeStore{global: []applications.Instance{instance}}
	host := &svcSerializationHost{call: call, notified: make(chan api.Instance, 1)}
	s := service.New(
		svcMapRegistry{"consumer": application},
		store,
		&svcGatedInstaller{stop: stop},
		nil,
		nil,
		service.WithBackendHost(host),
	)

	called := make(chan error, 1)
	go func() {
		_, err := s.CallBackend(
			context.Background(),
			"copy-1",
			api.Request{Path: "health"},
			svcCaller("user@example.com", false),
		)
		called <- err
	}()
	svcAwaitSignal(t, call.entered, "backend call to enter host")

	stopped := make(chan error, 1)
	go func() {
		_, err := s.Stop(context.Background(), "copy-1")
		stopped <- err
	}()
	svcAssertNotSignaled(t, stop.entered, "stop entered installer while backend call held read lock")

	close(call.release)
	if err := svcAwaitError(t, called, "backend call"); err != nil {
		t.Fatalf("backend call: %v", err)
	}
	svcAwaitSignal(t, stop.entered, "stop after backend call")
	close(stop.release)
	if err := svcAwaitError(t, stopped, "stop"); err != nil {
		t.Fatalf("stop: %v", err)
	}
}

func TestInstanceLifecycleEventsKeepCommittedTransitionOrder(t *testing.T) {
	application := svcSerializedSubscriberApplication("1")
	store := &svcFakeStore{global: []applications.Instance{svcSerializedSubscriberInstance("1", applications.StatusRunning)}}
	publisher := &svcBlockingStoppedPublisher{
		svcRecordingPublisher: &svcRecordingPublisher{},
		stoppedEntered:        make(chan struct{}),
		releaseStopped:        make(chan struct{}),
	}
	s := service.New(
		svcMapRegistry{"consumer": application},
		store,
		&svcGatedInstaller{},
		nil,
		nil,
		service.WithBackendHost(&svcSerializationHost{notified: make(chan api.Instance, 1)}),
		service.WithLifecyclePublisher(publisher),
	)

	stopped := make(chan error, 1)
	go func() {
		_, err := s.Stop(context.Background(), "copy-1")
		stopped <- err
	}()
	svcAwaitSignal(t, publisher.stoppedEntered, "stopped event publication")

	started := make(chan error, 1)
	go func() {
		_, err := s.Start(context.Background(), "copy-1")
		started <- err
	}()
	if got := publisher.kinds(); !slices.Equal(got, []string{"stopped"}) {
		t.Fatalf("events while stopped publication is blocked = %v", got)
	}

	close(publisher.releaseStopped)
	if err := svcAwaitError(t, stopped, "stop"); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if err := svcAwaitError(t, started, "start"); err != nil {
		t.Fatalf("start: %v", err)
	}
	if got := publisher.kinds(); !slices.Equal(got, []string{"stopped", "started"}) {
		t.Fatalf("event order = %v, want [stopped started]", got)
	}
}

// An instance's lock lives as long as anyone holds or waits for it, and is
// recreated after its last holder lets go. Observed from outside: a Stop
// waits for every concurrent backend call, not just the first to finish, and
// the lock that serves the next round still keeps Stop out of a call. (That
// the idle entry is actually dropped from memory is not observable here.)
func TestInstanceLockSetReferenceCountsAndEvicts(t *testing.T) {
	application := svcSerializedSubscriberApplication("1")
	store := &svcFakeStore{global: []applications.Instance{svcSerializedSubscriberInstance("1", applications.StatusRunning)}}
	host := svcNewGatedCallHost()
	installer := &svcGatedInstaller{}
	s := service.New(svcMapRegistry{"consumer": application}, store, installer, nil, nil, service.WithBackendHost(host))
	ctx := context.Background()

	calls := make(chan error, 2)
	call := func() {
		_, err := s.CallBackend(ctx, "copy-1", api.Request{Path: "health"}, svcCaller("user@example.com", false))
		calls <- err
	}
	stopWhileCalled := func(readers int) {
		t.Helper()
		stop := svcNewGate()
		installer.setStop(stop)
		for range readers {
			go call()
			svcAwaitSignal(t, host.entered, "backend call to hold its read lock")
		}
		stopped := make(chan error, 1)
		go func() {
			_, err := s.Stop(ctx, "copy-1")
			stopped <- err
		}()
		for remaining := readers; remaining > 0; remaining-- {
			svcAssertNotSignaled(t, stop.entered, "stop entered while a backend call still held the instance")
			host.release <- struct{}{}
			if err := svcAwaitError(t, calls, "backend call"); err != nil {
				t.Fatalf("backend call: %v", err)
			}
		}
		svcAwaitSignal(t, stop.entered, "stop after every backend call")
		close(stop.release)
		if err := svcAwaitError(t, stopped, "stop"); err != nil {
			t.Fatalf("stop: %v", err)
		}
	}

	stopWhileCalled(2)
	if _, err := s.Start(ctx, "copy-1"); err != nil {
		t.Fatalf("start: %v", err)
	}
	stopWhileCalled(1)
}

func svcNewSerializedRoutingFixture(
	t *testing.T,
	installer service.Installer,
	applicationVersion string,
	instanceVersion string,
	status applications.InstanceStatus,
) (*service.Service, *svcEventSource, *svcSerializationHost, *svcObservedGetStore, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	application := svcSerializedSubscriberApplication(applicationVersion)
	store := svcNewObservedGetStore(svcSerializedSubscriberInstance(instanceVersion, status))
	host := &svcSerializationHost{notified: make(chan api.Instance, 4)}
	source := svcNewEventSource()
	s := service.New(
		svcMapRegistry{"consumer": application},
		store,
		installer,
		nil,
		nil,
		service.WithBackendHost(host),
		service.WithEventSource(ctx, source),
	)
	return s, source, host, store, cancel
}

func svcSerializedSubscriberApplication(version string) service.Application {
	application := svcSubscriberApplication("consumer", "remote.applications", "installed")
	application.Version = version
	application.Install = "infra/install.sh"
	application.Service = &service.ApplicationService{
		Name: "consumer", Command: []string{"/usr/local/bin/consumer"},
	}
	return application
}

func svcSerializedSubscriberInstance(version string, status applications.InstanceStatus) applications.Instance {
	return applications.Instance{
		ID:                 "copy-1",
		ApplicationID:      "consumer",
		ApplicationVersion: version,
		Name:               "Consumer",
		Scope:              applications.ScopeGlobal,
		ContainerName:      "futrx-app-copy-1",
		Status:             status,
	}
}

func svcPublishRoutingTestEvent(source *svcEventSource) {
	source.publish(api.Event{
		Source: api.EventSource{
			ApplicationID: "remote", Publisher: "remote.applications",
		},
		Name: "installed", Version: 1,
	})
}

func svcAssertNoSerializedNotification(t *testing.T, notifications <-chan api.Instance) {
	t.Helper()
	select {
	case instance := <-notifications:
		t.Fatalf("unexpected notification to %s", instance.ID)
	default:
	}
}

func (*svcSerializationHost) RemoveApplicationCache(string) error { return nil }
