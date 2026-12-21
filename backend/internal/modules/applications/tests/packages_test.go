package tests

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// svcPackageService wires a fake marketplace release to the supplied package
// catalog. Tests use ApplyMarketplace to store the release.
func svcPackageService(store *svcFakeStore, catalog service.PackageCatalog, host service.BackendHost) *service.Service {
	return service.New(
		&svcFakeRegistry{},
		store,
		nil,
		nil,
		nil,
		service.WithPackageCatalog(catalog),
		service.WithBackendHost(host),
		service.WithMarketplace(svcPackageMarketplace("uploaded-app")),
	)
}

func TestStorePackageStoresTheArchive(t *testing.T) {
	catalog := &svcRecordingCatalog{}
	marketplace := svcPackageMarketplace("uploaded-app")
	s := service.New(
		&svcFakeRegistry{}, &svcFakeStore{}, nil, nil, nil,
		service.WithPackageCatalog(catalog),
		service.WithMarketplace(marketplace),
	)

	pkg, err := svcApply(t, s, "uploaded-app", "1")
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if pkg.ID != "uploaded-app" {
		t.Fatalf("package = %+v", pkg)
	}
	if len(catalog.uploads) != 1 || catalog.uploads[0].Actor != "admin@example.com" {
		t.Fatalf("upload not forwarded intact: %+v", catalog.uploads)
	}
	// The archive is the release the signed index names, checked against its
	// digest, and closed once the store is done with it.
	upload := catalog.uploads[0]
	if catalog.archives[0] != "PK\x03\x04" || upload.ExpectedSHA256 != "sha-1" ||
		upload.ReleaseID != "uploaded-app" || upload.ReleaseVersion != "1" || upload.Filename != "uploaded-app-1.zip" {
		t.Fatalf("upload = %+v archive = %q", upload, catalog.archives[0])
	}
	if marketplace.closedCount() != 1 {
		t.Fatalf("release archive closed %d times, want 1", marketplace.closedCount())
	}
}

// The service hands every release archive to the package store, which refuses
// an empty one. The refusal reaches the caller and nothing is announced.
func TestStorePackageRejectsAnEmptyArchive(t *testing.T) {
	empty := ""
	publisher := &svcRecordingPublisher{}
	marketplace := svcPackageMarketplace("uploaded-app")
	marketplace.archive = &empty
	s := service.New(
		&svcFakeRegistry{}, &svcFakeStore{}, nil, nil, nil,
		service.WithPackageCatalog(&svcRecordingCatalog{}),
		service.WithMarketplace(marketplace),
		service.WithLifecyclePublisher(publisher),
	)
	if _, err := svcApply(t, s, "uploaded-app", "1"); !errors.Is(err, applications.ErrPackageInvalid) {
		t.Fatalf("err = %v, want %v", err, applications.ErrPackageInvalid)
	}
	if len(publisher.events) != 0 {
		t.Fatalf("a refused package was announced: %+v", publisher.events)
	}
}

