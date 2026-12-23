package tests

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

func svcDatabaseApplication(version string) service.Application {
	return service.Application{
		ID:      "db",
		Name:    "Database",
		Version: version,
		Install: "infra/install.sh",
		Scopes:  []applications.Scope{applications.ScopeGlobal, applications.ScopeProject},
		Port:    service.Port{Internal: 5432},
		Service: &service.ApplicationService{Name: "db", Command: []string{"/usr/local/bin/db"}},
	}
}

// svcInstalledAt builds an instance of "db" recorded against a given version.
func svcInstalledAt(id, projectID, version string, status applications.InstanceStatus) applications.Instance {
	scope := applications.Scope(applications.ScopeGlobal)
	container := "futrx-app-" + id
	if projectID != "" {
		scope = applications.ScopeProject
		container = "project-" + projectID
	}
	return applications.Instance{
		ID:                 id,
		ApplicationID:      "db",
		ApplicationVersion: version,
		Name:               "Database",
		Scope:              scope,
		ProjectID:          projectID,
		ContainerName:      container,
		InternalPort:       5432,
		ExternalPort:       5433,
		Status:             status,
	}
}

// svcUpgradeService serves application from the catalog, with no package
// store: what Start and Install do with an application's version.
func svcUpgradeService(store *svcFakeStore, application service.Application, installer service.Installer) *service.Service {
	return service.New(
		&svcSingleRegistry{application: application},
		store,
		installer,
		&svcStaticProjects{container: "project-container"},
		&svcCountingAllocator{},
	)
}

// svcUploadService starts with a missing registry entry so applying the test
// release reaches the package store. The fake catalog controls whether the
// write replaces an existing package.
func svcUploadService(
	store *svcFakeStore,
	application service.Application,
	installer service.Installer,
	catalog *svcRecordingCatalog,
	host service.BackendHost,
) *service.Service {
	registry := &svcSingleRegistry{application: application, absent: true}
	catalog.registry, catalog.swapTo = registry, &application
	return service.New(
		registry,
		store,
		installer,
		&svcStaticProjects{container: "project-container"},
		&svcCountingAllocator{},
		service.WithPackageCatalog(catalog),
		service.WithBackendHost(host),
		service.WithMarketplace(&svcMarketplace{entries: map[string]service.MarketplaceEntry{
			application.ID: svcRelease(application.ID, application.Version),
		}}),
	)
}

// svcUpload applies the published release through the marketplace service.
func svcUpload(t *testing.T, s *service.Service, application service.Application) (service.PackageView, error) {
	t.Helper()
	return svcApply(t, s, application.ID, application.Version)
}

func TestRestoreProjectReinstallsOnlyRunningApplications(t *testing.T) {
	store := &svcFakeStore{byProject: map[string][]applications.Instance{
		"p1": {
			svcInstalledAt("running", "p1", "1", applications.StatusRunning),
			svcInstalledAt("stopped", "p1", "1", applications.StatusStopped),
		},
	}}
	installer := &svcRecordingInstaller{}
	s := service.New(&svcSingleRegistry{application: svcDatabaseApplication("1")}, store, installer, nil, nil)
	if err := s.RestoreProject(context.Background(), "p1"); err != nil {
		t.Fatal(err)
	}
	if len(installer.installed) != 1 || installer.installed[0].Instance.ID != "running" {
		t.Fatalf("restored instances = %+v", installer.installed)
	}
	if len(installer.stopped) != 0 {
		t.Fatalf("stopped applications changed: %+v", installer.stopped)
	}
}

// The instance's own lifecycle work is held open by an installer that blocks
// in Stop. Restoring the project then skips that copy rather than waiting for
// it, or reprovisioning it out from under the operation.
func TestRestoreProjectSkipsAnInstanceWhoseLifecycleIsAlreadyRunning(t *testing.T) {
	store := &svcFakeStore{byProject: map[string][]applications.Instance{
		"p1": {svcInstalledAt("running", "p1", "1", applications.StatusRunning)},
	}}
	stop := svcNewGate()
	installer := &svcGatedInstaller{stop: stop}
	s := service.New(&svcSingleRegistry{application: svcDatabaseApplication("1")}, store, installer, nil, nil)

	stopped := make(chan error, 1)
	go func() {
		_, err := s.Stop(context.Background(), "running")
		stopped <- err
	}()
	svcAwaitSignal(t, stop.entered, "stop to enter the installer")

	restored := make(chan error, 1)
	go func() { restored <- s.RestoreProject(context.Background(), "p1") }()
	if err := svcAwaitError(t, restored, "restore to skip the busy instance"); err != nil {
		t.Fatal(err)
	}
	if installs := installer.installedCount(); installs != 0 {
		t.Fatalf("concurrent lifecycle was interrupted: %d installs", installs)
	}
	close(stop.release)
	if err := svcAwaitError(t, stopped, "stop"); err != nil {
		t.Fatalf("stop: %v", err)
	}
}

