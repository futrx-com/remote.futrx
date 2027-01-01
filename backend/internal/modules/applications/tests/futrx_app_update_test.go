package tests

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/transport"
)

// An update can fail before it reaches the FutrX app, for example in the
// install script. The version that works stays open at its own address.
func TestAnyFailedUpdateKeepsAWorkingFutrxAppOpen(t *testing.T) {
	for name, fail := range map[string]func(*futrxInstaller, *service.Application, *svcFakeStore){
		"install script": func(i *futrxInstaller, _ *service.Application, _ *svcFakeStore) {
			i.installErr = errors.New("apt-get failed")
		},
		"address taken": func(_ *futrxInstaller, app *service.Application, store *svcFakeStore) {
			app.FutrxApp.Port = 9200
			store.byProject["p1"] = append(store.byProject["p1"], applications.Instance{ID: "other", ApplicationID: "other", ProjectID: "p1", InternalPort: 9200, Status: applications.StatusStopped})
		},
		"missing input": func(_ *futrxInstaller, app *service.Application, _ *svcFakeStore) {
			app.Env = []service.EnvVar{{Key: "TOKEN", Required: true}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			registry := &svcSingleRegistry{application: futrxApplication("notes", "one")}
			svc, store, installer := futrxSetup(registry)
			id := futrxInstall(t, svc, "notes").ID
			before := *futrxView(t, svc, id).FutrxApp
			next := futrxApplication("notes", "two")
			next.Version = "2.0.0"
			fail(installer, &next, store)
			registry.set(next)

			installer.previous = true
			check := func(step string) {
				t.Helper()
				view := futrxView(t, svc, id)
				if view.Status != applications.StatusRunning || view.ApplicationVersion != "1.0.0" || *view.FutrxApp != before || view.Error == "" || view.LaunchURL == "" {
					t.Fatalf("%s: %+v", step, view)
				}
				if last := installer.restored[len(installer.restored)-1]; last.Instance.FutrxAppBuild() != "one" {
					t.Fatalf("%s: restored %+v", step, last.Instance.FutrxApp)
				}
			}
			svc.UpgradeProject(t.Context(), "p1")
			check("update")
			if err := svc.RestoreProject(t.Context(), "p1"); err == nil {
				t.Fatal("the failed update was not reported")
			}
			check("project start")
			if _, err := svc.Stop(t.Context(), id); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.Start(t.Context(), id); err != nil {
				t.Fatal(err)
			}
			check("start")

			// An update that is withdrawn takes its message with it.
			registry.set(futrxApplication("notes", "one"))
			installer.healthy = true
			svc.ProjectReady(t.Context(), "p1", false)
			for range 200 {
				if futrxView(t, svc, id).Error == "" {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if view := futrxView(t, svc, id); view.Error != "" || view.Status != applications.StatusRunning {
				t.Fatalf("withdrawn update: %+v", view)
			}
			registry.set(next)

			// A version that the record does not know is not called the previous one.
			if name == "install script" {
				failure := installer.installErr
				installer.previous, installer.installErr = false, applications.ErrFutrxAppRestored
				svc.UpgradeProject(t.Context(), "p1")
				if view := futrxView(t, svc, id); view.Status != applications.StatusError || view.LaunchURL != "" {
					t.Fatalf("unknown version: %+v", view)
				}
				installer.installErr = failure
			}

			// Without the earlier version there is nothing to keep open.
			installer.previous, installer.restoreErr = false, errors.New("port is busy")
			svc.UpgradeProject(t.Context(), "p1")
			if view := futrxView(t, svc, id); view.Status != applications.StatusError || view.LaunchURL != "" || !strings.Contains(view.Error, "port is busy") {
				t.Fatalf("nothing restored: %+v", view)
			}
		})
	}
}

// leavingInstaller is asked to install after the caller left.
type leavingInstaller struct {
	*futrxInstaller
	leave     func()
	cancelled error
}

func (i *leavingInstaller) Install(ctx context.Context, spec service.InstallSpec) error {
	i.leave()
	i.cancelled = ctx.Err()
	return i.futrxInstaller.Install(ctx, spec)
}

func TestAnUpdateFinishesWhenTheCallerLeaves(t *testing.T) {
	registry := &svcSingleRegistry{application: futrxApplication("notes", "two")}
	copied := applications.Instance{ID: "copy", ApplicationID: "notes", ApplicationVersion: "0.9.0", Scope: applications.ScopeProject, ProjectID: "p1",
		ContainerName: "garden", Status: applications.StatusStopped, FutrxApp: &applications.FutrxAppInstance{Subdomain: "notes", Port: 18100, Build: "one"}}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {copied}}}
	ctx, leave := context.WithCancel(t.Context())
	installer := &leavingInstaller{futrxInstaller: &futrxInstaller{}, leave: leave}
	handler := transport.New(service.New(registry, store, installer, &svcStaticProjects{container: "garden"}, &svcCountingAllocator{}))
	request := httpRequest(http.MethodPost, "/api/projects/p1/applications/copy/start", "", httpAdmin)
	response := httpServeProject(handler, httpAs(request.WithContext(ctx), httpAdmin, true))
	if response.Code != http.StatusOK || installer.cancelled != nil {
		t.Fatalf("%d %s, cancelled: %v", response.Code, response.Body, installer.cancelled)
	}
	if saved, _, _ := store.Get(t.Context(), "copy"); saved.Status != applications.StatusRunning || saved.FutrxAppBuild() != "two" {
		t.Fatalf("recorded %+v", saved)
	}
}

