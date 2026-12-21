package tests

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/transport"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// The transport tests drive the module's HTTP API through its exported
// routes: RegisterRoutes, HandleProject, WebHandler, and NewAgentHandler.
// Callers are attached the way the auth middleware attaches them, and the
// service is built on the in-memory fakes below.

const (
	httpAdmin   = "admin@example.test"
	httpMember  = "member@example.test"
	httpOther   = "other@example.test"
	httpRemoved = "removed@example.test"
)

// httpRegistry is an in-memory application catalog with UI assets.
type httpRegistry struct {
	mu           sync.Mutex
	applications []service.Application
	assets       map[string][]byte
}

func httpNewRegistry(apps ...service.Application) *httpRegistry {
	return &httpRegistry{applications: apps, assets: map[string][]byte{}}
}

func (r *httpRegistry) List() []service.Application {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]service.Application(nil), r.applications...)
}

func (r *httpRegistry) Get(id string) (service.Application, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, application := range r.applications {
		if application.ID == id {
			return application, true
		}
	}
	return service.Application{}, false
}

func (r *httpRegistry) UIAsset(applicationID, assetPath string) ([]byte, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	data, ok := r.assets[applicationID+"/"+assetPath]
	return data, ok
}

// setAsset stores one ui/ file of an application.
func (r *httpRegistry) setAsset(applicationID, assetPath string, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.assets[applicationID+"/"+assetPath] = data
}

// update changes the catalog entry of id in place.
func (r *httpRegistry) update(id string, change func(*service.Application)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.applications {
		if r.applications[i].ID == id {
			change(&r.applications[i])
		}
	}
}

// httpVanished makes a hooked Get report the instance as missing.
var httpVanished = errors.New("instance vanished")

// httpStore is an in-memory service.Store whose reads can be made to fail.
type httpStore struct {
	mu        sync.Mutex
	instances map[string]applications.Instance
	gets      int
	// getHook, when set, is asked before every Get with its 1-based call
	// number: a non-nil error fails that Get, httpVanished reports not found.
	getHook func(call int) error
	// listErr fails every List call.
	listErr error
}

func httpNewStore(instances ...applications.Instance) *httpStore {
	store := &httpStore{instances: map[string]applications.Instance{}}
	for _, instance := range instances {
		store.instances[instance.ID] = instance
	}
	return store
}

func (s *httpStore) list(keep func(applications.Instance) bool) ([]applications.Instance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}
	var out []applications.Instance
	for _, instance := range s.instances {
		if keep(instance) {
			out = append(out, instance)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *httpStore) ListGlobal(context.Context) ([]applications.Instance, error) {
	return s.list(func(instance applications.Instance) bool { return instance.Scope == applications.ScopeGlobal })
}

func (s *httpStore) ListProject(_ context.Context, projectID string) ([]applications.Instance, error) {
	return s.list(func(instance applications.Instance) bool {
		return instance.Scope == applications.ScopeProject && instance.ProjectID == projectID
	})
}

func (s *httpStore) ListAll(context.Context) ([]applications.Instance, error) {
	return s.list(func(applications.Instance) bool { return true })
}

func (s *httpStore) Get(_ context.Context, id string) (applications.Instance, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gets++
	if s.getHook != nil {
		if err := s.getHook(s.gets); errors.Is(err, httpVanished) {
			return applications.Instance{}, false, nil
		} else if err != nil {
			return applications.Instance{}, false, err
		}
	}
	instance, ok := s.instances[id]
	return instance, ok, nil
}

func (s *httpStore) Put(_ context.Context, instance applications.Instance) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.instances[instance.ID] = instance
	return nil
}

func (s *httpStore) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.instances, id)
	return nil
}

// failGet fails (or hides the instance on) the Get calls from the next one on
// for which fail returns true, counted from 1 again.
func (s *httpStore) failGet(fail func(call int) bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gets = 0
	s.getHook = func(call int) error {
		if fail(call) {
			return err
		}
		return nil
	}
}

// withoutHooks makes every read succeed again.
func (s *httpStore) withoutHooks() *httpStore {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.getHook, s.listErr = nil, nil
	return s
}

// failLists fails every List call with err.
func (s *httpStore) failLists(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listErr = err
}

// instance returns the stored record of id.
func (s *httpStore) instance(id string) (applications.Instance, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	instance, ok := s.instances[id]
	return instance, ok
}

// httpBackendHost records what the service asks of application backends.
type httpBackendHost struct {
	mu       sync.Mutex
	ensured  []api.Instance
	calls    []api.Request
	response api.Response
	err      error
}

func (h *httpBackendHost) Ensure(_ context.Context, instance api.Instance) (api.Descriptor, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensured = append(h.ensured, instance)
	return api.Descriptor{Name: instance.ApplicationName, APIVersion: 1}, h.err
}

func (h *httpBackendHost) Call(_ context.Context, _ api.Instance, request api.Request) (api.Response, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, request)
	return h.response, h.err
}

func (*httpBackendHost) Notify(context.Context, api.Instance, api.Event) error { return nil }
func (*httpBackendHost) Stop(context.Context, string) error                    { return nil }
func (*httpBackendHost) Remove(context.Context, string) error                  { return nil }
func (*httpBackendHost) InvalidateApplication(string)                          {}

// reset forgets what was recorded.
func (h *httpBackendHost) reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensured, h.calls = nil, nil
}