// The whole point of the version field: a package whose version moved
// re-provisions what it already installed.
func TestUploadReinstallsInstancesWhenTheVersionChanges(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{
			"p1": {svcInstalledAt("p1i", "p1", "1.0.0", applications.StatusRunning)},
		},
	}
	installer := &svcFailingInstaller{}
	application := svcDatabaseApplication("2.0.0")
	catalog := &svcRecordingCatalog{pkg: applications.Package{ID: "db", Name: "Database", Version: "2.0.0"}}
	s := svcUploadService(store, application, installer, catalog, &svcRecordingHost{})

	pkg, err := svcUpload(t, s, application)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if len(installer.installed) != 2 {
		t.Fatalf("install script ran %d times, want 2", len(installer.installed))
	}
	// The re-install reuses the container and port the instance already had:
	// an upgrade replaces software, not the address clients connect to.
	for _, spec := range installer.installed {
		if spec.Instance.ContainerName == "" || spec.Instance.ExternalPort != 5433 {
			t.Fatalf("upgrade moved the instance: %+v", spec.Instance)
		}
		if spec.Application.Version != "2.0.0" {
			t.Fatalf("re-installed with version %q, want 2.0.0", spec.Application.Version)
		}
	}
	if len(pkg.Upgraded) != 2 {
		t.Fatalf("upgrade outcomes = %+v, want 2", pkg.Upgraded)
	}
	for _, outcome := range pkg.Upgraded {
		if outcome.From != "1.0.0" || outcome.To != "2.0.0" || outcome.Error != "" {
			t.Fatalf("outcome = %+v", outcome)
		}
	}
	// Recording the new version prevents a later retry from reinstalling an
	// up-to-date copy.
	for _, inst := range store.puts {
		if inst.ApplicationVersion != "2.0.0" {
			t.Fatalf("%s recorded version %q, want 2.0.0", inst.ID, inst.ApplicationVersion)
		}
	}
}

// A package replacement with unchanged container identity must leave a running
// database alone.
func TestUploadDoesNotReinstallWhenTheVersionIsUnchanged(t *testing.T) {
	store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)}}
	installer := &svcFailingInstaller{}
	application := svcDatabaseApplication("1.0.0")
	catalog := &svcRecordingCatalog{
		pkg: applications.Package{ID: "db", Version: "1.0.0"},
		stored: []service.PackageView{{Package: applications.Package{
			ID: "db", Version: "1.0.0",
		}}},
	}
	host := &svcRecordingHost{}
	s := svcUploadService(store, application, installer, catalog, host)

	pkg, err := svcUpload(t, s, application)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if len(installer.installed) != 0 {
		t.Fatalf("install script ran %d times for an unchanged version", len(installer.installed))
	}
	if len(pkg.Upgraded) != 0 {
		t.Fatalf("upgrade outcomes = %+v, want none", pkg.Upgraded)
	}
	// Package replacement still invalidates backend processes across the
	// application.
	if len(host.invalidated) != 1 || host.invalidated[0] != "db" {
		t.Fatalf("backend was not invalidated: %v", host.invalidated)
	}
}

// An instance stored before versions were tracked has no recorded version.
// Install scripts are idempotent by contract, so re-running is the safe answer
// to "we do not know what is in there".
func TestUploadReinstallsAnInstanceWithNoRecordedVersion(t *testing.T) {
	store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("g1", "", "", applications.StatusRunning)}}
	installer := &svcFailingInstaller{}
	application := svcDatabaseApplication("1.0.0")
	s := svcUploadService(
		store, application, installer, &svcRecordingCatalog{pkg: applications.Package{ID: "db"}}, nil)

	pkg, err := svcUpload(t, s, application)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if len(installer.installed) != 1 {
		t.Fatalf("install script ran %d times, want 1", len(installer.installed))
	}
	if len(pkg.Upgraded) != 1 || pkg.Upgraded[0].From != "" || pkg.Upgraded[0].To != "1.0.0" {
		t.Fatalf("outcomes = %+v", pkg.Upgraded)
	}
}

