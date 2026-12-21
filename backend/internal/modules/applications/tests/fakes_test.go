package tests

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// svcSingleRegistry answers with one application, so a test can shape
// exactly the application under test rather than the whole catalog. set swaps
// it, which is what a package store does to the registry view when it stores
// a new release.
type svcSingleRegistry struct {
	mu          sync.Mutex
	application service.Application
	absent      bool
}

func (r *svcSingleRegistry) List() []service.Application {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.absent {
		return nil
	}
	return []service.Application{r.application}
}

func (r *svcSingleRegistry) Get(id string) (service.Application, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.absent || id != r.application.ID {
		return service.Application{}, false
	}
	return r.application, true
}

func (r *svcSingleRegistry) UIAsset(applicationID, assetPath string) ([]byte, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.absent || applicationID != r.application.ID || r.application.UI == nil {
		return nil, false
	}
	return []byte(applicationID + "/" + assetPath), true
}

func (r *svcSingleRegistry) set(application service.Application) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.application, r.absent = application, false
}

// svcMapRegistry is a catalog of several applications keyed by id.
type svcMapRegistry map[string]service.Application

func (r svcMapRegistry) List() []service.Application {
	list := make([]service.Application, 0, len(r))
	for _, application := range r {
		list = append(list, application)
	}
	return list
}

func (r svcMapRegistry) Get(id string) (service.Application, bool) {
	application, ok := r[id]
	return application, ok
}

func (svcMapRegistry) UIAsset(string, string) ([]byte, bool) { return nil, false }

// svcFakeRegistry answers with UI-bearing applications for the ids it was given.
type svcFakeRegistry struct{ withUI, withBackend, withoutUI, builtin []string }

func (f *svcFakeRegistry) List() []service.Application { return nil }

func (f *svcFakeRegistry) Get(id string) (service.Application, bool) {
	for _, candidate := range f.withUI {
		if candidate == id {
			return service.Application{ID: id, Name: id, UI: &service.ApplicationUI{Entry: "scripts/main.js"}}, true
		}
	}
	for _, candidate := range f.withBackend {
		if candidate == id {
			return service.Application{
				ID: id, Name: id,
				UI:      &service.ApplicationUI{Entry: "scripts/main.js"},
				Backend: &service.ApplicationBackend{},
			}, true
		}
	}
	for _, candidate := range f.withoutUI {
		if candidate == id {
			return service.Application{ID: id, Name: id, Install: "infra/install.sh"}, true
		}
	}
	// A base catalog fixture exercises conflicts with packages of the same ID.
	for _, candidate := range f.builtin {
		if candidate == id {
			return service.Application{ID: id, Name: id, Install: "infra/install.sh", Source: applications.SourceBuiltin}, true
		}
	}
	return service.Application{}, false
}

func (f *svcFakeRegistry) UIAsset(string, string) ([]byte, bool) { return nil, false }

// svcFakeStore is the shared in-memory store for application service tests. It
// records writes and deletions while keeping reads consistent with them, and
// fails any operation a test asks it to.
type svcFakeStore struct {
	mu        sync.RWMutex
	global    []applications.Instance
	byProject map[string][]applications.Instance

	listAllErr     error
	listGlobalErr  error
	listProjectErr error
	getErr         error
	deleteErr      error
	// failPut decides, per write, whether the write fails.
	failPut func(applications.Instance) error
	// missing hides ids from Get while the lists still report them, which is
	// what a concurrent uninstall between a list and a load looks like.
	missing map[string]bool

	puts    []applications.Instance
	deleted []string
}

func (f *svcFakeStore) ListGlobal(context.Context) ([]applications.Instance, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.listGlobalErr != nil {
		return nil, f.listGlobalErr
	}
	return append([]applications.Instance(nil), f.global...), nil
}

func (f *svcFakeStore) ListProject(_ context.Context, projectID string) ([]applications.Instance, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.listProjectErr != nil {
		return nil, f.listProjectErr
	}
	return append([]applications.Instance(nil), f.byProject[projectID]...), nil
}

// ListAll spans both scopes, as the real store does. A caller asking "is this
// application installed anywhere" gets the wrong answer from a fake that only knows
// about global instances.
func (f *svcFakeStore) ListAll(context.Context) ([]applications.Instance, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.listAllErr != nil {
		return nil, f.listAllErr
	}
	all := append([]applications.Instance(nil), f.global...)
	for _, group := range svcProjectInstanceGroups(f.byProject) {
		all = append(all, group...)
	}
	return all, nil
}