// Replacing a package invalidates the application as one host operation. It
// must not depend on enumerating persisted instances: a process may be in the
// middle of launching, and a store read can fail after the catalog already
// committed the replacement.
func TestStorePackageInvalidatesBackendsOfTheReplacedApplication(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{svcInstance("uploaded-app", "", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{
			"p1": {svcInstance("uploaded-app", "p1", applications.StatusRunning)},
			"p2": {svcInstance("other-app", "p2", applications.StatusRunning)},
		},
	}
	host := &svcRecordingHost{}
	catalog := &svcRecordingCatalog{stored: []service.PackageView{{Package: applications.Package{
		ID: "uploaded-app", Name: "Uploaded App",
	}}}}
	s := svcPackageService(store, catalog, host)

	if _, err := svcApply(t, s, "uploaded-app", "1"); err != nil {
		t.Fatalf("upload: %v", err)
	}
	if len(host.invalidated) != 1 || host.invalidated[0] != "uploaded-app" {
		t.Fatalf("invalidated = %v, want [uploaded-app]", host.invalidated)
	}
	if len(host.stopped) != 0 {
		t.Fatalf("package replacement stopped instances one by one: %v", host.stopped)
	}
}

func TestStorePackageInvalidatesBeforeAListAllFailure(t *testing.T) {
	store := &svcFakeStore{listAllErr: errors.New("store unavailable")}
	host := &svcRecordingHost{}
	catalog := &svcRecordingCatalog{stored: []service.PackageView{{Package: applications.Package{
		ID: "uploaded-app", Name: "Uploaded App",
	}}}}
	s := svcPackageService(store, catalog, host)

	pkg, err := svcApply(t, s, "uploaded-app", "1")
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if pkg.ID != "uploaded-app" {
		t.Fatalf("package = %+v", pkg)
	}
	if len(host.invalidated) != 1 || host.invalidated[0] != "uploaded-app" {
		t.Fatalf("invalidated = %v, want [uploaded-app]", host.invalidated)
	}
}

// Removing a package whose application is still installed would leave that
// instance pointing at a catalog entry that no longer exists.
func TestRemovePackageRefusesWhileTheApplicationIsInstalled(t *testing.T) {
	for _, testCase := range []struct {
		name  string
		where string
		store *svcFakeStore
	}{
		{
			name:  "global",
			where: "globally",
			store: &svcFakeStore{global: []applications.Instance{svcInstance("uploaded-app", "", applications.StatusRunning)}},
		},
		{
			name:  "project",
			where: "in project p1",
			store: &svcFakeStore{byProject: map[string][]applications.Instance{
				"p1": {svcInstance("uploaded-app", "p1", applications.StatusStopped)},
			}},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			catalog := &svcRecordingCatalog{}
			s := svcPackageService(testCase.store, catalog, nil)

			_, err := s.RemovePackage(
				context.Background(), service.RemovePackageRequest{ID: "uploaded-app"})
			if !errors.Is(err, applications.ErrPackageInUse) {
				t.Fatalf("err = %v, want %v", err, applications.ErrPackageInUse)
			}
			// The refusal names where it is installed, so the caller can act on
			// it instead of hunting through every project.
			if !strings.Contains(err.Error(), testCase.where) {
				t.Fatalf("error %q does not say where it is installed", err)
			}
			if len(catalog.removed) != 0 {
				t.Fatalf("the package was removed anyway: %v", catalog.removed)
			}
		})
	}
}

func TestRemovePackageDeletesItWhenNothingUsesIt(t *testing.T) {
	catalog := &svcRecordingCatalog{}
	store := &svcFakeStore{global: []applications.Instance{svcInstance("other-app", "", applications.StatusRunning)}}
	s := svcPackageService(store, catalog, nil)

	if _, err := s.RemovePackage(
		context.Background(), service.RemovePackageRequest{ID: "uploaded-app"},
	); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(catalog.removed) != 1 || catalog.removed[0] != "uploaded-app" {
		t.Fatalf("removed = %v", catalog.removed)
	}
}

// A service without a package store must report that package management is
// unavailable.
func TestPackageRoutesReportUnavailableWithoutAStore(t *testing.T) {
	s := service.New(&svcFakeRegistry{}, &svcFakeStore{}, nil, nil, nil,
		service.WithMarketplace(svcPackageMarketplace("uploaded-app")))
	ctx := context.Background()

	if _, err := s.Packages(ctx); !errors.Is(err, applications.ErrPackagesUnavailable) {
		t.Fatalf("Packages err = %v", err)
	}
	if _, err := svcApply(t, s, "uploaded-app", "1"); !errors.Is(
		err, applications.ErrPackagesUnavailable,
	) {
		t.Fatalf("ApplyMarketplace err = %v", err)
	}
	if _, err := s.RemovePackage(ctx, service.RemovePackageRequest{ID: "x"}); !errors.Is(
		err, applications.ErrPackagesUnavailable,
	) {
		t.Fatalf("RemovePackage err = %v", err)
	}
}