// A ui or backend application provisions nothing into a container, so there is no
// install script for a version bump to re-run.
func TestUploadDoesNotReinstallApplicationsWithNoContainerSide(t *testing.T) {
	for _, capability := range []string{"ui", "backend"} {
		t.Run(capability, func(t *testing.T) {
			application := svcDatabaseApplication("2.0.0")
			application.Install = ""
			application.Port = service.Port{}
			application.Service = nil
			if capability == "ui" {
				application.UI = &service.ApplicationUI{}
			} else {
				application.Backend = &service.ApplicationBackend{}
			}
			store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)}}
			installer := &svcFailingInstaller{}
			s := svcUploadService(
				store,
				application,
				installer,
				&svcRecordingCatalog{pkg: applications.Package{ID: "db", Version: "2.0.0"}},
				&svcRecordingHost{},
			)

			pkg, err := svcUpload(t, s, application)
			if err != nil {
				t.Fatalf("upload: %v", err)
			}
			if len(installer.installed) != 0 {
				t.Fatalf("%s application ran an install script", capability)
			}
			if len(pkg.Upgraded) != 0 {
				t.Fatalf("outcomes = %+v, want none", pkg.Upgraded)
			}
		})
	}
}

// The container program's build identity is part of what an instance is
// judged against: a changed build reinstalls the copy even though the
// manifest version did not move, and a matching one leaves it alone.
func TestNeedsUpgradeWhenContainerSourceChanges(t *testing.T) {
	application := svcDatabaseApplication("1.0.0")
	application.Install = ""
	application.Container = &service.ApplicationContainer{BuildVersion: "1.0.0+newdigest"}
	instance := svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)
	instance.ContainerBuildVersion = "1.0.0+olddigest"
	store := &svcFakeStore{global: []applications.Instance{instance}}
	installer := &svcFailingInstaller{}
	s := svcUpgradeService(store, application, installer)

	if outcomes := s.UpgradeOutdated(context.Background()); len(outcomes) != 1 || len(installer.installed) != 1 {
		t.Fatalf("container source change did not require reprovisioning: %+v", outcomes)
	}
	if stored, _, _ := store.Get(context.Background(), "g1"); stored.ContainerBuildVersion != "1.0.0+newdigest" {
		t.Fatalf("recorded build = %q, want the catalog's", stored.ContainerBuildVersion)
	}
	if outcomes := s.UpgradeOutdated(context.Background()); len(outcomes) != 0 || len(installer.installed) != 1 {
		t.Fatalf("matching application and container build versions require an upgrade: %+v", outcomes)
	}
}

// Package updates must leave deliberately stopped instances stopped.
func TestUploadLeavesStoppedInstancesAlone(t *testing.T) {
	store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusStopped)}}
	installer := &svcFailingInstaller{}
	application := svcDatabaseApplication("2.0.0")
	s := svcUploadService(
		store,
		application,
		installer,
		&svcRecordingCatalog{pkg: applications.Package{ID: "db", Version: "2.0.0"}},
		nil,
	)

	pkg, err := svcUpload(t, s, application)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if len(installer.installed) != 0 {
		t.Fatal("a stopped instance was restarted by an upload")
	}
	if len(pkg.Upgraded) != 0 {
		t.Fatalf("outcomes = %+v, want none", pkg.Upgraded)
	}
}

// …and the upgrade it skipped happens when its owner starts it again.
func TestStartingAStaleInstanceReinstallsIt(t *testing.T) {
	stale := svcInstalledAt("g1", "", "1.0.0", applications.StatusStopped)
	stale.Env = map[string]string{"REMOVED_PASSWORD": "stale-secret"}
	application := svcDatabaseApplication("2.0.0")
	application.Env = []service.EnvVar{{Key: "GREETING", Default: "Hello"}}
	store := &svcFakeStore{global: []applications.Instance{stale}}
	installer := &svcFailingInstaller{}
	s := svcUpgradeService(store, application, installer)

	view, err := s.Start(context.Background(), "g1")
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if len(installer.installed) != 1 {
		t.Fatalf("starting a stale instance ran %d installs, want 1", len(installer.installed))
	}
	if view.ApplicationVersion != "2.0.0" {
		t.Fatalf("recorded version = %q, want 2.0.0", view.ApplicationVersion)
	}
	if got := installer.installed[0].Instance.Env; len(got) != 1 || got["GREETING"] != "Hello" {
		t.Fatalf("upgrade env = %v, want current defaults without removed values", got)
	}
	stored, ok, err := store.Get(context.Background(), "g1")
	if err != nil || !ok {
		t.Fatalf("stored upgraded instance: ok=%v err=%v", ok, err)
	}
	if len(stored.Env) != 1 || stored.Env["GREETING"] != "Hello" {
		t.Fatalf("stored env = %v, want pruned current inputs", stored.Env)
	}

	// Starting a current instance is an ordinary start, not a re-install.
	installer.installed = nil
	if _, err := s.Start(context.Background(), "g1"); err != nil {
		t.Fatalf("second start: %v", err)
	}
	if len(installer.installed) != 1 || len(installer.started) != 1 {
		t.Fatalf("a current instance was re-installed rather than started: %d", len(installer.installed))
	}
}

