// Package backendhost compiles the Go source an installable application ships in its
// backend/ composition root and runs the result as a child process, forwarding calls
// to it over hashicorp/go-plugin. It implements the service's BackendHost.
//
// Everything that touches the Go toolchain, the filesystem, and a process
// lives here, so the service layer decides only who may call a backend and
// when one should be running.
package backendhost

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sync"

	"github.com/hashicorp/go-hclog"
	goplugin "github.com/hashicorp/go-plugin"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
	"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc"
)

// Host runs one backend process per installed instance.
//
// The unit is the instance, not the application: an application installed globally and in
// two projects is three processes, because each serves a different install
// with its own environment, its own data directory, and its own crash
// behaviour. They share one compiled binary.
type Host struct {
	root       string
	catalog    Catalog
	builder    *Builder
	logger     hclog.Logger
	events     EventSink
	agentTurns service.AgentTurnsFactory

	builds             keyedLocks
	launches           keyedLocks
	applicationChanges keyedLocks

	mu      sync.Mutex
	running map[string]*backendProcess
	// generations prevent work built from a pre-replacement catalog snapshot
	// from being launched after the application's source or manifest changes.
	generations map[string]uint64
	// closed is set by Shutdown. A closed host launches nothing, so neither a
	// late request nor the background restorer can start a backend that
	// would outlive the server.
	closed bool
	// shutdown runs Shutdown's work once and holds every other caller until
	// that work is done.
	shutdown sync.Once
}

// Catalog supplies the Go source of an application's backend. It is the registry,
// narrowed to the one thing the host needs from it.
type Catalog interface {
	BackendSource(applicationID string) (fs.FS, bool)
}

// EventSink accepts host-validated application events. The process-wide
// lifecycle bus implements it; keeping this boundary small prevents the
// process host from depending on subscription or routing policy.
type EventSink interface {
	Publish(context.Context, api.Event)
}

// eventRuntimeBinder is implemented by the RPC transport. It is deliberately
// not part of api.Backend: core binds its own runtime capability,
// while application API implementations remain unaware of transport setup.
type eventRuntimeBinder interface {
	BindEvents(api.EventEmitter) error
}

// Options supplies process-host settings owned by the application edge.
type Options struct {
	GoTool string
	// Environ returns the environment the Go toolchain inherits, such as
	// os.Environ. Nil inherits nothing.
	Environ    func() []string
	Events     EventSink
	AgentTurns service.AgentTurnsFactory
}

// New builds a backend host that keeps compiled binaries, generated modules,
// and per-instance data under root.
func New(root string, catalog Catalog, options Options) *Host {
	return &Host{
		root:       root,
		catalog:    catalog,
		builder:    NewBuilder(root, options.GoTool, options.Environ),
		events:     options.Events,
		agentTurns: options.AgentTurns,
		logger: hclog.New(&hclog.LoggerOptions{
			Name:   "app-backend",
			Level:  hclog.Info,
			Output: os.Stderr,
		}),
		launches:           newKeyedLocks(),
		builds:             newKeyedLocks(),
		applicationChanges: newKeyedLocks(),
		running:            map[string]*backendProcess{},
		generations:        map[string]uint64{},
	}
}

// SetAgentTurns binds the agent turns started backends are given.
func (h *Host) SetAgentTurns(factory service.AgentTurnsFactory) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.agentTurns = factory
}

var _ service.BackendHost = (*Host)(nil)

// Ensure prepares the application backend, starts a process for the
// instance, and returns its manifest-enriched descriptor.
func (h *Host) Ensure(ctx context.Context, instance api.Instance) (api.Descriptor, error) {
	current, err := h.ensure(ctx, instance)
	if err != nil {
		return api.Descriptor{}, err
	}
	return current.descriptor, nil
}

// Call forwards one request, starting the backend first if it is not running.
func (h *Host) Call(
	ctx context.Context,
	instance api.Instance,
	request api.Request,
) (api.Response, error) {
	current, err := h.ensure(ctx, instance)
	if err != nil {
		return api.Response{}, err
	}
	return current.call(ctx, request)
}

// Notify delivers one subscribed event to a running instance. Like Call, it
// lazily restores the backend process after a server restart; the service
// layer decides whether the instance is running and subscribed before asking.
func (h *Host) Notify(
	ctx context.Context,
	instance api.Instance,
	event api.Event,
) error {
	current, err := h.ensure(ctx, instance)
	if err != nil {
		return err
	}
	if !current.descriptor.SubscribesEvents {
		return fmt.Errorf("backend %s does not implement api.EventSubscriber", instance.ApplicationID)
	}
	return current.notify(ctx, event)
}