// seen returns how many describes and calls reached the host, and the last
// call.
func (h *httpBackendHost) seen() (ensured, called int, last api.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.calls) > 0 {
		last = h.calls[len(h.calls)-1]
	}
	return len(h.ensured), len(h.calls), last
}

// httpInstaller is a container runtime that does what it is told.
type httpInstaller struct {
	mu      sync.Mutex
	exposed []service.InstallSpec
}

func (*httpInstaller) Install(context.Context, service.InstallSpec) error   { return nil }
func (*httpInstaller) Start(context.Context, service.InstallSpec) error     { return nil }
func (*httpInstaller) Stop(context.Context, service.InstallSpec) error      { return nil }
func (*httpInstaller) Uninstall(context.Context, service.InstallSpec) error { return nil }
func (i *httpInstaller) Expose(_ context.Context, spec service.InstallSpec) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.exposed = append(i.exposed, spec)
	return nil
}

// httpAccounts registers everyone except httpRemoved and makes httpAdmin the
// administrator.
type httpAccounts struct {
	adminErr error
}

func (a *httpAccounts) IsRegistered(_ context.Context, email string) (bool, error) {
	return email != httpRemoved, nil
}

func (a *httpAccounts) IsAdmin(_ context.Context, email string) (bool, error) {
	return email == httpAdmin, a.adminErr
}

// httpProjects shows every project to an administrator and to the members
// listed, and nothing to anyone else.
type httpProjects struct {
	mu       sync.Mutex
	projects []project.Meta
	members  map[string]bool
	err      error
}

func (p *httpProjects) ListVisible(_ context.Context, email string, isAdmin bool) ([]project.Meta, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return nil, p.err
	}
	if isAdmin || p.members[email] {
		return append([]project.Meta(nil), p.projects...), nil
	}
	return nil, nil
}

// httpPolicy answers workspace access checks with err once an actor is
// present, recording every check.
type httpPolicy struct {
	mu     sync.Mutex
	err    error
	checks []coreaccess.Check
}

func (p *httpPolicy) Require(ctx context.Context, check coreaccess.Check) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.checks = append(p.checks, check)
	if _, ok := coreaccess.ActorFromContext(ctx); !ok {
		return coreaccess.ErrActorRequired
	}
	return p.err
}

func (p *httpPolicy) set(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.err = err
}

// httpPackages supplies a package catalog for transport tests.
type httpPackages struct {
	mu        sync.Mutex
	packages  []service.PackageView
	removed   []string
	removeErr error
}

func (p *httpPackages) Packages() []service.PackageView {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]service.PackageView(nil), p.packages...)
}

func (*httpPackages) AddPackage(applications.PackageUpload) (applications.PackageMutation, error) {
	return applications.PackageMutation{}, applications.ErrPackageInvalid
}

func (p *httpPackages) RemovePackage(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.removed = append(p.removed, id)
	return p.removeErr
}

// httpMarketplace is a release index.
type httpMarketplace struct {
	entries map[string]service.MarketplaceEntry
	blocked []applications.BlockedRelease
	err     error
}

func (m *httpMarketplace) Entries(context.Context) (map[string]service.MarketplaceEntry, error) {
	return m.entries, m.err
}

func (m *httpMarketplace) Blocked(context.Context) ([]applications.BlockedRelease, error) {
	return m.blocked, m.err
}

func (*httpMarketplace) OpenArchive(context.Context, service.MarketplaceRelease) (service.MarketplaceArchive, error) {
	return service.MarketplaceArchive{}, errors.New("no downloads in tests")
}

// httpAs attaches caller the way the auth middleware does: the caller for the
// handlers and the actor for permission checks.
func httpAs(r *http.Request, email string, isAdmin bool) *http.Request {
	if email == "" {
		return r
	}
	ctx := coretransport.WithCaller(r.Context(), coreaccess.Caller{Email: email, Sub: email, IsAdmin: isAdmin})
	return r.WithContext(coreaccess.ContextWithActor(ctx, coreaccess.UserActor(email)))
}

// httpRequest builds a request as caller; an empty email is anonymous.
func httpRequest(method, target, body, email string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	return httpAs(httptest.NewRequest(method, target, reader), email, email == httpAdmin)
}

// httpMux mounts h's global routes.
func httpMux(h *transport.Handler) *http.ServeMux {
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	return mux
}

// httpServe sends r through handler.
func httpServe(handler http.Handler, r *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, r)
	return recorder
}

// httpServeProject delivers r to HandleProject the way the project handler
// does: it splits /api/projects/{id}/applications[/...] and passes the parts.
func httpServeProject(h *transport.Handler, r *http.Request) *httptest.ResponseRecorder {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/api/projects/"), "/", 3)
	recorder := httptest.NewRecorder()
	h.HandleProject(recorder, r, parts[0], parts)
	return recorder
}

// webDialer returns a transport that connects every request to server,
// recording the address the proxy asked for.
func webDialer(server *httptest.Server, addrs chan<- string) http.RoundTripper {
	target := strings.TrimPrefix(server.URL, "http://")
	return &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addrs != nil {
			select {
			case addrs <- addr:
			default:
			}
		}
		return (&net.Dialer{}).DialContext(ctx, network, target)
	}}
}

// httpCheckStatus fails t unless recorder answered want.
func httpCheckStatus(t *testing.T, label string, recorder *httptest.ResponseRecorder, want int) {
	t.Helper()
	if recorder.Code != want {
		t.Errorf("%s: status = %d, want %d: %s", label, recorder.Code, want, recorder.Body)
	}
}

func (*httpBackendHost) RemoveApplicationCache(string) error { return nil }