// Retain the old version on failure so a later retry can detect the stale
// instance.
func TestFailedUpgradeIsReportedAndKeepsTheOldVersion(t *testing.T) {
	store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("g1", "", "1.0.0", applications.StatusRunning)}}
	installer := &svcFailingInstaller{installErr: errors.New("apt-get failed")}
	application := svcDatabaseApplication("2.0.0")
	s := svcUploadService(
		store,
		application,
		installer,
		&svcRecordingCatalog{pkg: applications.Package{ID: "db", Version: "2.0.0"}},
		nil,
	)

	// Package storage succeeded even though an individual upgrade failed.
	pkg, err := svcUpload(t, s, application)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if len(pkg.Upgraded) != 1 || pkg.Upgraded[0].Error == "" {
		t.Fatalf("outcomes = %+v, want one failure", pkg.Upgraded)
	}
	last := store.lastPut(t)
	if last.Status != applications.StatusError {
		t.Fatalf("status = %q, want %q", last.Status, applications.StatusError)
	}
	if last.ApplicationVersion != "1.0.0" {
		t.Fatalf("a failed upgrade recorded version %q; it must keep 1.0.0", last.ApplicationVersion)
	}
}

// A fresh install records the version it came from, which is what every
// upgrade decision later reads.
func TestInstallRecordsTheApplicationVersion(t *testing.T) {
	s := svcUpgradeService(&svcFakeStore{}, svcDatabaseApplication("3.1.4"), &svcFailingInstaller{})

	view, err := s.Install(context.Background(), service.InstallRequest{
		ApplicationID: "db",
		Scope:         applications.ScopeGlobal,
	})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if view.ApplicationVersion != "3.1.4" {
		t.Fatalf("recorded version = %q, want 3.1.4", view.ApplicationVersion)
	}
}

// An application installs only where it says it does. The catalog grid hides a card
// it cannot install and the API refuses the request anyway, because a UI that
// filters is a convenience and the service is the rule.
func TestInstallRefusesAScopeTheApplicationDoesNotDeclare(t *testing.T) {
	for _, testCase := range []struct {
		name    string
		scopes  []applications.Scope
		request service.InstallRequest
	}{
		{
			name:    "project-only service installed globally",
			scopes:  []applications.Scope{applications.ScopeProject},
			request: service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal},
		},
		{
			name:    "project-only ui installed globally",
			scopes:  []applications.Scope{applications.ScopeProject},
			request: service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal},
		},
		{
			name:    "project-only backend installed globally",
			scopes:  []applications.Scope{applications.ScopeProject},
			request: service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal},
		},
		{
			name:    "global-only service installed into a project",
			scopes:  []applications.Scope{applications.ScopeGlobal},
			request: service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "p1"},
		},
		{
			name:    "unknown scope",
			scopes:  []applications.Scope{applications.ScopeGlobal, applications.ScopeProject},
			request: service.InstallRequest{ApplicationID: "db", Scope: "host"},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			application := svcDatabaseApplication("1.0.0")
			application.Scopes = testCase.scopes
			store := &svcFakeStore{}
			installer := &svcFailingInstaller{}
			s := svcUpgradeService(store, application, installer)

			if _, err := s.Install(context.Background(), testCase.request); !errors.Is(
				err, applications.ErrScope,
			) {
				t.Fatalf("err = %v, want %v", err, applications.ErrScope)
			}
			// Nothing was recorded and nothing was provisioned: a refused scope
			// must not leave a half-installed instance behind.
			if len(store.puts) != 0 {
				t.Fatalf("a refused install persisted %d instances", len(store.puts))
			}
			if len(installer.installed) != 0 {
				t.Fatalf("a refused install ran %d install scripts", len(installer.installed))
			}
		})
	}
}