// Get scans the lists the fixture was built from, so a test can hand the
// service an instance without a second source of truth for it.
func (f *svcFakeStore) Get(_ context.Context, id string) (applications.Instance, bool, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.getErr != nil {
		return applications.Instance{}, false, f.getErr
	}
	if f.missing[id] {
		return applications.Instance{}, false, nil
	}
	for _, group := range append([][]applications.Instance{f.global}, svcProjectInstanceGroups(f.byProject)...) {
		for _, candidate := range group {
			if candidate.ID == id {
				return candidate, true, nil
			}
		}
	}
	return applications.Instance{}, false, nil
}

// Put upserts, so a service that installs and then acts on what it installed
// sees one instance rather than two.
func (f *svcFakeStore) Put(_ context.Context, instance applications.Instance) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failPut != nil {
		if err := f.failPut(instance); err != nil {
			return err
		}
	}
	f.puts = append(f.puts, instance)
	group := &f.global
	if instance.Scope == applications.ScopeProject {
		if f.byProject == nil {
			f.byProject = map[string][]applications.Instance{}
		}
		existing := f.byProject[instance.ProjectID]
		group = &existing
		defer func() { f.byProject[instance.ProjectID] = *group }()
	}
	for i, candidate := range *group {
		if candidate.ID == instance.ID {
			(*group)[i] = instance
			return nil
		}
	}
	*group = append(*group, instance)
	return nil
}

func (f *svcFakeStore) Delete(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deleted = append(f.deleted, id)
	kept := f.global[:0]
	for _, candidate := range f.global {
		if candidate.ID != id {
			kept = append(kept, candidate)
		}
	}
	f.global = kept
	for project, instances := range f.byProject {
		kept := instances[:0]
		for _, candidate := range instances {
			if candidate.ID != id {
				kept = append(kept, candidate)
			}
		}
		f.byProject[project] = kept
	}
	return nil
}

// putCount returns how many writes the store accepted.
func (f *svcFakeStore) putCount() int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return len(f.puts)
}

// lastPut returns the last write the store accepted.
func (f *svcFakeStore) lastPut(t *testing.T) applications.Instance {
	t.Helper()
	f.mu.RLock()
	defer f.mu.RUnlock()
	if len(f.puts) == 0 {
		t.Fatal("the store recorded no write")
	}
	return f.puts[len(f.puts)-1]
}

func svcProjectInstanceGroups(byProject map[string][]applications.Instance) [][]applications.Instance {
	groups := make([][]applications.Instance, 0, len(byProject))
	for _, group := range byProject {
		groups = append(groups, group)
	}
	return groups
}

// svcRecordingInstaller captures the spec the service hands to the container
// layer. Portless infrastructure must not carry a device name or port.
type svcRecordingInstaller struct {
	mu          sync.Mutex
	installed   []service.InstallSpec
	started     []service.InstallSpec
	stopped     []service.InstallSpec
	uninstalled []service.InstallSpec
	exposed     []service.InstallSpec
}

// Install and Start are both recorded in installed: either is what brings the
// container side up.
func (i *svcRecordingInstaller) Install(_ context.Context, spec service.InstallSpec) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.installed = append(i.installed, spec)
	return nil
}

func (i *svcRecordingInstaller) Start(_ context.Context, spec service.InstallSpec) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.installed = append(i.installed, spec)
	i.started = append(i.started, spec)
	return nil
}

func (i *svcRecordingInstaller) Stop(_ context.Context, spec service.InstallSpec) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.stopped = append(i.stopped, spec)
	return nil
}

func (i *svcRecordingInstaller) Uninstall(_ context.Context, spec service.InstallSpec) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.uninstalled = append(i.uninstalled, spec)
	return nil
}

func (i *svcRecordingInstaller) Expose(_ context.Context, spec service.InstallSpec) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.exposed = append(i.exposed, spec)
	return nil
}

// svcFailingInstaller records installs and can be made to fail, so the error
// path of an operation is exercised against the same recorder as the success
// path.
type svcFailingInstaller struct {
	svcRecordingInstaller
	installErr   error
	startErr     error
	stopErr      error
	uninstallErr error
	exposeErr    error
}

func (i *svcFailingInstaller) Install(ctx context.Context, spec service.InstallSpec) error {
	if i.installErr != nil {
		return i.installErr
	}
	return i.svcRecordingInstaller.Install(ctx, spec)
}