// Stop terminates an instance's backend, keeping its data directory so a later
// start resumes with it.
func (h *Host) Stop(_ context.Context, instanceID string) error {
	unlock := h.launches.lock(instanceID)
	defer unlock()
	h.kill(instanceID)
	return nil
}

// Remove terminates an instance's backend and discards its data. Uninstalling
// is the only thing that deletes backend state, which is what makes stop and
// start safe to use freely.
//
// Killing and deleting happen under one hold of the launch lock. Taking it
// twice would leave a window between them in which a request already inside
// ensure could launch a replacement process against the instance being removed:
// the uninstall would then delete the data directory of a live backend and
// return, leaving that backend running with nothing left to address it by.
func (h *Host) Remove(_ context.Context, instanceID string) error {
	unlock := h.launches.lock(instanceID)
	defer unlock()
	h.kill(instanceID)
	if err := os.RemoveAll(h.dataDir(instanceID)); err != nil {
		return fmt.Errorf("remove backend data for %s: %w", instanceID, err)
	}
	return nil
}

// InvalidateApplication terminates every process created from applicationID
// and advances its generation. The application boundary waits for a process
// already completing its handshake, then terminates it before returning; a
// launch built from an older snapshot refuses to start and retries against the
// current catalog.
//
// Package replacement calls this immediately after the registry atomically
// swaps its view, before the application-updated event can reach subscribers.
func (h *Host) InvalidateApplication(applicationID string) {
	unlockApplication := h.applicationChanges.lock(applicationID)
	defer unlockApplication()

	h.mu.Lock()
	h.generations[applicationID]++
	var invalidated []*backendProcess
	for instanceID, current := range h.running {
		if current.applicationID != applicationID {
			continue
		}
		delete(h.running, instanceID)
		invalidated = append(invalidated, current)
	}
	h.mu.Unlock()

	for _, current := range invalidated {
		current.stop()
	}
}

// Shutdown stops every running backend and closes the host to new launches.
// The server calls it when it is told to stop, so backend processes do not
// outlive it. Backends stop in parallel: each may take go-plugin's grace
// period to exit, and the server has to be gone within its stop timeout.
//
// A stopping server calls it from its signal handler and again from main's
// deferred cleanup. Every call returns only once the backends are stopped; a
// call that returned early would let main return and the process exit while
// the first call was still stopping them.
func (h *Host) Shutdown() {
	h.shutdown.Do(h.stopAll)
}

// stopAll closes the host and stops every backend it is running.
func (h *Host) stopAll() {
	h.mu.Lock()
	h.closed = true
	ids := make([]string, 0, len(h.running))
	for id := range h.running {
		ids = append(ids, id)
	}
	h.mu.Unlock()

	var stopping sync.WaitGroup
	for _, id := range ids {
		stopping.Add(1)
		go func() {
			defer stopping.Done()
			_ = h.Stop(context.Background(), id)
		}()
	}
	stopping.Wait()
}

// StopLeftovers stops backend processes a previous server left running: every
// process executing one of this host's compiled binaries that is not a child
// of this process. A server stops its backends when it is told to stop, so
// leftovers exist only after it crashed or was killed, and nothing addresses
// them any more. Call it once at startup, before the first launch. It returns
// how many it stopped.
func (h *Host) StopLeftovers() int {
	leftovers := findLeftoverBackends("/proc", h.builder.binaryDir(), os.Getpid())
	stopLeftoverBackends("/proc", leftovers, applications.LeftoverBackendGrace)
	return len(leftovers)
}

// ---- launching --------------------------------------------------------------

