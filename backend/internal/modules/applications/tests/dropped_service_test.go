package tests

import (
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// A copy installed before copies recorded their service still hands the old
// unit to the installer, because the replaced manifest is read in time.
func TestReplacingAPackageRemembersTheServiceItDrops(t *testing.T) {
	old := svcDatabaseApplication("1")
	old.Service = &service.ApplicationService{Name: "old-db"}
	next := svcDatabaseApplication("2")
	next.Service = nil
	outdated := svcInstalledAt("outdated", "p2", "0", applications.StatusStopped)
	store := &svcFakeStore{byProject: map[string][]applications.Instance{
		"p1": {svcInstalledAt("running", "p1", "1", applications.StatusRunning), svcInstalledAt("stopped", "p1", "1", applications.StatusStopped)},
		"p2": {outdated},
	}}
	registry := &svcSingleRegistry{application: old}
	installer := &svcRecordingInstaller{}
	catalog := &svcRecordingCatalog{pkg: applications.Package{ID: "db", Version: "2"}, registry: registry, swapTo: &next}
	catalog.stored = []service.PackageView{{Package: applications.Package{ID: "db"}}}
	svc := service.New(registry, store, installer, &svcStaticProjects{container: "project-container"}, &svcCountingAllocator{},
		service.WithPackageCatalog(catalog),
		service.WithMarketplace(&svcMarketplace{entries: map[string]service.MarketplaceEntry{"db": svcRelease("db", "1", "2")}}))

	if _, err := svcApply(t, svc, "db", "2"); err != nil {
		t.Fatal(err)
	}
	if len(installer.installed) != 1 || installer.installed[0].Instance.ServiceName != "old-db" {
		t.Fatalf("the installer does not know the old service: %+v", installer.installed)
	}
	for id, want := range map[string]string{"running": "", "stopped": "old-db", "outdated": ""} {
		if saved, _, err := store.Get(t.Context(), id); err != nil || saved.ServiceName != want {
			t.Fatalf("%s records %q, want %q (%v)", id, saved.ServiceName, want, err)
		}
	}
	// The stopped copy catches up, and retires it, on its next start.
	if _, err := svc.Start(t.Context(), "stopped"); err != nil {
		t.Fatal(err)
	}
	if last := installer.installed[len(installer.installed)-1]; last.Instance.ID != "stopped" || last.Instance.ServiceName != "old-db" {
		t.Fatalf("start: %+v", last.Instance)
	}
	if saved, _, _ := store.Get(t.Context(), "stopped"); saved.ServiceName != "" {
		t.Fatalf("still records %q", saved.ServiceName)
	}
}

func TestInstallerRetiresTheServiceAnUpdateDropped(t *testing.T) {
	spec := service.InstallSpec{
		Application: service.Application{ID: "kit", Service: &service.ApplicationService{Name: "new-kit", Command: []string{"/bin/kit"}}},
		Instance:    applications.Instance{Scope: applications.ScopeProject, ContainerName: "project", ApplicationID: "kit", ServiceName: "old-kit"},
	}
	position := func(commands []string, parts ...string) int {
		return slices.IndexFunc(commands, func(command string) bool {
			return !slices.ContainsFunc(parts, func(part string) bool { return !strings.Contains(command, part) })
		})
	}
	for name, act := range map[string]func(*containerinstall.Installer) error{
		"install":   func(in *containerinstall.Installer) error { return in.Install(t.Context(), spec) },
		"stop":      func(in *containerinstall.Installer) error { return in.Stop(t.Context(), spec) },
		"uninstall": func(in *containerinstall.Installer) error { return in.Uninstall(t.Context(), spec) },
	} {
		t.Run(name, func(t *testing.T) {
			runner := newFakeRunner("project")
			catalog, err := skillCatalog(nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := act(containerinstall.New(runner, catalog, nil)); err != nil {
				t.Fatal(err)
			}
			commands := runner.commands()
			disabled := position(commands, "systemctl disable --now", "old-kit")
			removed := position(commands, "rm -f", "/old-kit.service")
			if disabled < 0 || removed < disabled {
				t.Fatalf("old service disabled at %d, removed at %d:\n%s", disabled, removed, strings.Join(commands, "\n"))
			}
			if started := position(commands, "systemctl restart new-kit"); name == "install" && started < removed {
				t.Fatalf("the new service started at %d, before the old one was gone at %d", started, removed)
			}
		})
	}

	// The same service stays: an update restarts it in place.
	spec.Instance.ServiceName = "new-kit"
	runner := newFakeRunner("project")
	catalog, _ := skillCatalog(nil)
	if err := containerinstall.New(runner, catalog, nil).Install(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	if runner.any(func(command string) bool { return strings.Contains(command, "systemctl disable") }) {
		t.Fatal("disabled the service it still has")
	}
}