func (i *svcFailingInstaller) Start(ctx context.Context, spec service.InstallSpec) error {
	if i.startErr != nil {
		return i.startErr
	}
	return i.svcRecordingInstaller.Start(ctx, spec)
}

func (i *svcFailingInstaller) Stop(ctx context.Context, spec service.InstallSpec) error {
	if i.stopErr != nil {
		return i.stopErr
	}
	return i.svcRecordingInstaller.Stop(ctx, spec)
}

func (i *svcFailingInstaller) Uninstall(ctx context.Context, spec service.InstallSpec) error {
	if i.uninstallErr != nil {
		return i.uninstallErr
	}
	return i.svcRecordingInstaller.Uninstall(ctx, spec)
}

func (i *svcFailingInstaller) Expose(ctx context.Context, spec service.InstallSpec) error {
	if i.exposeErr != nil {
		return i.exposeErr
	}
	return i.svcRecordingInstaller.Expose(ctx, spec)
}

// svcInstalledIDs lists the instances the installer ran an install or start for.
func svcInstalledIDs(installer *svcFailingInstaller) []string {
	installer.mu.Lock()
	defer installer.mu.Unlock()
	ids := make([]string, 0, len(installer.installed))
	for _, spec := range installer.installed {
		ids = append(ids, spec.Instance.ID)
	}
	return ids
}

// svcCountingAllocator records whether portless infrastructure incorrectly
// reserves a host port for something that exposes nothing.
type svcCountingAllocator struct {
	calls     int
	err       error
	preferred []int
	taken     []map[int]bool
}

func (a *svcCountingAllocator) Allocate(_ context.Context, _ string, preferred int, taken map[int]bool) (int, error) {
	a.calls++
	a.preferred = append(a.preferred, preferred)
	a.taken = append(a.taken, taken)
	if a.err != nil {
		return 0, a.err
	}
	return 9999, nil
}

// svcStaticProjects is a project directory with fixed answers.
type svcStaticProjects struct {
	container    string
	projectIDs   []string
	containerErr error
	ensureErr    error
	listErr      error
	ensured      []string
}

func (p *svcStaticProjects) ContainerName(context.Context, string) (string, error) {
	return p.container, p.containerErr
}

func (p *svcStaticProjects) EnsureRunning(_ context.Context, projectID string) error {
	p.ensured = append(p.ensured, projectID)
	return p.ensureErr
}

func (p *svcStaticProjects) ListProjectIDs(context.Context) ([]string, error) {
	return p.projectIDs, p.listErr
}

// svcRunningProjects reports which project containers are up.
type svcRunningProjects struct {
	svcStaticProjects
	up         map[string]bool
	runningErr error
}

func (p *svcRunningProjects) Running(_ context.Context, projectID string) (bool, error) {
	return p.up[projectID], p.runningErr
}

// svcRecordingHost stands in for the process supervisor. Most tests here are
// about policy — who may call, when, and with what stamped on the request — so
// what the host does with a call matters far less than whether it was reached.
type svcRecordingHost struct {
	mu          sync.Mutex
	ensured     []string
	stopped     []string
	removed     []string
	invalidated []string
	requests    []api.Request
	instances   []api.Instance
	deadline    bool

	ensureErr error
	callErr   error
	stopErr   error
	removeErr error
	response  api.Response
}

func (h *svcRecordingHost) Ensure(_ context.Context, instance api.Instance) (api.Descriptor, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensured = append(h.ensured, instance.ID)
	h.instances = append(h.instances, instance)
	if h.ensureErr != nil {
		return api.Descriptor{}, h.ensureErr
	}
	return api.Descriptor{Name: instance.ApplicationID, APIVersion: api.APIVersion}, nil
}

func (h *svcRecordingHost) Call(ctx context.Context, instance api.Instance, request api.Request) (api.Response, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensured = append(h.ensured, instance.ID)
	h.instances = append(h.instances, instance)
	h.requests = append(h.requests, request)
	_, h.deadline = ctx.Deadline()
	if h.callErr != nil {
		return api.Response{}, h.callErr
	}
	return h.response, nil
}

func (h *svcRecordingHost) Notify(context.Context, api.Instance, api.Event) error { return nil }

func (h *svcRecordingHost) Stop(_ context.Context, instanceID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stopped = append(h.stopped, instanceID)
	return h.stopErr
}

func (h *svcRecordingHost) Remove(_ context.Context, instanceID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removed = append(h.removed, instanceID)
	return h.removeErr
}