// ensure returns a live process for the instance, launching one if there is
// none or if the previous one exited.
func (h *Host) ensure(ctx context.Context, instance api.Instance) (*backendProcess, error) {
	instanceID := instance.ID
	applicationID := instance.ApplicationID
	configuration, err := backendConfiguration(instance)
	if err != nil {
		return nil, fmt.Errorf("encode backend %s configuration: %w", applicationID, err)
	}

	for {
		h.mu.Lock()
		closed := h.closed
		h.mu.Unlock()
		if closed {
			return nil, applications.ErrBackendHostClosed
		}
		generation, current := h.snapshot(applicationID, instanceID)
		// A live process needs nothing else when it was initialized from this
		// exact instance configuration and the application's current package
		// generation. This remains the path every ordinary request takes.
		if processMatches(current, applicationID, generation, configuration) && current.running() {
			return current, nil
		}

		// Building stays outside the launch lock so two instances of the same
		// application share one build instead of queueing behind each other's launches.
		binary, err := h.executable(ctx, applicationID)
		if err != nil {
			return nil, err
		}

		// Package invalidation holds the application boundary while it advances
		// the generation and terminates old children. Taking the same boundary
		// here prevents a replacement process from starting before every old
		// process has actually exited.
		unlockApplication := h.applicationChanges.lock(applicationID)
		unlock := h.launches.lock(instanceID)

		// Re-check under the lock: another caller may have launched it while this
		// one was building, or package replacement may have advanced the
		// generation. Retrying after replacement re-reads the current source.
		currentGeneration, current := h.snapshot(applicationID, instanceID)
		if currentGeneration != generation {
			unlock()
			unlockApplication()
			continue
		}
		if processMatches(current, applicationID, generation, configuration) &&
			current.binary == binary && current.running() {
			unlock()
			unlockApplication()
			return current, nil
		}
		if current != nil {
			// An exited or differently configured client is replaced. This is
			// what makes a crashed backend recover and changed instance metadata
			// reach Backend.Init on the next call.
			h.kill(instanceID)
		}
		service.ReportInstallProgress(ctx, "starting", "Starting the application backend")
		started, err := h.launch(ctx, instance, binary, configuration, generation)
		unlock()
		unlockApplication()
		if errors.Is(err, applications.ErrBackendInvalidated) {
			continue
		}
		return started, err
	}
}

// launch starts binary for the instance and completes its handshake within
// ctx, refusing to publish a process an invalidation overtook.
func (h *Host) launch(
	ctx context.Context,
	instance api.Instance,
	binary string,
	configuration [32]byte,
	generation uint64,
) (*backendProcess, error) {
	instanceID := instance.ID
	applicationID := instance.ApplicationID
	dataDir := h.dataDir(instanceID)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create backend data directory: %w", err)
	}

	client := goplugin.NewClient(&goplugin.ClientConfig{
		HandshakeConfig: rpc.Handshake,
		Plugins:         goplugin.PluginSet{rpc.BackendName: &rpc.Adapter{}},
		Cmd:             exec.Command(binary),
		Logger:          h.logger.Named(applicationID),
		StartTimeout:    applications.BackendHandshakeTimeout,
	})

	type connectResult struct {
		process *backendProcess
		err     error
	}
	connected := make(chan connectResult, 1)
	go func() {
		process, err := h.connect(client, instance, dataDir)
		connected <- connectResult{process: process, err: err}
	}()

	var started *backendProcess
	select {
	case result := <-connected:
		if result.err != nil {
			client.Kill()
			return nil, result.err
		}
		started = result.process
	case <-ctx.Done():
		// go-plugin's net/rpc calls cannot be canceled individually. Killing the
		// child closes every transport connection and releases a Describe, event
		// runtime binding, or Init call that ignored its deadline.
		client.Kill()
		return nil, fmt.Errorf("initialize backend %s timed out: %w", applicationID, ctx.Err())
	}
	started.applicationID = applicationID
	started.binary = binary
	started.configuration = configuration
	started.generation = generation

	h.mu.Lock()
	// Shutdown may have closed the host while this launch was in flight. It
	// only stops processes it can see in running, so this one stops itself.
	if h.closed {
		h.mu.Unlock()
		started.stop()
		return nil, applications.ErrBackendHostClosed
	}
	if h.generations[applicationID] != generation {
		h.mu.Unlock()
		started.stop()
		return nil, applications.ErrBackendInvalidated
	}
	h.running[instanceID] = started
	h.mu.Unlock()
	return started, nil
}

