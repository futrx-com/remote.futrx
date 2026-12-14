package tests

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// syncRegistry is a catalog whose applications a test changes the way a
// package store does: the registry view swaps before the call returns.
type syncRegistry struct {
	mu   sync.Mutex
	apps map[string]service.Application
}

func (r *syncRegistry) List() []service.Application {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := make([]service.Application, 0, len(r.apps))
	for _, application := range r.apps {
		list = append(list, application)
	}
	return list
}

func (r *syncRegistry) Get(id string) (service.Application, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	application, ok := r.apps[id]
	return application, ok
}

func (*syncRegistry) UIAsset(string, string) ([]byte, bool) { return nil, false }

func (r *syncRegistry) put(application service.Application) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.apps == nil {
		r.apps = map[string]service.Application{}
	}
	r.apps[application.ID] = application
}

func (r *syncRegistry) drop(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.apps, id)
}

// syncCatalog is a package store over a syncRegistry. Each AddPackage installs
// `next`; RemovePackage drops the id.
type syncCatalog struct {
	registry  *syncRegistry
	next      service.Application
	removeErr error
	// addErr is returned after the catalog already changed, as a reload failure is.
	addErr error
}

func (c *syncCatalog) Packages() []service.PackageView { return nil }

func (c *syncCatalog) AddPackage(upload applications.PackageUpload) (applications.PackageMutation, error) {
	next := c.next
	if next.ID == "" {
		next = syncApp(upload.ReleaseID, "go")
	}
	c.registry.put(next)
	if c.addErr != nil {
		return applications.PackageMutation{}, c.addErr
	}
	return applications.PackageMutation{Package: applications.Package{ID: next.ID}}, nil
}

func (c *syncCatalog) RemovePackage(id string) error {
	if c.removeErr != nil {
		return c.removeErr
	}
	c.registry.drop(id)
	return nil
}

// permissionSink is the fake access registry: it keeps the last full set.
type permissionSink struct {
	mu    sync.Mutex
	last  []coreaccess.Definition
	calls int
	err   error
	// delay is the unit of the uneven pause between receiving a listing and
	// storing it.
	delay time.Duration
}

func (s *permissionSink) ReplaceApplicationDefinitions(definitions []coreaccess.Definition) error {
	s.mu.Lock()
	s.calls++
	// Uneven delays let a slow, older call finish after a fast, newer one.
	wait := s.delay * time.Duration((s.calls*7)%5)
	s.mu.Unlock()
	time.Sleep(wait)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.last = definitions
	return nil
}

func (s *permissionSink) keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := []string{}
	for _, definition := range s.last {
		keys = append(keys, string(definition.Key))
	}
	return keys
}

type auditLog struct {
	mu      sync.Mutex
	entries []coreaudit.Entry
}

func (a *auditLog) Record(_ context.Context, entry coreaudit.Entry) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, entry)
}

func syncApp(id string, actions ...string) service.Application {
	application := permissionApp()
	application.ID = id
	application.Permissions = nil
	for _, action := range actions {
		application.Permissions = append(application.Permissions, service.ApplicationPermission{
			Action: action, Description: "Do " + action + ".", Scope: "project",
		})
	}
	return application
}

func syncMarketplace() *svcMarketplace {
	entries := map[string]service.MarketplaceEntry{"uploaded-app": svcRelease("uploaded-app", "1", "2", "3")}
	for i := 0; i < 24; i++ {
		id := fmt.Sprintf("app-%d", i)
		entries[id] = svcRelease(id, "3")
	}
	return &svcMarketplace{entries: entries}
}

func syncService(registry *syncRegistry, catalog *syncCatalog, sink service.ApplicationPermissionRegistry, audit coreaudit.Recorder) *service.Service {
	options := []service.Option{
		service.WithPackageCatalog(catalog),
		service.WithMarketplace(syncMarketplace()),
		service.WithAudit(audit),
	}
	if sink != nil {
		options = append(options, service.WithPermissionRegistry(sink))
	}
	return service.New(registry, &svcFakeStore{}, nil, nil, nil, options...)
}

func TestCatalogChangesReplaceTheFullPermissionSet(t *testing.T) {
	registry := &syncRegistry{}
	registry.put(syncApp("other", "view"))
	catalog := &syncCatalog{registry: registry, next: syncApp("uploaded-app", "export")}
	sink := &permissionSink{}
	audit := &auditLog{}
	s := syncService(registry, catalog, sink, audit)

	// A new package adds its keys beside the keys of the applications already there.
	if _, err := svcApply(t, s, "uploaded-app", "3"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"app.other.view", "app.uploaded-app.export"}; !reflect.DeepEqual(sink.keys(), want) {
		t.Fatalf("after store = %v, want %v", sink.keys(), want)
	}

	// An update with different actions replaces the old ones.
	catalog.next = syncApp("uploaded-app", "export", "purge")
	if _, err := svcApply(t, s, "uploaded-app", "3"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"app.other.view", "app.uploaded-app.export", "app.uploaded-app.purge"}; !reflect.DeepEqual(sink.keys(), want) {
		t.Fatalf("after update = %v, want %v", sink.keys(), want)
	}
	catalog.next = syncApp("uploaded-app", "purge")
	if _, err := svcApply(t, s, "uploaded-app", "3"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"app.other.view", "app.uploaded-app.purge"}; !reflect.DeepEqual(sink.keys(), want) {
		t.Fatalf("after shrinking update = %v, want %v", sink.keys(), want)
	}

	// Removal clears the package's keys and keeps the others.
	if _, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{ID: "uploaded-app"}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"app.other.view"}; !reflect.DeepEqual(sink.keys(), want) {
		t.Fatalf("after removal = %v, want %v", sink.keys(), want)
	}

	// Only changes to the set of keys are audited, once per application.
	var got []string
	for _, entry := range audit.entries {
		if entry.Action != coreaudit.ActionApplicationPermissionsReplaced || !entry.OK || entry.Target.ID != "uploaded-app" {
			t.Fatalf("unexpected audit entry %+v", entry)
		}
		got = append(got, fmt.Sprintf("+%v -%v =%v", entry.Meta["added"], entry.Meta["removed"], entry.Meta["keys"]))
	}
	if want := []string{"+1 -0 =1", "+1 -0 =2", "+0 -1 =1", "+0 -1 =0"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("audit = %v, want %v", got, want)
	}
}

