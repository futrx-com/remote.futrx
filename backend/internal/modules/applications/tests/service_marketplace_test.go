package tests

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// svcMarketplaceService builds a service whose catalog is registry, whose
// package store is catalog, and whose release index is marketplace.
func svcMarketplaceService(registry service.Registry, store *svcFakeStore, installer service.Installer, catalog service.PackageCatalog, marketplace service.Marketplace) *service.Service {
	return service.New(registry, store, installer, &svcStaticProjects{container: "project-container"}, &svcCountingAllocator{},
		service.WithPackageCatalog(catalog), service.WithMarketplace(marketplace))
}

// The marketplace page lists every published application with what this
// server has of it: not yet added, added at an older release, or added at the
// current release with a copy that still has to catch up.
func TestSvcMarketplaceListsReleasesAgainstTheLocalCatalog(t *testing.T) {
	current := svcDatabaseApplication("2.0.0")
	current.ID, current.Name = "current", "Current"
	older := svcDatabaseApplication("1.0.0")
	older.ID, older.Name = "older", "Older"
	registry := svcMapRegistry{"current": current, "older": older}
	stale := svcInstalledAt("stale", "", "1.0.0", applications.StatusRunning)
	stale.ApplicationID = "current"
	store := &svcFakeStore{global: []applications.Instance{stale, svcInstance("older", "", applications.StatusStopped)}}
	marketplace := &svcMarketplace{entries: map[string]service.MarketplaceEntry{
		"current": svcRelease("Current", "1.0.0", "2.0.0"),
		"older":   svcRelease("Older", "1.0.0", "1.1.0"),
		"fresh":   svcRelease("Fresh", "0.1.0"),
	}}
	s := svcMarketplaceService(registry, store, nil, &svcRecordingCatalog{}, marketplace)

	listings, err := s.Marketplace(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	byID := map[string]service.MarketplaceListing{}
	for _, listing := range listings {
		names = append(names, listing.Name)
		byID[listing.ID] = listing
	}
	if !slices.Equal(names, []string{"Current", "Fresh", "Older"}) {
		t.Fatalf("listings are not sorted by name: %v", names)
	}
	if fresh := byID["fresh"]; !fresh.Available || fresh.Update || fresh.Installed || fresh.Version != "0.1.0" || fresh.LocalVersion != "" {
		t.Fatalf("unadded application = %+v", fresh)
	}
	if older := byID["older"]; older.Available || !older.Update || !older.Installed || older.LocalVersion != "1.0.0" || older.Version != "1.1.0" {
		t.Fatalf("outdated application = %+v", older)
	}
	if current := byID["current"]; current.Available || !current.Update || !current.Installed || current.LocalVersion != "2.0.0" {
		t.Fatalf("current application with a stale copy = %+v", current)
	}
}

func TestSvcMarketplaceReportsWhatItCannotRead(t *testing.T) {
	ctx := context.Background()
	if _, err := service.New(&svcFakeRegistry{}, &svcFakeStore{}, nil, nil, nil).Marketplace(ctx); !errors.Is(err, applications.ErrMarketplaceUnavailable) {
		t.Fatalf("without an index: %v", err)
	}
	broken := &svcMarketplace{entriesErr: svcErr}
	if _, err := svcMarketplaceService(&svcFakeRegistry{}, &svcFakeStore{}, nil, &svcRecordingCatalog{}, broken).Marketplace(ctx); !errors.Is(err, svcErr) {
		t.Fatalf("unreadable index: %v", err)
	}
	unlisted := &svcFakeStore{listAllErr: svcErr}
	if _, err := svcMarketplaceService(&svcFakeRegistry{}, unlisted, nil, &svcRecordingCatalog{}, svcPackageMarketplace("a")).Marketplace(ctx); !errors.Is(err, svcErr) {
		t.Fatalf("unreadable installs: %v", err)
	}
}

// Every input of a download comes from the verified index, and only an
// administrator may apply one; anything else is refused before an archive is
// opened.
func TestSvcApplyMarketplaceRefusals(t *testing.T) {
	ctx := context.Background()
	local := svcDatabaseApplication("1.0.0")
	for _, testCase := range []struct {
		name        string
		caller      bool
		catalog     bool
		marketplace *svcMarketplace
		registry    service.Registry
		id, version string
		want        error
	}{
		{name: "not an administrator", catalog: true, marketplace: svcPackageMarketplace("db"), id: "db", version: "1", want: applications.ErrAdminRequired},
		{name: "no package store", caller: true, marketplace: svcPackageMarketplace("db"), id: "db", version: "1", want: applications.ErrPackagesUnavailable},
		{name: "no index", caller: true, catalog: true, id: "db", version: "1", want: applications.ErrMarketplaceUnavailable},
		{name: "unreadable index", caller: true, catalog: true, marketplace: &svcMarketplace{entriesErr: svcErr}, id: "db", version: "1", want: svcErr},
		{name: "unpublished application", caller: true, catalog: true, marketplace: svcPackageMarketplace("db"), id: "other", version: "1", want: applications.ErrUnknownApplication},
		{name: "superseded release", caller: true, catalog: true, marketplace: &svcMarketplace{entries: map[string]service.MarketplaceEntry{"db": svcRelease("db", "1", "2")}}, id: "db", version: "1", want: applications.ErrInvalidState},
		{name: "no upgrade path", caller: true, catalog: true, registry: svcMapRegistry{"db": local}, marketplace: &svcMarketplace{entries: map[string]service.MarketplaceEntry{"db": svcRelease("db", "0.9.0", "2.0.0")}}, id: "db", version: "2.0.0", want: applications.ErrInvalidState},
		{name: "download fails", caller: true, catalog: true, marketplace: &svcMarketplace{entries: map[string]service.MarketplaceEntry{"db": svcRelease("db", "1")}, openErr: svcErr}, id: "db", version: "1", want: svcErr},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			catalog := &svcRecordingCatalog{}
			var options []service.Option
			if testCase.catalog {
				options = append(options, service.WithPackageCatalog(catalog))
			}
			if testCase.marketplace != nil {
				options = append(options, service.WithMarketplace(testCase.marketplace))
			}
			registry := testCase.registry
			if registry == nil {
				registry = &svcFakeRegistry{}
			}
			s := service.New(registry, &svcFakeStore{}, nil, nil, nil, options...)
			caller := svcCaller("user@example.com", false)
			if testCase.caller {
				caller = svcAdmin
			}
			if _, err := s.ApplyMarketplace(ctx, caller, testCase.id, testCase.version); !errors.Is(err, testCase.want) {
				t.Fatalf("err = %v, want %v", err, testCase.want)
			}
			if len(catalog.uploads) != 0 {
				t.Fatalf("a refused release reached the package store: %+v", catalog.uploads)
			}
		})
	}
}