func TestPackagesListsWhatTheStoreHolds(t *testing.T) {
	catalog := &svcRecordingCatalog{stored: []service.PackageView{{Package: applications.Package{ID: "a"}}, {Package: applications.Package{ID: "b"}, Error: "broken"}}}
	s := svcPackageService(&svcFakeStore{}, catalog, nil)

	list, err := s.Packages(context.Background())
	if err != nil {
		t.Fatalf("packages: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("list = %+v", list)
	}
	if list[0].Error != "" {
		t.Fatalf("a package that loaded must carry no error: %q", list[0].Error)
	}
	if list[1].Error == "" {
		t.Fatal("a package that failed to load must carry its reason")
	}
}

// The point of the cascade: "uninstall it everywhere first" is work the server
// can do, so asking for it is one request rather than a hunt through projects.
func TestRemovePackageUninstallsEveryCopyWhenAsked(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{svcInstance("uploaded-app", "", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{
			"p1": {svcInstance("uploaded-app", "p1", applications.StatusRunning)},
			"p2": {svcInstance("other-app", "p2", applications.StatusRunning)},
		},
	}
	catalog := &svcRecordingCatalog{}
	installer := &svcRecordingInstaller{}
	s := service.New(
		&svcFakeRegistry{withUI: []string{"uploaded-app", "other-app"}},
		store,
		installer,
		nil,
		nil,
		service.WithPackageCatalog(catalog),
	)

	uninstalled, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{
		ID:                 "uploaded-app",
		UninstallInstalled: true,
	})
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(uninstalled) != 2 {
		t.Fatalf("uninstalled = %+v, want 2", uninstalled)
	}
	deleted := map[string]bool{}
	for _, id := range store.deleted {
		deleted[id] = true
	}
	if !deleted["uploaded-app-"] || !deleted["uploaded-app-p1"] {
		t.Fatalf("copies of the package survived: %v", store.deleted)
	}
	if deleted["other-app-p2"] {
		t.Fatalf("an unrelated application was uninstalled: %v", store.deleted)
	}
	if len(catalog.removed) != 1 || catalog.removed[0] != "uploaded-app" {
		t.Fatalf("the package was not removed: %v", catalog.removed)
	}
}

// A package that no longer loads cannot describe how to tear its copies down —
// which is exactly when an operator most needs to be rid of it. Refusing here
// would leave them with a package they can neither repair nor remove.
func TestRemovePackageDropsCopiesOfAnUnloadableApplication(t *testing.T) {
	store := &svcFakeStore{global: []applications.Instance{svcInstance("broken-app", "", applications.StatusError)}}
	catalog := &svcRecordingCatalog{}
	host := &svcRecordingHost{}
	// svcFakeRegistry knows nothing about "broken-app", so Uninstall reports the
	// application as unknown — the shape of a package whose files stopped loading.
	s := service.New(
		&svcFakeRegistry{}, store, nil, nil, nil,
		service.WithPackageCatalog(catalog), service.WithBackendHost(host),
	)

	uninstalled, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{
		ID:                 "broken-app",
		UninstallInstalled: true,
	})
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(uninstalled) != 1 {
		t.Fatalf("uninstalled = %+v, want 1", uninstalled)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "broken-app-" {
		t.Fatalf("the stranded record survived: %v", store.deleted)
	}
	// A backend is addressed by instance id, so it can be cleaned up without the
	// application. Leaving it would keep a process running as a child of the server
	// that no record points at any more.
	if len(host.removed) != 1 || host.removed[0] != "broken-app-" {
		t.Fatalf("the orphaned backend was left running: %v", host.removed)
	}
	if len(catalog.removed) != 1 {
		t.Fatalf("the package was not removed: %v", catalog.removed)
	}
}

// A cascade that cannot tear a copy down stops there and says which one. The
// package stays, so a retry after the container runtime is fixed does the
// whole job rather than half of it.
func TestRemovePackageReportsACopyItCouldNotUninstall(t *testing.T) {
	store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)}}
	catalog := &svcRecordingCatalog{}
	installer := &svcFailingInstaller{}
	installer.uninstallErr = errors.New("lxd unavailable")
	s := service.New(
		&svcSingleRegistry{application: svcDatabaseApplication("1.0.0")},
		store,
		installer,
		nil,
		nil,
		service.WithPackageCatalog(catalog),
	)

	uninstalled, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{
		ID:                 "db",
		UninstallInstalled: true,
	})
	if !errors.Is(err, applications.ErrPackageInUse) {
		t.Fatalf("err = %v, want %v", err, applications.ErrPackageInUse)
	}
	if !strings.Contains(err.Error(), "lxd unavailable") {
		t.Fatalf("error %q does not carry the reason", err)
	}
	// The copy that stopped the removal is named by the error, not by a list of
	// removals that did not happen.
	if !strings.Contains(err.Error(), "globally") {
		t.Fatalf("error %q does not say which copy failed", err)
	}
	if uninstalled != nil {
		t.Fatalf("reported removals for a removal that failed: %+v", uninstalled)
	}
	if len(catalog.removed) != 0 {
		t.Fatalf("the package was removed despite a failed uninstall: %v", catalog.removed)
	}
}