// The record keeps the address that works until the update succeeded, so that
// neither a cancelled update nor a restart of Remote leaves a wrong one.
func TestAnUpdateRecordsItsNewAddressOnlyWhenItSucceeded(t *testing.T) {
	registry := svcMapRegistry{"notes": futrxApplication("notes", "one"), "rival": futrxApplication("rival", "one")}
	svc, _, installer := futrxSetup(registry)
	id := futrxInstall(t, svc, "notes").ID
	before := *futrxView(t, svc, id).FutrxApp
	next := futrxApplication("notes", "two")
	next.Version, next.FutrxApp.Port, next.FutrxApp.Subdomain = "2.0.0", 9100, "fresh"
	registry["notes"] = next
	rival := futrxApplication("rival", "one")
	rival.FutrxApp.Port = 9100
	registry["rival"] = rival

	ctx, cancel := context.WithCancel(t.Context())
	claim := func() error {
		_, err := svc.Install(t.Context(), service.InstallRequest{ApplicationID: "rival", Scope: applications.ScopeProject, ProjectID: "p1"})
		return err
	}
	installer.onInstall = func() {
		installer.onInstall = nil
		if got := *futrxView(t, svc, id).FutrxApp; got != before {
			t.Errorf("recorded %+v during the update", got)
		}
		if err := claim(); !errors.Is(err, applications.ErrFutrxAppAddress) {
			t.Errorf("another application got the claimed port: %v", err)
		}
		cancel()
	}
	installer.installErr = context.Canceled
	svc.UpgradeProject(ctx, "p1")
	if view := futrxView(t, svc, id); *view.FutrxApp != before || view.Status != applications.StatusRunning {
		t.Fatalf("after the cancelled update: %+v", view)
	}

	installer.installErr = nil
	svc.UpgradeProject(t.Context(), "p1")
	if got := *futrxView(t, svc, id).FutrxApp; got.Port != 9100 || got.Subdomain != "fresh" || got.Build != "two" {
		t.Fatalf("after the update: %+v", got)
	}
}

func TestAFailedUninstallOfAFutrxAppIsReported(t *testing.T) {
	for name, up := range map[string]bool{"running project": true, "stopped project": false} {
		t.Run(name, func(t *testing.T) {
			store := &svcFakeStore{byProject: map[string][]applications.Instance{}}
			installer := &futrxInstaller{}
			publisher := &svcRecordingPublisher{}
			projects := &svcRunningProjects{svcStaticProjects: svcStaticProjects{container: "garden"}, up: map[string]bool{"p1": up}}
			svc := service.New(&svcSingleRegistry{application: futrxApplication("notes", "one")}, store, installer, projects, &svcCountingAllocator{},
				service.WithLifecyclePublisher(publisher))
			id := futrxInstall(t, svc, "notes").ID
			installer.uninstallErr = errors.New("start project container first")
			if err := svc.Uninstall(t.Context(), id); err == nil {
				t.Fatal("reported a failed removal as done")
			}
			// Only a server that may run has an address to withdraw.
			want, events := applications.InstanceStatus(applications.StatusStopped), []string{"installed", "stopped"}
			if !up {
				want, events = applications.StatusRunning, []string{"installed"}
			}
			if view := futrxView(t, svc, id); view.Status != want || !slices.Equal(publisher.kinds(), events) {
				t.Fatalf("status %s, events %v", view.Status, publisher.kinds())
			}
		})
	}
}

