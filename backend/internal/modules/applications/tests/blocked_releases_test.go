package tests

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/marketplace"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/storage"
)

// hangingMarketplace never answers a request for the block list.
type hangingMarketplace struct{ svcMarketplace }

func (*hangingMarketplace) Blocked(ctx context.Context) ([]applications.BlockedRelease, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

// blockedFeed serves payload as the signed marketplace catalog.
func blockedFeed(t *testing.T, payload string) *marketplace.Client {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string][]byte{"payload": []byte(payload), "signature": ed25519.Sign(private, []byte(payload))})
	}))
	t.Cleanup(server.Close)
	key := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	return marketplace.NewDistribution(server.URL, key, server.Client().Transport)
}

// blockedCopies is one running global and one running project copy of db
// 1.0.0, whose application also ships a backend.
func blockedCopies() (service.Application, *svcFakeStore) {
	application := svcDatabaseApplication("1.0.0")
	application.Backend = &service.ApplicationBackend{}
	return application, &svcFakeStore{
		global:    []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{"p1": {svcInstalledAt("c1", "p1", "1.0.0", applications.StatusRunning)}},
	}
}

// blockedStatus returns the stored status of one copy.
func blockedStatus(t *testing.T, store *svcFakeStore, id string) applications.InstanceStatus {
	t.Helper()
	inst, ok, err := store.Get(context.Background(), id)
	if err != nil || !ok {
		t.Fatalf("copy %s is gone: %v", id, err)
	}
	return inst.Status
}

// blockedStops returns the copies whose container side was stopped.
func blockedStops(installer *svcFailingInstaller) []string {
	installer.mu.Lock()
	defer installer.mu.Unlock()
	ids := []string{}
	for _, spec := range installer.stopped {
		ids = append(ids, spec.Instance.ID)
	}
	slices.Sort(ids)
	return ids
}

// The block list is read even when it is all the payload has to offer, and a
// malformed entry blocks too much rather than disabling the list.
func TestMarketplaceBlockListParsing(t *testing.T) {
	long := strings.Repeat("x", applications.MaxBlockReasonRunes+1)
	for _, testCase := range []struct {
		name, blocked string
		want          []applications.BlockedRelease
	}{
		{"missing", ``, nil},
		{"empty", `,"blocked":[]`, nil},
		{"versions and reason", `,"blocked":[{"id":"app","versions":["1.1.0","1.0.0","1.1.0"],"reason":" Leaks tokens. "}]`,
			[]applications.BlockedRelease{{ID: "app", Versions: []string{"1.0.0", "1.1.0"}, Reason: "Leaks tokens."}}},
		{"every version", `,"blocked":[{"id":"app"},{"id":"other","versions":[]}]`,
			[]applications.BlockedRelease{{ID: "app"}, {ID: "other"}}},
		{"malformed versions widen the block", `,"blocked":[{"id":"app","versions":["1.0.0","../1"],"reason":"r"},{"id":"other","versions":"1.0.0"}]`,
			[]applications.BlockedRelease{{ID: "app", Reason: "r"}, {ID: "other"}}},
		{"an entry without a valid id is skipped", `,"blocked":["app",{"id":7},{"id":"../app"},{"reason":"r"},{"id":"kept","versions":["1"]}]`,
			[]applications.BlockedRelease{{ID: "kept", Versions: []string{"1"}}}},
		{"an unusable reason is dropped", `,"blocked":[{"id":"app","versions":["1"],"reason":"` + long + `"},{"id":"b","versions":["1"],"reason":"a\nb"},{"id":"c","versions":["1"],"reason":4}]`,
			[]applications.BlockedRelease{{ID: "app", Versions: []string{"1"}}, {ID: "b", Versions: []string{"1"}}, {ID: "c", Versions: []string{"1"}}}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			client := blockedFeed(t, `{"format":"remote-binaries/v1","apps":[],"archives":[]`+testCase.blocked+`}`)
			blocked, err := client.Blocked(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			got, _ := json.Marshal(blocked)
			want, _ := json.Marshal(append([]applications.BlockedRelease{}, testCase.want...))
			if string(got) != string(want) {
				t.Fatalf("blocked = %s, want %s", got, want)
			}
			if _, err := client.Entries(t.Context()); err == nil {
				t.Fatal("an index without applications was accepted")
			}
		})
	}
}

// Without a trustworthy list there is an error, so the last one stays in
// force instead of being read as "nothing is blocked".
func TestMarketplaceBlockListRejectsAnUnreadablePayload(t *testing.T) {
	for _, payload := range []string{
		`{"format":"remote-binaries/v1","blocked":{"id":"app"}}`,
		`{"format":"remote-binaries/v2","blocked":[]}`,
		`not json`,
	} {
		if _, err := blockedFeed(t, payload).Blocked(t.Context()); err == nil {
			t.Errorf("accepted %s", payload)
		}
	}
}