// The package list reports the scopes declared by the current catalog entry.
func TestInstallAcceptsEveryScopeTheApplicationDeclares(t *testing.T) {
	application := svcDatabaseApplication("1.0.0")
	application.Scopes = []applications.Scope{applications.ScopeProject}
	s := svcUpgradeService(&svcFakeStore{}, application, &svcFailingInstaller{})

	if _, err := s.Install(context.Background(), service.InstallRequest{
		ApplicationID: "db",
		Scope:         applications.ScopeProject,
		ProjectID:     "p1",
	}); err != nil {
		t.Fatalf("project install of a project-scoped application: %v", err)
	}
}

// A Remote release can change a container program under a copy that keeps
// running. Remote brings such copies current when it starts, but only where
// the project container is already up: an idle project is not woken for it.
func TestUpgradeOutdatedReinstallsRunningCopiesInRunningProjects(t *testing.T) {
	store := &svcFakeStore{
		global: []applications.Instance{
			svcInstalledAt("global-stale", "", "1.0.0", applications.StatusRunning),
			svcInstalledAt("global-stopped", "", "1.0.0", applications.StatusStopped),
		},
		byProject: map[string][]applications.Instance{
			"up":   {svcInstalledAt("up-stale", "up", "1.0.0", applications.StatusRunning), svcInstalledAt("up-current", "up", "2.0.0", applications.StatusRunning)},
			"idle": {svcInstalledAt("idle-stale", "idle", "1.0.0", applications.StatusRunning)},
		},
	}
	installer := &svcFailingInstaller{}
	projects := &svcRunningProjects{svcStaticProjects: svcStaticProjects{container: "project-container"}, up: map[string]bool{"up": true}}
	s := service.New(&svcSingleRegistry{application: svcDatabaseApplication("2.0.0")}, store, installer, projects, &svcCountingAllocator{})

	outcomes := s.UpgradeOutdated(context.Background())
	got := svcInstalledIDs(installer)
	if len(got) != 2 || !slices.Contains(got, "global-stale") || !slices.Contains(got, "up-stale") {
		t.Fatalf("reinstalled %v, want global-stale and up-stale only", got)
	}
	if len(outcomes) != 2 {
		t.Fatalf("outcomes = %+v", outcomes)
	}
	for _, id := range []string{"global-stale", "up-stale"} {
		if stored, _, _ := store.Get(context.Background(), id); stored.ApplicationVersion != "2.0.0" {
			t.Fatalf("%s recorded version %q, want 2.0.0", id, stored.ApplicationVersion)
		}
	}

	// Without a way to tell which projects are up, project copies are left
	// for their container's next start rather than risking a wake-up.
	installer.installed = nil
	store.byProject["up"][0].ApplicationVersion = "1.0.0"
	blind := service.New(&svcSingleRegistry{application: svcDatabaseApplication("2.0.0")}, store, installer, &svcStaticProjects{container: "project-container"}, &svcCountingAllocator{})
	blind.UpgradeOutdated(context.Background())
	if got := svcInstalledIDs(installer); len(got) != 0 {
		t.Fatalf("reinstalled %v without knowing which projects run", got)
	}
}

// When an idle project's container starts again, its outdated copies catch up.
func TestUpgradeProjectReinstallsOutdatedCopiesInThatProject(t *testing.T) {
	store := &svcFakeStore{byProject: map[string][]applications.Instance{
		"p1": {
			svcInstalledAt("stale", "p1", "1.0.0", applications.StatusRunning),
			svcInstalledAt("stopped", "p1", "1.0.0", applications.StatusStopped),
			svcInstalledAt("current", "p1", "2.0.0", applications.StatusRunning),
		},
		"p2": {svcInstalledAt("other", "p2", "1.0.0", applications.StatusRunning)},
	}}
	installer := &svcFailingInstaller{}
	s := service.New(&svcSingleRegistry{application: svcDatabaseApplication("2.0.0")}, store, installer, &svcStaticProjects{container: "project-container"}, &svcCountingAllocator{})

	outcomes := s.UpgradeProject(context.Background(), "p1")
	if got := svcInstalledIDs(installer); len(got) != 1 || got[0] != "stale" || len(outcomes) != 1 {
		t.Fatalf("reinstalled %v (outcomes %+v), want only stale", got, outcomes)
	}
	installer.installed = nil
	if s.UpgradeProject(context.Background(), "p1"); len(installer.installed) != 0 {
		t.Fatalf("a current copy was reinstalled again: %v", svcInstalledIDs(installer))
	}
}