// Updating to a newer release downloads it, names the releases it supersedes,
// and upgrades the running copies the new version made stale.
func TestSvcApplyMarketplaceUpdatesAnOlderRelease(t *testing.T) {
	registry := &svcSingleRegistry{application: svcDatabaseApplication("1.0.0")}
	next := svcDatabaseApplication("2.0.0")
	catalog := &svcRecordingCatalog{
		pkg:      applications.Package{ID: "db", Version: "2.0.0"},
		stored:   []service.PackageView{{Package: applications.Package{ID: "db", Version: "1.0.0"}}},
		registry: registry, swapTo: &next,
	}
	other := svcInstance("other-app", "", applications.StatusRunning)
	store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning), other}}
	installer := &svcFailingInstaller{}
	marketplace := &svcMarketplace{entries: map[string]service.MarketplaceEntry{"db": svcRelease("db", "0.9.0", "1.0.0", "2.0.0")}}
	s := svcMarketplaceService(registry, store, installer, catalog, marketplace)

	pkg, err := svcApply(t, s, "db", "2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.uploads) != 1 || !slices.Equal(catalog.uploads[0].Predecessors, []string{"0.9.0", "1.0.0"}) {
		t.Fatalf("upload = %+v", catalog.uploads)
	}
	if len(pkg.Upgraded) != 1 || pkg.Upgraded[0].InstanceID != "g1" || pkg.Upgraded[0].To != "2.0.0" {
		t.Fatalf("upgraded = %+v", pkg.Upgraded)
	}
	if got := svcInstalledIDs(installer); !slices.Equal(got, []string{"g1"}) {
		t.Fatalf("reinstalled %v", got)
	}
}