func TestBlockedReleaseIsNeitherAddedNorUpdatedTo(t *testing.T) {
	marketplace := &svcMarketplace{
		entries: map[string]service.MarketplaceEntry{"db": svcRelease("db", "1.0.0", "2.0.0"), "fresh": svcRelease("fresh", "1.0.0")},
		blocked: []applications.BlockedRelease{{ID: "db", Versions: []string{"2.0.0"}, Reason: "Leaks tokens."}, {ID: "fresh"}},
	}
	store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)}}
	registry := &svcSingleRegistry{application: svcDatabaseApplication("1.0.0")}
	installer := &svcFailingInstaller{}
	catalog := &svcRecordingCatalog{}
	s := svcMarketplaceService(registry, store, installer, catalog, marketplace)

	if _, err := svcApply(t, s, "db", "2.0.0"); !errors.Is(err, applications.ErrBlocked) || !strings.Contains(err.Error(), "Leaks tokens.") {
		t.Fatalf("update to a blocked release: %v", err)
	}
	if _, err := svcApply(t, s, "fresh", "1.0.0"); !errors.Is(err, applications.ErrBlocked) || !strings.Contains(err.Error(), applications.DefaultBlockReason) {
		t.Fatalf("adding a blocked application: %v", err)
	}
	if len(marketplace.opened) != 0 || len(catalog.uploads) != 0 {
		t.Fatal("a blocked release was downloaded")
	}
	listings, err := s.Marketplace(context.Background())
	if err != nil || len(listings) != 2 {
		t.Fatalf("listings = %+v, %v", listings, err)
	}
	for _, listing := range listings {
		if listing.Blocked == "" || listing.Available || listing.Update {
			t.Errorf("blocked release is on offer: %+v", listing)
		}
	}

	// The installed version is not the blocked one, so its copy is left alone.
	if err := s.EnforceBlockList(context.Background()); err != nil {
		t.Fatal(err)
	}
	if status := blockedStatus(t, store, "g1"); status != applications.StatusRunning || len(blockedStops(installer)) != 0 {
		t.Fatalf("copy of another version: status %s, stopped %v", status, blockedStops(installer))
	}
	// Retrying the current release must not reinstall a copy once it is blocked.
	registry.set(svcDatabaseApplication("2.0.0"))
	if _, err := svcApply(t, s, "db", "2.0.0"); !errors.Is(err, applications.ErrBlocked) || len(svcInstalledIDs(installer)) != 0 {
		t.Fatalf("retry of a blocked release: %v, installed %v", err, svcInstalledIDs(installer))
	}
}

// A block reaches copies that are already running, even when the index no
// longer lists the application. Their data stays, and lifting the block hands
// them back to the administrator.
func TestBlockedCopiesAreStoppedUntilUnblocked(t *testing.T) {
	ctx := context.Background()
	application, store := blockedCopies()
	installer, host, events := &svcFailingInstaller{}, &svcRecordingHost{}, &svcRecordingPublisher{}
	marketplace := &svcMarketplace{entriesErr: svcErr}
	s := service.New(svcMapRegistry{"db": application}, store, installer, &svcStaticProjects{container: "project-container"}, &svcCountingAllocator{},
		service.WithMarketplace(marketplace), service.WithBackendHost(host), service.WithLifecyclePublisher(events))

	if err := s.EnforceBlockList(ctx); err != nil || store.putCount() != 0 {
		t.Fatalf("an empty list changed something: %v", err)
	}
	marketplace.block(applications.BlockedRelease{ID: "db", Versions: []string{"1.0.0"}, Reason: "Leaks tokens."})
	if err := s.EnforceBlockList(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"g1", "c1"} {
		view, _, err := s.Get(ctx, id)
		if err != nil || view.Status != applications.StatusStopped || view.Blocked != "Leaks tokens." || view.Error != "" {
			t.Fatalf("%s = %+v, %v", id, view, err)
		}
		if _, err := s.Start(ctx, id); !errors.Is(err, applications.ErrBlocked) {
			t.Fatalf("start %s: %v", id, err)
		}
	}
	slices.Sort(host.stopped)
	if !slices.Equal(host.stopped, []string{"c1", "g1"}) || !slices.Equal(blockedStops(installer), []string{"c1", "g1"}) {
		t.Fatalf("stopped backends %v, containers %v", host.stopped, blockedStops(installer))
	}
	if !slices.Equal(events.kinds(), []string{"stopped", "stopped"}) {
		t.Fatalf("events = %v", events.kinds())
	}
	if len(host.removed) != 0 || len(installer.uninstalled) != 0 || len(store.deleted) != 0 {
		t.Fatal("blocking deleted data")
	}
	if _, err := s.Install(ctx, service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "p2"}); !errors.Is(err, applications.ErrBlocked) {
		t.Fatalf("install: %v", err)
	}
	if _, err := s.StartInstall(ctx, service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "p2"}); !errors.Is(err, applications.ErrBlocked) {
		t.Fatalf("background install: %v", err)
	}
	if len(svcInstalledIDs(installer)) != 0 || len(host.ensuredIDs()) != 0 {
		t.Fatal("a blocked release was started")
	}

	marketplace.block()
	if err := s.EnforceBlockList(ctx); err != nil {
		t.Fatal(err)
	}
	if view, _, _ := s.Get(ctx, "g1"); view.Status != applications.StatusStopped || view.Blocked != "" {
		t.Fatalf("unblocked copy = %+v", view)
	}
	if view, err := s.Start(ctx, "g1"); err != nil || view.Status != applications.StatusRunning {
		t.Fatalf("start after the block was lifted: %+v, %v", view, err)
	}
}