// Updating one application never waits for a copy of another one.
func TestUpdatingAPackageDoesNotWaitForOtherApplications(t *testing.T) {
	db, editor := svcDatabaseApplication("1"), svcDatabaseApplication("1")
	db.Service, editor.Service = &service.ApplicationService{Name: "db"}, &service.ApplicationService{Name: "editor"}
	editor.ID = "editor"
	busy := svcInstalledAt("busy", "p1", "1", applications.StatusRunning)
	busy.ApplicationID = "editor"
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {busy}}}
	installer := &futrxInstaller{}
	catalog := &svcRecordingCatalog{pkg: applications.Package{ID: "db", Version: "1"}}
	svc := service.New(svcMapRegistry{"db": db, "editor": editor}, store, installer, &svcStaticProjects{container: "garden"}, &svcCountingAllocator{},
		service.WithPackageCatalog(catalog),
		service.WithMarketplace(&svcMarketplace{entries: map[string]service.MarketplaceEntry{"db": svcRelease("db", "1")}}))

	stopping, finish, stopped := make(chan struct{}), make(chan struct{}), make(chan struct{})
	installer.onStop = func() { close(stopping); <-finish }
	go func() { defer close(stopped); _, _ = svc.Stop(context.Background(), "busy") }()
	<-stopping
	applied := make(chan error, 1)
	go func() { _, err := svc.ApplyMarketplace(context.Background(), svcAdmin, "db", "1"); applied <- err }()
	select {
	case err := <-applied:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("waited for a copy of another application")
	}
	close(finish)
	<-stopped
}

func TestFutrxAppPortsAndLogsFollowTheApplicationsPermissions(t *testing.T) {
	app := futrxApplication("notes", "one")
	app.Permissions = permDeclared("project-use")
	auth := &permAuthorizer{allow: map[coreaccess.Check]bool{}}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{}}
	svc := service.New(&svcSingleRegistry{application: app}, store, &futrxInstaller{}, &svcStaticProjects{container: "garden"}, &svcCountingAllocator{},
		service.WithAuthorizer(auth))
	view := futrxInstall(t, svc, "notes")
	port := view.FutrxApp.Port

	if err := svc.AuthorizePort(t.Context(), "p1", port); !errors.Is(err, applications.ErrAccessDenied) {
		t.Fatalf("port without permission: %v", err)
	}
	if _, err := svc.FutrxAppLogs(t.Context(), view.ID); !errors.Is(err, applications.ErrAccessDenied) {
		t.Fatalf("logs without permission: %v", err)
	}
	for project, other := range map[string]int{"p1": port + 1, "p2": port} {
		if err := svc.AuthorizePort(t.Context(), project, other); err != nil {
			t.Fatalf("port %d of %s has no application: %v", other, project, err)
		}
	}
	auth.allow[permCheck("notes", "project-use", "p1")] = true
	if err := svc.AuthorizePort(t.Context(), "p1", port); err != nil {
		t.Fatalf("port with permission: %v", err)
	}
	if _, err := svc.FutrxAppLogs(t.Context(), view.ID); err != nil {
		t.Fatalf("logs with permission: %v", err)
	}
}

// containerRunner runs every command of the installer in folders under root.
type containerRunner struct{ *managedRunner }

func (r containerRunner) Run(ctx context.Context, args ...string) (string, error) {
	return r.RunStdin(ctx, nil, args...)
}