// connect completes the handshake, checks the contract version, and hands the
// instance over. Every failure here kills the process rather than leaving a
// half-initialized backend reachable.
func (h *Host) connect(client *goplugin.Client, instance api.Instance, dataDir string) (*backendProcess, error) {
	applicationID := instance.ApplicationID
	protocol, err := client.Client()
	if err != nil {
		return nil, fmt.Errorf("start backend %s: %w", applicationID, err)
	}
	raw, err := protocol.Dispense(rpc.BackendName)
	if err != nil {
		return nil, fmt.Errorf("connect to backend %s: %w", applicationID, err)
	}
	backend, ok := raw.(api.Backend)
	if !ok {
		return nil, fmt.Errorf("backend %s served an unexpected type %T", applicationID, raw)
	}
	descriptor, err := backend.Describe()
	if err != nil {
		return nil, fmt.Errorf("describe backend %s: %w", applicationID, err)
	}
	if descriptor.APIVersion != api.APIVersion {
		return nil, fmt.Errorf(
			"backend %s reports contract version %d, this server speaks %d",
			applicationID, descriptor.APIVersion, api.APIVersion)
	}
	// application.json is the metadata source of truth for the package. A
	// backend is one capability of that package, so making every backend repeat
	// the same name and version in Describe only creates values that can drift.
	descriptor.Name = instance.ApplicationName
	descriptor.Version = instance.ApplicationVersion
	if len(instance.Publishers) > 0 && h.events == nil {
		return nil, fmt.Errorf("bind events for backend %s: event bus unavailable", applicationID)
	}
	if len(instance.Subscriptions) > 0 && !descriptor.SubscribesEvents {
		return nil, fmt.Errorf(
			"backend %s declares subscriptions but does not implement api.EventSubscriber",
			applicationID,
		)
	}
	if len(instance.Publishers) > 0 {
		runtime, ok := backend.(eventRuntimeBinder)
		if !ok {
			return nil, fmt.Errorf("backend %s event runtime transport is unavailable", applicationID)
		}
		if err := runtime.BindEvents(newInstancePublisher(instance, h.events)); err != nil {
			return nil, fmt.Errorf("bind events for backend %s: %w", applicationID, err)
		}
	}
	if instance.AgentTurns {
		h.mu.Lock()
		factory := h.agentTurns
		h.mu.Unlock()
		runtime, ok := backend.(interface {
			BindAgentTurns(api.AgentTurns) error
		})
		if !ok || factory == nil {
			return nil, errors.New("application agent runtime unavailable")
		}
		if err := runtime.BindAgentTurns(factory.AgentTurnsForInstance(instance.ID)); err != nil {
			return nil, fmt.Errorf("bind agent turns: %w", err)
		}
	}
	if err := backend.Init(instanceWithDataDir(instance, dataDir)); err != nil {
		return nil, fmt.Errorf("initialize backend %s: %w", applicationID, err)
	}
	descriptor.PublishesEvents = len(instance.Publishers) > 0
	return &backendProcess{client: client, backend: backend, descriptor: descriptor}, nil
}

// instanceWithDataDir adds the host-owned directory to the instance before it
// crosses the backend boundary. It carries the resolved environment, secrets
// included: an application's backend needs the password its own install script
// generated.
func instanceWithDataDir(instance api.Instance, dataDir string) api.Instance {
	instance.DataDir = dataDir
	return instance
}

// snapshot returns the application's generation and the instance's process.
func (h *Host) snapshot(applicationID, instanceID string) (uint64, *backendProcess) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.generations[applicationID], h.running[instanceID]
}

// processMatches reports whether current was launched for this application,
// generation, and instance configuration.
func processMatches(
	current *backendProcess,
	applicationID string,
	generation uint64,
	configuration [32]byte,
) bool {
	return current != nil &&
		current.applicationID == applicationID &&
		current.generation == generation &&
		current.configuration == configuration
}

// backendConfiguration fingerprints the instance a process is initialized
// with.
func backendConfiguration(instance api.Instance) ([32]byte, error) {
	encoded, err := json.Marshal(instance)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(encoded), nil
}

// kill terminates an instance's process. The caller holds its launch lock.
func (h *Host) kill(instanceID string) {
	h.mu.Lock()
	current := h.running[instanceID]
	delete(h.running, instanceID)
	h.mu.Unlock()

	if current != nil {
		current.stop()
	}
}

// dataDir is the instance's backend data folder.
func (h *Host) dataDir(instanceID string) string {
	return filepath.Join(h.root, "data", instanceID)
}

// RemoveApplicationCache runs after catalog removal. Serialize the entire
// catalog lookup and build with eviction so an older lookup cannot write
// another executable after removal.
func (h *Host) RemoveApplicationCache(id string) error {
	h.InvalidateApplication(id)
	unlock := h.builds.lock(id)
	defer unlock()
	return h.builder.pruneStale(id, "")
}

// executable uses a catalog-verified binary when available. Legacy and
// development catalogs can continue supplying just Go source.
func (h *Host) executable(ctx context.Context, id string) (string, error) {
	unlock := h.builds.lock(id)
	defer unlock()
	if catalog, ok := h.catalog.(interface{ BackendBinary(string) ([]byte, bool) }); ok {
		if data, found := catalog.BackendBinary(id); found {
			return h.builder.materialize(id, data)
		}
	}
	source, ok := h.catalog.BackendSource(id)
	if !ok {
		return "", fmt.Errorf("%w: %s ships no backend source", applications.ErrNoBackend, id)
	}
	return h.builder.Build(ctx, id, source)
}