// Private uploads and base entries did not come from the marketplace, so its
// list says nothing about them, whatever their id.
func TestBlockListIgnoresApplicationsFromElsewhere(t *testing.T) {
	for name, change := range map[string]func(*service.Application){
		"private": func(a *service.Application) { a.Private = true },
		"builtin": func(a *service.Application) { a.Source = applications.SourceBuiltin },
	} {
		t.Run(name, func(t *testing.T) {
			application, store := blockedCopies()
			change(&application)
			marketplaceApplication := svcDatabaseApplication("1.0.0")
			marketplaceApplication.ID = "other"
			installer := &svcFailingInstaller{}
			s := service.New(svcMapRegistry{"db": application, "other": marketplaceApplication}, store, installer, nil, &svcCountingAllocator{},
				service.WithMarketplace(&svcMarketplace{blocked: []applications.BlockedRelease{{ID: "db"}}}))
			if err := s.EnforceBlockList(t.Context()); err != nil {
				t.Fatal(err)
			}
			if blockedStatus(t, store, "g1") != applications.StatusRunning || len(blockedStops(installer)) != 0 {
				t.Fatal("the copy was stopped")
			}
			if _, err := s.Start(t.Context(), "c1"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// The last verified list survives an unreachable marketplace and a restart,
// and the background checks enforce it before they reach the network.
func TestBlockListIsKeptWhenTheMarketplaceIsUnreachable(t *testing.T) {
	ctx := context.Background()
	dataDir := t.TempDir()
	instances, err := storage.New(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := instances.Put(ctx, svcInstalledAt("g1", "", "1.0.0", applications.StatusStopped)); err != nil {
		t.Fatal(err)
	}
	registry := svcMapRegistry{"db": svcDatabaseApplication("1.0.0")}
	installer := &svcFailingInstaller{}
	open := func(client service.Marketplace) *service.Service {
		s, err := service.Open(dataDir, registry, installer, nil, nil, service.WithMarketplace(client))
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	client := &svcMarketplace{blocked: []applications.BlockedRelease{{ID: "db", Versions: []string{"1.0.0"}, Reason: "Leaks tokens."}}}
	first := open(client)
	if err := first.EnforceBlockList(ctx); err != nil {
		t.Fatal(err)
	}
	client.blocked, client.blockedErr = nil, svcErr
	if err := first.EnforceBlockList(ctx); !errors.Is(err, svcErr) {
		t.Fatalf("unreachable marketplace: %v", err)
	}
	if _, err := first.Start(ctx, "g1"); !errors.Is(err, applications.ErrBlocked) {
		t.Fatalf("start while the marketplace is unreachable: %v", err)
	}
	saved, err := storage.NewBlockedStore(dataDir).Load()
	if err != nil || !reflect.DeepEqual(saved, []applications.BlockedRelease{{ID: "db", Versions: []string{"1.0.0"}, Reason: "Leaks tokens."}}) {
		t.Fatalf("saved list = %+v, %v", saved, err)
	}

	if err := instances.Put(ctx, svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)); err != nil {
		t.Fatal(err)
	}
	restarted := open(&hangingMarketplace{})
	restarted.StartBackground(ctx)
	defer restarted.Close()
	svcEventually(t, func() bool {
		view, ok, err := restarted.Get(ctx, "g1")
		return err == nil && ok && view.Status == applications.StatusStopped && view.Blocked == "Leaks tokens."
	})
}

// A damaged saved list must not keep the server from starting. The next
// verified list replaces it.
func TestDamagedSavedBlockListIsReplaced(t *testing.T) {
	dataDir := t.TempDir()
	file := filepath.Join(dataDir, applications.StoreDir, applications.StoreBlockedFile)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := service.Open(dataDir, svcMapRegistry{"db": svcDatabaseApplication("1.0.0")}, nil, nil, nil, service.WithMarketplace(&svcMarketplace{}))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnforceBlockList(t.Context()); err != nil {
		t.Fatal(err)
	}
	if saved, err := storage.NewBlockedStore(dataDir).Load(); err != nil || len(saved) != 0 {
		t.Fatalf("saved list = %+v, %v", saved, err)
	}
}

// A project container that is down is not woken to stop something in it. When
// it starts it brings its enabled services up, so they are stopped again then,
// even though the copy is already recorded as stopped.
func TestBlockedCopyIsStoppedAgainWhenItsProjectContainerStarts(t *testing.T) {
	ctx := context.Background()
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {svcInstalledAt("c1", "p1", "1.0.0", applications.StatusRunning)}}}
	installer := &svcFailingInstaller{}
	projects := &svcRunningProjects{svcStaticProjects: svcStaticProjects{container: "project-p1"}}
	s := service.New(svcMapRegistry{"db": svcDatabaseApplication("1.0.0")}, store, installer, projects, nil,
		service.WithMarketplace(&svcMarketplace{blocked: []applications.BlockedRelease{{ID: "db"}}}))
	if err := s.EnforceBlockList(ctx); err != nil {
		t.Fatal(err)
	}
	s.UpgradeProject(ctx, "p1")
	if blockedStatus(t, store, "c1") != applications.StatusStopped || !slices.Equal(blockedStops(installer), []string{"c1", "c1"}) || len(projects.ensured) != 0 {
		t.Fatalf("status %s, stopped %v, woken %v", blockedStatus(t, store, "c1"), blockedStops(installer), projects.ensured)
	}
}

// Work that brings copies up on its own must not bring a blocked one back.
func TestUpgradesAndRestoresLeaveBlockedCopiesDown(t *testing.T) {
	ctx := context.Background()
	store := &svcFakeStore{
		global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{"p1": {
			svcInstalledAt("running", "p1", "2.0.0", applications.StatusRunning),
			svcInstalledAt("failed", "p1", "1.0.0", applications.StatusError),
		}},
	}
	installer := &svcFailingInstaller{}
	marketplace := &svcMarketplace{blocked: []applications.BlockedRelease{{ID: "db"}}, entries: map[string]service.MarketplaceEntry{}}
	s := svcMarketplaceService(svcMapRegistry{"db": svcDatabaseApplication("2.0.0")}, store, installer, &svcRecordingCatalog{}, marketplace)
	// Reading the marketplace learns of the block without stopping anything yet.
	if _, err := s.Marketplace(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreProject(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if outcomes := append(s.UpgradeOutdated(ctx), s.UpgradeProject(ctx, "p1")...); len(outcomes) != 0 {
		t.Fatalf("upgraded %+v", outcomes)
	}
	if installed := svcInstalledIDs(installer); len(installed) != 0 {
		t.Fatalf("installed %v", installed)
	}
}

// A failed copy may still have its service running. It is stopped without
// turning the failure into an installation, again on every check, so a stop
// that did not work is retried.
func TestBlockListStopsWhatAFailedCopyLeftRunning(t *testing.T) {
	ctx := context.Background()
	store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusError)}}
	installer := &svcFailingInstaller{stopErr: svcErr}
	// The package is already fixed. Only the release the failed upgrade left
	// in the container is blocked.
	s := service.New(svcMapRegistry{"db": svcDatabaseApplication("1.0.1")}, store, installer, nil, nil,
		service.WithMarketplace(&svcMarketplace{blocked: []applications.BlockedRelease{{ID: "db", Versions: []string{"1.0.0"}}}}))
	if err := s.EnforceBlockList(ctx); err != nil || len(blockedStops(installer)) != 0 {
		t.Fatalf("failing stop: %v", err)
	}
	installer.stopErr = nil
	if err := s.EnforceBlockList(ctx); err != nil || !slices.Equal(blockedStops(installer), []string{"g1"}) {
		t.Fatalf("second check stopped %v, %v", blockedStops(installer), err)
	}
	if view, _, _ := s.Get(ctx, "g1"); view.Status != applications.StatusError || view.Blocked != "" {
		t.Fatalf("failed copy = %+v", view)
	}
	if outcomes := s.UpgradeOutdated(ctx); len(outcomes) != 1 || outcomes[0].Error != "" {
		t.Fatalf("the fixed release could not be installed: %+v", outcomes)
	}
}