// Listing packages says where each one is installed, which is what lets the
// caller decide about a removal before making it.
func TestPackagesReportWhereTheyAreInstalled(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{svcInstance("uploaded-app", "", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{
			"p1": {svcInstance("uploaded-app", "p1", applications.StatusStopped)},
		},
	}
	store.byProject["p1"][0].ApplicationVersion = "1.2.0"
	catalog := &svcRecordingCatalog{stored: []service.PackageView{{Package: applications.Package{ID: "uploaded-app"}}, {Package: applications.Package{ID: "unused"}}}}
	s := svcPackageService(store, catalog, nil)

	list, err := s.Packages(context.Background())
	if err != nil {
		t.Fatalf("packages: %v", err)
	}
	if len(list[0].Installs) != 2 {
		t.Fatalf("installs = %+v, want 2", list[0].Installs)
	}
	if len(list[1].Installs) != 0 {
		t.Fatalf("an uninstalled package reported installs: %+v", list[1].Installs)
	}
	scopes := map[applications.Scope]string{}
	for _, install := range list[0].Installs {
		scopes[install.Scope] = install.ProjectID
		if install.Scope == applications.ScopeProject && install.ApplicationVersion != "1.2.0" {
			t.Fatalf("project installation version = %q, want 1.2.0", install.ApplicationVersion)
		}
	}
	if _, ok := scopes[applications.ScopeGlobal]; !ok {
		t.Fatalf("the global copy is missing: %+v", list[0].Installs)
	}
	if scopes[applications.ScopeProject] != "p1" {
		t.Fatalf("the project copy is missing its project: %+v", list[0].Installs)
	}
}

// A base catalog fixture shadows the stored package with the same ID. Removing
// the hidden package must leave the active instances alone.
func TestRemovingASupersededPackageLeavesItsInstallsAlone(t *testing.T) {
	catalog := &svcRecordingCatalog{stored: []service.PackageView{{Package: applications.Package{ID: "s3disk"}, Error: "superseded"}}}
	store := &svcFakeStore{global: []applications.Instance{svcInstance("s3disk", "", applications.StatusRunning)}}
	s := service.New(
		&svcFakeRegistry{builtin: []string{"s3disk"}}, store, nil, nil, nil,
		service.WithPackageCatalog(catalog),
	)
	ctx := context.Background()

	// The list is what the UI decides from: a row carrying installs is a row
	// whose remove button turns into "uninstall and remove".
	list, err := s.Packages(ctx)
	if err != nil {
		t.Fatalf("packages: %v", err)
	}
	if len(list) != 1 || len(list[0].Installs) != 0 {
		t.Fatalf("superseded package claimed the built-in application's copies: %+v", list)
	}

	// Removing it is not refused, though a copy is installed under its id.
	if _, err := s.RemovePackage(ctx, service.RemovePackageRequest{ID: "s3disk"}); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if len(catalog.removed) != 1 || catalog.removed[0] != "s3disk" {
		t.Fatalf("removed = %v", catalog.removed)
	}
	// And asking for the cascade does not get one either. There is nothing
	// here the cascade exists to protect against.
	if _, err := s.RemovePackage(ctx, service.RemovePackageRequest{
		ID: "s3disk", UninstallInstalled: true,
	}); err != nil {
		t.Fatalf("remove with cascade: %v", err)
	}
	if len(store.deleted) != 0 {
		t.Fatalf("a working application was uninstalled to delete a dead package: %v", store.deleted)
	}
}

// TestPackageViewIsOneFlatObject pins the wire shape that splitting the stored
// record from the reported view has to leave alone: the SPA reads one object
// with every key at the top level, and the record written to the metadata file
// carries none of the three fields that are only true while the server runs.
func TestPackageViewIsOneFlatObject(t *testing.T) {
	view := service.PackageView{
		Package: applications.Package{
			ID:         "s3disk",
			Name:       "S3 Disk",
			Version:    "1.2.0",
			Scopes:     []applications.Scope{applications.ScopeGlobal, applications.ScopeProject},
			Filename:   "s3disk.zip",
			Size:       2048,
			SHA256:     "9f86d08",
			UploadedAt: 1700000000,
			UploadedBy: "admin@example.com",
		},
		Installs: []service.PackageInstall{{
			InstanceID: "inst-1", Name: "S3", Scope: applications.ScopeGlobal, Status: applications.StatusRunning,
		}},
		Upgraded: []service.UpgradeOutcome{{InstanceID: "inst-1", To: "1.2.0"}},
		Error:    "shadowed by a built-in",
	}

	reported := svcMarshalKeys(t, view)
	for _, key := range []string{
		"id", "name", "version", "scopes", "filename", "size", "sha256",
		"uploadedAt", "uploadedBy", "installs", "upgraded", "error",
	} {
		if _, ok := reported[key]; !ok {
			t.Errorf("the API no longer reports %q: %v", key, svcSortedKeys(reported))
		}
	}
	if _, nested := reported["Package"]; nested {
		t.Fatalf("the embedded record surfaced as its own object: %v", svcSortedKeys(reported))
	}

	onDisk := svcMarshalKeys(t, view.Package)
	for _, key := range []string{"installs", "upgraded", "error"} {
		if _, ok := onDisk[key]; ok {
			t.Errorf("%q is written to the package metadata file: %v", key, svcSortedKeys(onDisk))
		}
	}
}

func svcMarshalKeys(t *testing.T, value any) map[string]json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var keyed map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keyed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return keyed
}