func TestUnchangedKeysAreNotAudited(t *testing.T) {
	registry := &syncRegistry{}
	registry.put(syncApp("uploaded-app", "export"))
	catalog := &syncCatalog{registry: registry, next: syncApp("uploaded-app", "export")}
	audit := &auditLog{}
	s := syncService(registry, catalog, &permissionSink{}, audit)
	if _, err := svcApply(t, s, "uploaded-app", "3"); err != nil {
		t.Fatal(err)
	}
	if len(audit.entries) != 0 {
		t.Fatalf("audit = %+v, want none", audit.entries)
	}
}

func TestPermissionRegistryIsOptional(t *testing.T) {
	registry := &syncRegistry{}
	catalog := &syncCatalog{registry: registry, next: syncApp("uploaded-app", "export")}
	s := syncService(registry, catalog, nil, nil)
	if _, err := svcApply(t, s, "uploaded-app", "3"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{ID: "uploaded-app"}); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrationFailureIsAuditedAndKeepsThePackage(t *testing.T) {
	registry := &syncRegistry{}
	catalog := &syncCatalog{registry: registry, next: syncApp("uploaded-app", "export")}
	sink := &permissionSink{err: errors.New("registry refused")}
	audit := &auditLog{}
	s := syncService(registry, catalog, sink, audit)

	if _, err := svcApply(t, s, "uploaded-app", "3"); err != nil {
		t.Fatalf("a registration failure failed the package change: %v", err)
	}
	if _, ok := registry.Get("uploaded-app"); !ok {
		t.Fatal("the package was rolled back")
	}
	if len(audit.entries) != 1 {
		t.Fatalf("audit = %+v", audit.entries)
	}
	if entry := audit.entries[0]; entry.OK || entry.Error != "registry refused" ||
		entry.Action != coreaudit.ActionApplicationPermissionsReplaced || entry.Target.ID != "uploaded-app" {
		t.Fatalf("entry = %+v", entry)
	}

	// The next change retries the whole set.
	sink.mu.Lock()
	sink.err = nil
	sink.mu.Unlock()
	if _, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{ID: "uploaded-app"}); err != nil {
		t.Fatal(err)
	}
	if len(sink.keys()) != 0 {
		t.Fatalf("keys = %v", sink.keys())
	}
}

func TestFailedRemovalKeepsTheOverlayEqualToTheCatalog(t *testing.T) {
	registry := &syncRegistry{}
	registry.put(syncApp("uploaded-app", "export"))
	catalog := &syncCatalog{registry: registry, removeErr: errors.New("disk")}
	sink := &permissionSink{}
	audit := &auditLog{}
	s := syncService(registry, catalog, sink, audit)
	if _, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{ID: "uploaded-app"}); err == nil {
		t.Fatal("removal succeeded")
	}
	if want := []string{"app.uploaded-app.export"}; !reflect.DeepEqual(sink.keys(), want) {
		t.Fatalf("overlay = %v, want %v", sink.keys(), want)
	}
	if len(audit.entries) != 0 {
		t.Fatalf("audit = %+v, want none", audit.entries)
	}
}

// Concurrent catalog changes must leave the overlay equal to the final
// catalog, never an older listing.
func TestConcurrentCatalogChangesLeaveTheFinalOverlay(t *testing.T) {
	registry := &syncRegistry{}
	sink := &permissionSink{delay: time.Millisecond}
	s := syncService(registry, &syncCatalog{registry: registry}, sink, nil)

	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := fmt.Sprintf("app-%d", i)
			if _, err := svcApply(t, s, id, "3"); err != nil {
				t.Error(err)
			}
			if i%2 == 0 {
				if _, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{ID: id}); err != nil {
					t.Error(err)
				}
			}
		}(i)
	}
	wg.Wait()

	want := []string{}
	for _, definition := range service.PermissionDefinitions(registry.List()) {
		want = append(want, string(definition.Key))
	}
	if len(want) != 12 {
		t.Fatalf("final catalog declares %d keys, want 12", len(want))
	}
	if got := sink.keys(); !reflect.DeepEqual(got, want) {
		t.Fatalf("overlay = %v, want %v", got, want)
	}
}

// AddPackage reloads the catalog before it can report a failure, so a failed
// store may already have changed what the catalog declares.
func TestFailedStoreStillBringsTheOverlayInStepWithTheCatalog(t *testing.T) {
	registry := &syncRegistry{}
	registry.put(syncApp("uploaded-app", "old"))
	catalog := &syncCatalog{registry: registry, next: syncApp("uploaded-app", "fresh"), addErr: errors.New("invalid package")}
	sink := &permissionSink{}
	s := syncService(registry, catalog, sink, nil)
	if _, err := svcApply(t, s, "uploaded-app", "3"); err == nil {
		t.Fatal("store succeeded")
	}
	if want := []string{"app.uploaded-app.fresh"}; !reflect.DeepEqual(sink.keys(), want) {
		t.Fatalf("overlay = %v, want %v", sink.keys(), want)
	}
}