// Applying the release the catalog already serves downloads nothing: it
// retries the copies that have not reached it — running or failed, never
// stopped ones.
func TestSvcApplyMarketplaceRetriesCopiesOfTheCurrentRelease(t *testing.T) {
	application := svcDatabaseApplication("2.0.0")
	registry := &svcSingleRegistry{application: application}
	failed := svcInstalledAt("failed", "", "1.0.0", applications.StatusError)
	failed.Error = "apt-get failed"
	store := &svcFakeStore{global: []applications.Instance{
		svcInstalledAt("running", "", "1.0.0", applications.StatusRunning),
		failed,
		svcInstalledAt("stopped", "", "1.0.0", applications.StatusStopped),
		svcInstalledAt("current", "", "2.0.0", applications.StatusRunning),
	}}
	installer := &svcFailingInstaller{}
	catalog := &svcRecordingCatalog{}
	marketplace := &svcMarketplace{entries: map[string]service.MarketplaceEntry{"db": svcRelease("db", "1.0.0", "2.0.0")}}
	s := svcMarketplaceService(registry, store, installer, catalog, marketplace)

	pkg, err := svcApply(t, s, "db", "2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if pkg.ID != "db" || pkg.Version != "2.0.0" || len(pkg.Upgraded) != 2 {
		t.Fatalf("retry = %+v", pkg)
	}
	if got := svcInstalledIDs(installer); !slices.Equal(got, []string{"running", "failed"}) {
		t.Fatalf("reinstalled %v, want the running and failed copies", got)
	}
	if len(catalog.uploads) != 0 || len(marketplace.opened) != 0 {
		t.Fatal("a retry downloaded the release again")
	}
	if stored, _, _ := store.Get(context.Background(), "failed"); stored.Status != applications.StatusRunning || stored.ApplicationVersion != "2.0.0" {
		t.Fatalf("retried copy = %+v", stored)
	}

	store.listAllErr = svcErr
	if _, err := svcApply(t, s, "db", "2.0.0"); !errors.Is(err, svcErr) {
		t.Fatalf("retry with unreadable installs: %v", err)
	}
}

func TestMarketplaceDefersProjectCopiesWithoutStartingWorkspaces(t *testing.T) {
	registry := &svcSingleRegistry{application: svcDatabaseApplication("1.0.0")}
	next := svcDatabaseApplication("2.0.0")
	catalog := &svcRecordingCatalog{
		pkg:      applications.Package{ID: "db", Version: "2.0.0"},
		stored:   []service.PackageView{{Package: applications.Package{ID: "db", Version: "1.0.0"}}},
		registry: registry, swapTo: &next,
	}
	marketplace := &svcMarketplace{entries: map[string]service.MarketplaceEntry{"db": svcRelease("db", "1.0.0", "2.0.0")}}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{
		"broken": {svcInstalledAt("a", "broken", "1.0.0", applications.StatusRunning)},
		"idle":   {svcInstalledAt("b", "idle", "1.0.0", applications.StatusRunning)},
		"ready":  {svcInstalledAt("c", "ready", "1.0.0", applications.StatusRunning)},
	}}
	projects := &svcRunningProjects{
		up:       map[string]bool{"ready": true},
		readyErr: map[string]error{"broken": fmt.Errorf("%w: private setup output", project.ErrSetupFailed)},
	}
	installer := &svcFailingInstaller{}
	s := service.New(registry, store, installer, projects, &svcCountingAllocator{}, service.WithPackageCatalog(catalog), service.WithMarketplace(marketplace))
	for attempt := 0; attempt < 2; attempt++ {
		pkg, err := svcApply(t, s, "db", "2.0.0")
		if err != nil || len(pkg.Upgraded) != 2-attempt {
			t.Fatalf("attempt %d: %+v, %v", attempt, pkg, err)
		}
		var message string
		for _, outcome := range pkg.Upgraded {
			if outcome.ProjectID == "broken" {
				message = outcome.Error
			}
		}
		if !strings.Contains(message, "project-broken") || !strings.Contains(message, "setup.sh") || strings.Contains(message, "private setup output") {
			t.Fatalf("setup message = %q", message)
		}
		if got := svcInstalledIDs(installer); !slices.Equal(got, []string{"c"}) || len(projects.ensured) != 0 {
			t.Fatalf("installs = %v, starts = %v", got, projects.ensured)
		}
	}
	for _, id := range []string{"a", "b"} {
		if inst, _, _ := store.Get(t.Context(), id); inst.Status != applications.StatusRunning || inst.ApplicationVersion != "1.0.0" || inst.Error != "" {
			t.Fatalf("deferred copy changed: %+v", inst)
		}
	}
	if list, err := s.Marketplace(t.Context()); err != nil || len(list) != 1 || list[0].Update {
		t.Fatalf("offered a retry for an unavailable project: %+v, %v", list, err)
	}
	delete(projects.readyErr, "broken")
	projects.up["broken"] = true
	if list, err := s.Marketplace(t.Context()); err != nil || len(list) != 1 || !list[0].Update {
		t.Fatalf("missing retry for a ready project: %+v, %v", list, err)
	}
	s.ProjectReady(t.Context(), "broken", false)
	defer s.ProjectStopping("broken")
	svcEventually(t, func() bool {
		inst, _, _ := store.Get(t.Context(), "a")
		return inst.ApplicationVersion == "2.0.0" && inst.Status == applications.StatusRunning
	})
	if len(catalog.uploads) != 1 || !slices.Equal(svcInstalledIDs(installer), []string{"c", "a"}) {
		t.Fatalf("uploads = %d, installs = %v", len(catalog.uploads), svcInstalledIDs(installer))
	}
}