func svcSortedKeys(keyed map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(keyed))
	for key := range keyed {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func TestRemoveBrokenPackageUsesRecordedProjectInventory(t *testing.T) {
	inst := svcInstalledAt("copy", "p1", "1", applications.StatusError)
	inst.ManagedSkills = true
	inst.ContainerBuildVersion = "old"
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {inst}}}
	catalog := &svcRecordingCatalog{}
	installer := &svcFailingInstaller{uninstallErr: errors.New("project offline")}
	svc := service.New(&svcFakeRegistry{}, store, installer, nil, nil, service.WithPackageCatalog(catalog))
	req := service.RemovePackageRequest{ID: inst.ApplicationID, UninstallInstalled: true}
	if _, err := svc.RemovePackage(t.Context(), req); err == nil || len(store.deleted) != 0 || len(catalog.removed) != 0 {
		t.Fatalf("discarded broken package on cleanup failure: %v", err)
	}
	installer.uninstallErr = nil
	if _, err := svc.RemovePackage(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	if len(installer.uninstalled) != 1 {
		t.Fatalf("cleanup calls: %v", installer.uninstalled)
	}
	got := installer.uninstalled[0]
	if got.Application.ID != inst.ApplicationID || got.Application.Uninstall != "" || !got.Instance.ManagedSkills || got.Instance.ContainerBuildVersion != "old" || got.RetryCleanup {
		t.Fatalf("wrong inventory: %+v", got)
	}
}