func (h *svcRecordingHost) InvalidateApplication(applicationID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.invalidated = append(h.invalidated, applicationID)
}

// ensuredIDs returns the instances whose backend was started so far.
func (h *svcRecordingHost) ensuredIDs() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.ensured...)
}

// svcRecordingCatalog captures package writes so tests can check marketplace
// policy independently of extraction and validation.
type svcRecordingCatalog struct {
	stored  []service.PackageView
	uploads []applications.PackageUpload
	// archives records the bytes passed to each package write.
	archives []string
	removed  []string
	// pkg is what AddPackage reports having stored. The zero value stands
	// in for an ordinary UI package, so a test only sets it when the id or the
	// version is what it is about.
	pkg        applications.Package
	installErr error
	removeErr  error
	// registry and swapTo model the package store's atomic catalog swap: once
	// the archive is stored, the registry serves the application it carried.
	registry *svcSingleRegistry
	swapTo   *service.Application
	// nilList makes Packages report no list at all.
	nilList bool
}

func (c *svcRecordingCatalog) Packages() []service.PackageView {
	if c.nilList {
		return nil
	}
	return append([]service.PackageView(nil), c.stored...)
}

func (c *svcRecordingCatalog) AddPackage(upload applications.PackageUpload) (applications.PackageMutation, error) {
	c.uploads = append(c.uploads, upload)
	var contents []byte
	if upload.Archive != nil {
		contents, _ = io.ReadAll(upload.Archive)
	}
	c.archives = append(c.archives, string(contents))
	if c.installErr != nil {
		return applications.PackageMutation{}, c.installErr
	}
	if len(contents) == 0 {
		return applications.PackageMutation{}, fmt.Errorf("%w: the archive is empty", applications.ErrPackageInvalid)
	}
	pkg := c.pkg
	if pkg.ID == "" {
		pkg = applications.Package{ID: "uploaded-app", Name: "Uploaded App"}
	}
	pkg.UploadedBy = upload.Actor
	replaced := false
	for _, existing := range c.stored {
		if existing.ID == pkg.ID {
			replaced = true
			break
		}
	}
	c.stored = append(c.stored, service.PackageView{Package: pkg})
	if c.registry != nil && c.swapTo != nil {
		c.registry.set(*c.swapTo)
	}
	return applications.PackageMutation{Package: pkg, Replaced: replaced}, nil
}

func (c *svcRecordingCatalog) RemovePackage(id string) error {
	if c.removeErr != nil {
		return c.removeErr
	}
	c.removed = append(c.removed, id)
	return nil
}

// svcMarketplace is a release index with fixed entries whose archives are
// served from memory.
type svcMarketplace struct {
	mu         sync.Mutex
	entries    map[string]service.MarketplaceEntry
	entriesErr error
	blocked    []applications.BlockedRelease
	blockedErr error
	openErr    error
	// archive is the body each opened release serves; "PK\x03\x04" when unset.
	archive *string
	opened  []service.MarketplaceRelease
	closed  int
}

func (m *svcMarketplace) Entries(context.Context) (map[string]service.MarketplaceEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entriesErr != nil {
		return nil, m.entriesErr
	}
	return m.entries, nil
}

func (m *svcMarketplace) Blocked(context.Context) ([]applications.BlockedRelease, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.blocked, m.blockedErr
}

// block replaces the published block list, as signing a new catalog does.
func (m *svcMarketplace) block(releases ...applications.BlockedRelease) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.blocked = releases
}

func (m *svcMarketplace) OpenArchive(_ context.Context, release service.MarketplaceRelease) (service.MarketplaceArchive, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.opened = append(m.opened, release)
	if m.openErr != nil {
		return service.MarketplaceArchive{}, m.openErr
	}
	contents := "PK\x03\x04"
	if m.archive != nil {
		contents = *m.archive
	}
	return service.MarketplaceArchive{
		Body:          &svcClosingReader{Reader: strings.NewReader(contents), marketplace: m},
		ContentLength: int64(len(contents)),
	}, nil
}

// closedCount returns how many opened archives were closed.
func (m *svcMarketplace) closedCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

// svcClosingReader counts closes of an opened release archive.
type svcClosingReader struct {
	io.Reader
	marketplace *svcMarketplace
}

func (r *svcClosingReader) Close() error {
	r.marketplace.mu.Lock()
	defer r.marketplace.mu.Unlock()
	r.marketplace.closed++
	return nil
}