func TestWorkspaceRestoreRetriesUnfinishedUpgrade(t *testing.T) {
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {
		svcInstalledAt("old", "p1", "1", applications.StatusError),
		svcInstalledAt("failed-install", "p1", "2", applications.StatusError),
		svcInstalledAt("stopped", "p1", "1", applications.StatusStopped),
	}}}
	app := svcDatabaseApplication("2")
	s := svcUpgradeService(store, app, &svcFailingInstaller{installErr: svcPathsErr})
	if err := s.RestoreProject(t.Context(), "p1"); !errors.Is(err, svcPathsErr) {
		t.Fatalf("unresolved upgrade was not reported: %v", err)
	}
	if saved := store.lastPut(t); saved.ID != "old" || saved.ApplicationVersion != "1" || saved.Status != applications.StatusError {
		t.Fatalf("lost upgrade intent: %+v", saved)
	}
	installer := &svcRecordingInstaller{}
	s = svcUpgradeService(store, app, installer)
	if err := s.RestoreProject(t.Context(), "p1"); err != nil {
		t.Fatal(err)
	}
	if len(installer.installed) != 1 || installer.installed[0].Instance.ID != "old" {
		t.Fatalf("restored wrong instances: %+v", installer.installed)
	}
	if saved := store.lastPut(t); saved.ID != "old" || saved.ApplicationVersion != "2" || saved.Status != applications.StatusRunning {
		t.Fatalf("upgrade did not finish in place: %+v", saved)
	}
}

// shutdownInstaller stops the service in the middle of a container command.
type shutdownInstaller struct {
	svcRecordingInstaller
	cancel context.CancelFunc
}

func (i *shutdownInstaller) Install(ctx context.Context, spec service.InstallSpec) error {
	i.svcRecordingInstaller.Install(ctx, spec)
	i.cancel()
	return ctx.Err()
}

func TestInterruptedApplicationRecoveryPreservesInstalledCopies(t *testing.T) {
	for _, operation := range []string{"restore", "upgrade"} {
		t.Run(operation, func(t *testing.T) {
			store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {
				svcInstalledAt("first", "p1", "1", applications.StatusRunning),
				svcInstalledAt("second", "p1", "1", applications.StatusRunning),
				svcInstalledAt("stopped", "p1", "1", applications.StatusStopped),
			}}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			installer := &shutdownInstaller{cancel: cancel}
			app := svcDatabaseApplication("2")
			if operation == "restore" {
				app.Version = "1"
			}
			svc := svcUpgradeService(store, app, installer)
			if operation == "restore" {
				if err := svc.RestoreProject(ctx, "p1"); !errors.Is(err, context.Canceled) {
					t.Fatalf("restore returned %v", err)
				}
			} else if got := svc.UpgradeProject(ctx, "p1"); len(got) != 1 || got[0].Error == "" {
				t.Fatalf("upgrade outcomes = %+v", got)
			}
			if len(store.puts) != 0 || len(installer.installed) != 1 {
				t.Fatalf("shutdown persisted %d changes and attempted %d installs", len(store.puts), len(installer.installed))
			}
			retry := &svcFailingInstaller{}
			svc = svcUpgradeService(store, app, retry)
			if operation == "restore" {
				if err := svc.RestoreProject(t.Context(), "p1"); err != nil {
					t.Fatal(err)
				}
			} else if got := svc.UpgradeProject(t.Context(), "p1"); len(got) != 2 || got[0].Error != "" || got[1].Error != "" {
				t.Fatalf("upgrade retry outcomes = %+v", got)
			}
			if got := svcInstalledIDs(retry); !slices.Equal(got, []string{"first", "second"}) {
				t.Fatalf("restored %v after shutdown", got)
			}
		})
	}
}

func TestUpgradeGlobalsLeavesProjectCopiesToRecovery(t *testing.T) {
	store := &svcFakeStore{
		global:    []applications.Instance{svcInstalledAt("global", "", "1", applications.StatusRunning)},
		byProject: map[string][]applications.Instance{"up": {svcInstalledAt("local", "up", "1", applications.StatusRunning)}},
	}
	installer := &svcFailingInstaller{}
	projects := &svcRunningProjects{up: map[string]bool{"up": true}}
	apps := service.New(&svcSingleRegistry{application: svcDatabaseApplication("2")}, store, installer, projects, nil)
	if got := apps.UpgradeGlobals(t.Context()); len(got) != 1 || got[0].InstanceID != "global" || got[0].Error != "" {
		t.Fatalf("unexpected global upgrade: %+v", got)
	}
}