func (r containerRunner) RunStdin(ctx context.Context, input io.Reader, args ...string) (string, error) {
	if args[0] == "file" && args[1] == "push" {
		content, err := os.ReadFile(args[3])
		if err != nil {
			return "", err
		}
		return "", os.WriteFile(r.paths().Replace(strings.TrimPrefix(args[4], "project")), content, 0o600)
	}
	i := slices.Index(args, "--")
	if args[0] != "exec" || i < 0 || args[i+1] == "bash" {
		if input == nil {
			return r.managedRunner.Run(ctx, args...)
		}
		return r.managedRunner.RunStdin(ctx, input, args...)
	}
	argv := slices.Clone(args[i+1:])
	for j, arg := range argv {
		argv[j] = r.paths().Replace(arg)
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdin = input
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// An app can keep a service next to its FutrX app. Both change together and
// both come back together.
func TestAFailedUpdateRestoresTheAccompanyingService(t *testing.T) {
	for name, next := range map[string]string{"same service": "helper", "renamed service": "assistant", "dropped service": ""} {
		t.Run(name, func(t *testing.T) {
			runner := containerRunner{futrxRunner(t)}
			catalog, _, _ := newTestRegistry(t)
			source := &futrxCatalog{catalog, nil}
			installer := containerinstall.New(runner, source, nil).WithPublicHost("remote.test")
			spec := service.InstallSpec{Instance: applications.Instance{
				ApplicationID: "notes", ApplicationVersion: "1.0.0", Scope: applications.ScopeProject, ContainerName: "project",
				FutrxApp: &applications.FutrxAppInstance{Subdomain: "notes", Port: 18100},
				Env:      map[string]string{"mode": "old"},
			}}
			release := func(build, app, unit, command string) error {
				source.files = map[string][]byte{"app": []byte(app), "app.json": []byte(`{}`), "frontend/dist/build.txt": []byte(build)}
				spec.Application = futrxApplication("notes", build)
				if unit != "" {
					spec.Application.Service = &service.ApplicationService{Name: unit, Command: []string{command}, Environment: []service.ServiceEnvironment{{Key: "MODE", FromEnv: "mode"}}}
				}
				return installer.Install(t.Context(), spec)
			}
			read := func(path string) string {
				content, err := os.ReadFile(filepath.Join(runner.root, path))
				if err != nil {
					return ""
				}
				return string(content)
			}
			active := func(unit string) bool {
				_, err := os.Stat(filepath.Join(runner.root, "active."+unit))
				return err == nil
			}
			if err := release("one", "works", "helper", "/bin/old"); err != nil {
				t.Fatal(err)
			}
			spec.Instance.FutrxApp.Build, spec.Instance.ServiceName = "one", "helper"
			unit, environment := read("units/helper.service"), read("config/helper/environment")
			if !strings.Contains(unit, "/bin/old") || environment == "" {
				t.Fatalf("first service:\n%s%s", unit, environment)
			}

			spec.Instance.Env = map[string]string{"mode": "new"}
			if err := release("two", "broken", next, "/bin/new"); !errors.Is(err, applications.ErrFutrxAppRestored) {
				t.Fatalf("broken update: %v", err)
			}
			if restored, err := installer.RestoreFutrxApp(t.Context(), spec); err != nil || !restored {
				t.Fatalf("restore: %v %v", restored, err)
			}
			if read("units/helper.service") != unit || read("config/helper/environment") != environment || read("idle/helper") == "" {
				t.Fatalf("the service is not the previous one:\n%s", read("units/helper.service"))
			}
			if !active("helper") || !active("futrx-app-notes") || read("units/assistant.service") != "" || active("assistant") {
				t.Fatal("the wrong services run")
			}

			// The install script stopped the service and failed before the
			// update wrote anything.
			if err := os.Remove(filepath.Join(runner.root, "active.helper")); err != nil {
				t.Fatal(err)
			}
			if restored, err := installer.RestoreFutrxApp(t.Context(), spec); err != nil || !restored || !active("helper") {
				t.Fatalf("restore after the install script: %v %v", restored, err)
			}

			// Stopping keeps what the next attempt may have to bring back.
			if err := installer.Stop(t.Context(), spec); err != nil {
				t.Fatal(err)
			}
			if active("helper") || active("futrx-app-notes") || read("units/helper.service") != unit {
				t.Fatal("stopping left a server running or removed the previous service")
			}
			if err := release("two", "broken", next, "/bin/new"); err == nil {
				t.Fatal("the broken version was installed")
			}
			if restored, err := installer.RestoreFutrxApp(t.Context(), spec); err != nil || !restored || !active("helper") || !active("futrx-app-notes") {
				t.Fatalf("second restore: %v %v", restored, err)
			}

			// Remote was interrupted while it installed yet another service.
			interrupted := spec
			interrupted.Application = futrxApplication("notes", "lost")
			interrupted.Application.Service = &service.ApplicationService{Name: "orphan", Command: []string{"/bin/orphan"}}
			source.files = map[string][]byte{"app": []byte("broken"), "app.json": []byte(`{}`), "frontend/dist/build.txt": []byte("lost")}
			if err := installer.Install(t.Context(), interrupted); err == nil || !active("orphan") {
				t.Fatalf("interrupted update: %v", err)
			}

			if err := release("three", "works", next, "/bin/new"); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(runner.root, "releases/notes/service")); !os.IsNotExist(err) {
				t.Fatal("the finished update left its copy of the old service")
			}
			if active("orphan") || read("units/orphan.service") != "" {
				t.Fatal("the service of the interrupted update is still there")
			}
			if active("helper") != (next == "helper") || (next != "" && !strings.Contains(read("units/"+next+".service"), "/bin/new")) {
				t.Fatal("the new service does not run")
			}
			// The old version is gone, so nothing is put back over the new one.
			if restored, err := installer.RestoreFutrxApp(t.Context(), spec); err != nil || restored || !active("futrx-app-notes") {
				t.Fatalf("restore after success: %v %v", restored, err)
			}
		})
	}
}

// A server that is starting listens before systemd calls it active.
func TestAFutrxAppPortBelongsToWhoeverListens(t *testing.T) {
	runner := futrxRunner(t)
	catalog, _, _ := newTestRegistry(t)
	source := &futrxCatalog{catalog, map[string][]byte{"app": []byte("works"), "app.json": []byte(`{}`), "frontend/dist/build.txt": []byte("one")}}
	installer := containerinstall.New(runner, source, nil).WithPublicHost("remote.test")
	spec := service.InstallSpec{Application: futrxApplication("notes", "one"), Instance: applications.Instance{
		ApplicationID: "notes", ApplicationVersion: "1.0.0", Scope: applications.ScopeProject, ContainerName: "project",
		FutrxApp: &applications.FutrxAppInstance{Subdomain: "notes", Port: 18100, Build: "one"},
	}}
	write := func(path, content string) {
		t.Helper()
		path = filepath.Join(runner.root, path)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(content), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	if err := installer.Install(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(runner.root, "active.futrx-app-notes")); err != nil {
		t.Fatal(err)
	}
	write("listening", `LISTEN 0 128 *:18100 *:* users:(("app",pid=4242,fd=3))`+"\n")
	for cgroup, own := range map[string]bool{
		"0::/system.slice/futrx-app-notes.service\n":    true,
		"0::/system.slice/futrx-app-notes-2.service\n":  false,
		"0::/system.slice/futrx-app-notes.service.x\n":  false,
		"0::/user.slice/user-0.slice/session-1.scope\n": false,
	} {
		write("proc/4242/cgroup", cgroup)
		if err := installer.Install(t.Context(), spec); (err == nil) != own || (err != nil && !strings.Contains(err.Error(), "used by something else")) {
			t.Errorf("%q: %v", cgroup, err)
		}
	}
}

// The services next to a FutrX app are told apart by what the container holds,
// also when Remote was interrupted or another program uses the same name.
func TestUpdatesOnlyRemoveTheirOwnServices(t *testing.T) {
	type app struct {
		containerRunner
		install func(version, build, server, unit string) error
		restore func() (bool, error)
		stop    func() error
		remove  func() error
		active  func(unit string) bool
		unit    func(name string) string
	}
	setup := func(t *testing.T) app {
		runner := containerRunner{futrxRunner(t)}
		catalog, _, _ := newTestRegistry(t)
		source := &futrxCatalog{catalog, nil}
		installer := containerinstall.New(runner, source, nil).WithPublicHost("remote.test")
		spec := service.InstallSpec{Instance: applications.Instance{
			ApplicationID: "notes", ApplicationVersion: "1.0.0", Scope: applications.ScopeProject, ContainerName: "project",
			FutrxApp: &applications.FutrxAppInstance{Subdomain: "notes", Port: 18100, Build: "one"}, ServiceName: "helper",
		}}
		a := app{containerRunner: runner}
		a.install = func(version, build, server, unit string) error {
			source.files = map[string][]byte{"app": []byte(server), "app.json": []byte(`{}`), "frontend/dist/build.txt": []byte(build)}
			spec.Application = futrxApplication("notes", build)
			spec.Application.Version = version
			spec.Application.Service = &service.ApplicationService{Name: unit, Command: []string{"/bin/" + unit}}
			return installer.Install(t.Context(), spec)
		}
		a.restore = func() (bool, error) { return installer.RestoreFutrxApp(t.Context(), spec) }
		a.stop = func() error { return installer.Stop(t.Context(), spec) }
		a.remove = func() error { return installer.Uninstall(t.Context(), spec) }
		a.active = func(unit string) bool {
			_, err := os.Stat(filepath.Join(runner.root, "active."+unit))
			return err == nil
		}
		a.unit = func(name string) string {
			content, _ := os.ReadFile(filepath.Join(runner.root, "units", name+".service"))
			return string(content)
		}
		if err := a.install("1.0.0", "one", "works", "helper"); err != nil {
			t.Fatal(err)
		}
		return a
	}

	// The record still says 1.0.0 after each of these finished updates.
	for name, act := range map[string]func(app) error{
		"next version": func(a app) error { return a.install("3.0.0", "three", "works", "third") },
		"stop":         func(a app) error { _ = a.install("3.0.0", "three", "broken", "third"); return a.stop() },
		"uninstall":    func(a app) error { return a.remove() },
	} {
		t.Run("unrecorded update, then "+name, func(t *testing.T) {
			a := setup(t)
			if err := a.install("2.0.0", "two", "works", "assist"); err != nil || !a.active("assist") {
				t.Fatalf("update: %v", err)
			}
			if err := act(a); err != nil {
				t.Fatal(err)
			}
			if a.active("assist") || a.active("helper") || (name != "stop" && a.unit("assist") != "") {
				t.Fatal("a service nobody knows still runs")
			}
			if a.active("third") != (name == "next version") {
				t.Fatal("the wrong version runs")
			}
		})
	}
	t.Run("the same update again", func(t *testing.T) {
		a := setup(t)
		for range 2 {
			if err := a.install("2.0.0", "two", "works", "assist"); err != nil || !a.active("assist") {
				t.Fatalf("update: %v", err)
			}
		}
	})
	t.Run("a service of something else", func(t *testing.T) {
		a := setup(t)
		mine := filepath.Join(a.root, "units", "mine.service")
		if err := errors.Join(os.WriteFile(mine, []byte("mine"), 0o600), os.WriteFile(filepath.Join(a.root, "active.mine"), nil, 0o600)); err != nil {
			t.Fatal(err)
		}
		if err := a.install("2.0.0", "two", "broken", "mine"); err == nil || !strings.Contains(err.Error(), "belongs to something else") {
			t.Fatalf("update: %v", err)
		}
		if restored, err := a.restore(); err != nil || !restored || a.unit("mine") != "mine" || !a.active("mine") || !a.active("helper") {
			t.Fatalf("restore: %v %v, unit %q", restored, err, a.unit("mine"))
		}
		// The refused version is still the one on offer.
		for name, act := range map[string]func() error{"stop": a.stop, "uninstall": a.remove} {
			if err := act(); err != nil || a.unit("mine") != "mine" || !a.active("mine") || a.active("helper") || a.active("futrx-app-notes") {
				t.Fatalf("%s: %v, unit %q", name, err, a.unit("mine"))
			}
		}
		if a.unit("helper") != "" {
			t.Fatal("uninstalling left the app's own service")
		}
	})
	t.Run("two versions with one build", func(t *testing.T) {
		a := setup(t)
		if err := a.install("2.0.0", "one", "works", "assist"); err != nil {
			t.Fatal(err)
		}
		if restored, err := a.restore(); err != nil || restored || !a.active("assist") {
			t.Fatalf("version 2.0.0 passed for 1.0.0: %v %v", restored, err)
		}
	})
}