// svcRelease publishes the given version labels for id, oldest first.
func svcRelease(name string, versions ...string) service.MarketplaceEntry {
	entry := service.MarketplaceEntry{Name: name, Description: name + " application"}
	for _, version := range versions {
		entry.Versions = append(entry.Versions, service.MarketplaceRelease{
			Version: version, SHA256: "sha-" + version, URL: "https://example.test/" + name + "-" + version + ".zip",
		})
	}
	return entry
}

// svcCaller is a signed-in caller as the transport resolves it.
func svcCaller(email string, admin bool) coreaccess.Caller {
	return coreaccess.Caller{Email: email, IsAdmin: admin}
}

// svcAdmin is the administrator every marketplace application is applied as.
var svcAdmin = svcCaller("admin@example.com", true)

// svcApply installs the latest published release of id the way an
// administrator does from the marketplace page: through the signed index, the
// package store, and whatever re-provisioning the release calls for.
func svcApply(t *testing.T, s *service.Service, id, version string) (service.PackageView, error) {
	t.Helper()
	return s.ApplyMarketplace(context.Background(), svcAdmin, id, version)
}

// svcRecordedLifecycleEvent is one lifecycle publication.
type svcRecordedLifecycleEvent struct {
	kind          string
	applicationID string
	instanceID    string
	scope         string
	projectID     string
	ctx           context.Context
}

// svcRecordingPublisher records every lifecycle publication in order.
type svcRecordingPublisher struct {
	mu     sync.Mutex
	events []svcRecordedLifecycleEvent
}

func (p *svcRecordingPublisher) catalog(ctx context.Context, kind, applicationID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, svcRecordedLifecycleEvent{kind: kind, applicationID: applicationID, ctx: ctx})
}

func (p *svcRecordingPublisher) instance(ctx context.Context, kind, applicationID, instanceID, scope, projectID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, svcRecordedLifecycleEvent{
		kind: kind, applicationID: applicationID, instanceID: instanceID,
		scope: scope, projectID: projectID, ctx: ctx,
	})
}

func (p *svcRecordingPublisher) PublishApplicationAdded(ctx context.Context, applicationID string) {
	p.catalog(ctx, "added", applicationID)
}

func (p *svcRecordingPublisher) PublishApplicationUpdated(ctx context.Context, applicationID string) {
	p.catalog(ctx, "updated", applicationID)
}

func (p *svcRecordingPublisher) PublishApplicationDeleted(ctx context.Context, applicationID string) {
	p.catalog(ctx, "deleted", applicationID)
}

func (p *svcRecordingPublisher) PublishApplicationInstalled(ctx context.Context, applicationID, instanceID, scope, projectID string) {
	p.instance(ctx, "installed", applicationID, instanceID, scope, projectID)
}

func (p *svcRecordingPublisher) PublishApplicationUninstalled(ctx context.Context, applicationID, instanceID, scope, projectID string) {
	p.instance(ctx, "uninstalled", applicationID, instanceID, scope, projectID)
}

func (p *svcRecordingPublisher) PublishApplicationStarted(ctx context.Context, applicationID, instanceID, scope, projectID string) {
	p.instance(ctx, "started", applicationID, instanceID, scope, projectID)
}

func (p *svcRecordingPublisher) PublishApplicationStopped(ctx context.Context, applicationID, instanceID, scope, projectID string) {
	p.instance(ctx, "stopped", applicationID, instanceID, scope, projectID)
}

// kinds returns the kinds published so far, in order.
func (p *svcRecordingPublisher) kinds() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	kinds := make([]string, 0, len(p.events))
	for _, event := range p.events {
		kinds = append(kinds, event.kind)
	}
	return kinds
}

// svcErr is a sentinel failure a fake reports.
var svcErr = errors.New("svc: injected failure")

// svcAwaitSignal waits for a closed or signalled channel.
func svcAwaitSignal(t *testing.T, signal <-chan struct{}, description string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", description)
	}
}

// svcAwaitError waits for an operation's result.
func svcAwaitError(t *testing.T, result <-chan error, description string) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", description)
		return nil
	}
}

// svcAssertNotSignaled fails when signal fires within a short grace period.
func svcAssertNotSignaled(t *testing.T, signal <-chan struct{}, description string) {
	t.Helper()
	select {
	case <-signal:
		t.Fatal(description)
	case <-time.After(25 * time.Millisecond):
	}
}

// svcEventually polls check until it holds or five seconds pass.
func svcEventually(t *testing.T, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition did not become true")
}

func (*svcRecordingHost) RemoveApplicationCache(string) error { return nil }
