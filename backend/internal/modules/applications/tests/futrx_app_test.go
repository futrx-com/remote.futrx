package tests

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/containerinstall"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// futrxInstaller is a container runtime with FutrX apps. onStop and onInstall
// run while the server is being stopped or installed. previous says whether a
// failed update finds the earlier version in the container.
type futrxInstaller struct {
	svcFailingInstaller
	used       map[int]bool
	onStop     func()
	onInstall  func()
	previous   bool
	healthy    bool
	restoreErr error
	restored   []service.InstallSpec
}

func (i *futrxInstaller) Install(ctx context.Context, spec service.InstallSpec) error {
	if i.onInstall != nil {
		i.onInstall()
	}
	return i.svcFailingInstaller.Install(ctx, spec)
}

func (i *futrxInstaller) InspectProjectApp(context.Context, service.InstallSpec) (service.ProjectAppState, error) {
	return service.ProjectAppState{Installed: i.healthy, Healthy: i.healthy}, nil
}

func (i *futrxInstaller) RestoreFutrxApp(_ context.Context, spec service.InstallSpec) (bool, error) {
	i.restored = append(i.restored, spec)
	return i.previous, i.restoreErr
}

func (i *futrxInstaller) FutrxAppPorts(context.Context, string) (map[int]bool, error) {
	return i.used, nil
}

func (i *futrxInstaller) FutrxAppLogs(_ context.Context, spec service.InstallSpec) (string, error) {
	return "log of " + spec.Instance.ApplicationID, nil
}

func (i *futrxInstaller) Stop(ctx context.Context, spec service.InstallSpec) error {
	if i.onStop != nil {
		i.onStop()
	}
	return i.svcFailingInstaller.Stop(ctx, spec)
}

// futrxApplication is an application whose FutrX app has the given build.
func futrxApplication(id, build string) service.Application {
	return service.Application{
		ID: id, Name: id, Version: "1.0.0", Scopes: []applications.Scope{applications.ScopeProject},
		FutrxApp: &service.ApplicationFutrxApp{Build: build},
	}
}

// futrxSetup is a service over registry with one project, called "garden".
func futrxSetup(registry service.Registry) (*service.Service, *svcFakeStore, *futrxInstaller) {
	store := &svcFakeStore{byProject: map[string][]applications.Instance{}}
	installer := &futrxInstaller{used: map[int]bool{}}
	svc := service.New(registry, store, installer, &svcStaticProjects{container: "garden"}, &svcCountingAllocator{},
		service.WithLaunchURL(func(slug, subdomain string) string { return "https://" + subdomain + "--" + slug + ".remote.test/" }))
	return svc, store, installer
}

func futrxInstall(t *testing.T, svc *service.Service, id string) service.View {
	t.Helper()
	view, err := svc.Install(t.Context(), service.InstallRequest{ApplicationID: id, Scope: applications.ScopeProject, ProjectID: "p1"})
	if err != nil {
		t.Fatalf("install %s: %v", id, err)
	}
	return view
}

// futrxView reads a copy the way the applications page does.
func futrxView(t *testing.T, svc *service.Service, id string) service.View {
	t.Helper()
	view, ok, err := svc.Get(t.Context(), id)
	if err != nil || !ok {
		t.Fatalf("get %s: %v %v", id, ok, err)
	}
	return view
}

func TestFutrxAppsGetTheirOwnAddressesAndKeepThem(t *testing.T) {
	registry := svcMapRegistry{}
	for _, id := range []string{"notes--app-", "notes-app", "taken"} {
		registry[id] = futrxApplication(id, "one")
	}
	registry["editor"] = service.Application{ID: "editor", Version: "1", Web: &service.ApplicationWeb{Port: 18101, Subdomain: "editor"}}
	svc, store, installer := futrxSetup(registry)
	store.byProject["p1"] = []applications.Instance{{ID: "web", ApplicationID: "editor", ProjectID: "p1", Scope: applications.ScopeProject}}
	installer.used[18100] = true

	first, second := futrxInstall(t, svc, "notes--app-"), futrxInstall(t, svc, "notes-app")
	if first.FutrxApp.Subdomain != "notes-app" || second.FutrxApp.Subdomain != "notes-app-2" {
		t.Fatalf("subdomains %q and %q", first.FutrxApp.Subdomain, second.FutrxApp.Subdomain)
	}
	// 18100 is busy in the container and 18101 belongs to another application.
	if first.FutrxApp.Port != 18102 || second.FutrxApp.Port != 18103 {
		t.Fatalf("ports %d and %d", first.FutrxApp.Port, second.FutrxApp.Port)
	}
	if got := futrxView(t, svc, first.ID).LaunchURL; got != "https://notes-app--garden.remote.test/" {
		t.Fatalf("launch URL %q", got)
	}
	if !svc.UsesFutrxAppPort(t.Context(), 18102) || svc.UsesFutrxAppPort(t.Context(), 18104) {
		t.Fatal("assigned ports are not recognised")
	}

	// A declared address that another copy has is refused before anything runs.
	for _, declared := range []service.ApplicationFutrxApp{{Subdomain: "editor"}, {Port: 18103}} {
		app := futrxApplication("taken", "one")
		app.FutrxApp.Subdomain, app.FutrxApp.Port = declared.Subdomain, declared.Port
		registry["taken"] = app
		before := len(svcInstalledIDs(&installer.svcFailingInstaller))
		_, err := svc.Install(t.Context(), service.InstallRequest{ApplicationID: "taken", Scope: applications.ScopeProject, ProjectID: "p1"})
		if !errors.Is(err, applications.ErrFutrxAppAddress) || len(svcInstalledIDs(&installer.svcFailingInstaller)) != before {
			t.Fatalf("declared %+v: %v", declared, err)
		}
	}
}

func TestRemovingAndAddingBackAFutrxAppKeepsItsAddress(t *testing.T) {
	registry := &svcSingleRegistry{application: futrxApplication("notes", "one")}
	svc, _, installer := futrxSetup(registry)
	id := futrxInstall(t, svc, "notes").ID
	address := *futrxView(t, svc, id).FutrxApp

	without := futrxApplication("notes", "")
	without.Version, without.FutrxApp, without.Backend = "2.0.0", nil, &service.ApplicationBackend{}
	registry.set(without)
	// The installed server keeps its address until the new version is applied.
	if futrxView(t, svc, id).LaunchURL == "" {
		t.Fatal("closed before the update ran")
	}
	if outcomes := svc.UpgradeProject(t.Context(), "p1"); len(outcomes) != 1 || outcomes[0].Error != "" {
		t.Fatalf("retire: %+v", outcomes)
	}
	view := futrxView(t, svc, id)
	if view.LaunchURL != "" || view.FutrxApp == nil || view.FutrxApp.Build != "" || view.Status != applications.StatusRunning {
		t.Fatalf("retired copy: %+v", view)
	}
	if _, open, _ := svc.ProjectWebTargetBySubdomain(t.Context(), "p1", "notes"); open {
		t.Fatal("the retired address is still open")
	}
	if outcomes := svc.UpgradeProject(t.Context(), "p1"); len(outcomes) != 0 {
		t.Fatalf("retired twice: %+v", outcomes)
	}

	again := futrxApplication("notes", "one")
	again.Version = "3.0.0"
	registry.set(again)
	installer.used[address.Port] = true
	svc.UpgradeProject(t.Context(), "p1")
	if got := *futrxView(t, svc, id).FutrxApp; got != address {
		t.Fatalf("address changed from %+v to %+v", address, got)
	}
}

func TestStoppingAFutrxAppClosesItFirstAndStaysStopped(t *testing.T) {
	svc, store, installer := futrxSetup(&svcSingleRegistry{application: futrxApplication("notes", "one")})
	id := futrxInstall(t, svc, "notes").ID
	installer.onStop = func() {
		if _, open, _ := svc.WebTarget(context.Background(), id); open {
			t.Error("the address is open while the server stops")
		}
	}
	installer.stopErr = errors.New("still deactivating")
	if _, err := svc.Stop(t.Context(), id); err == nil {
		t.Fatal("a failed stop was reported as done")
	}
	view := futrxView(t, svc, id)
	if view.Status != applications.StatusStopped || !strings.Contains(view.Error, "still deactivating") || view.LaunchURL != "" {
		t.Fatalf("after a failed stop: %+v", view)
	}
	// Restarting the project, or Remote, finishes the stop and starts nothing.
	installer.stopErr = nil
	started := len(svcInstalledIDs(&installer.svcFailingInstaller))
	if err := svc.RestoreProject(t.Context(), "p1"); err != nil {
		t.Fatal(err)
	}
	if view = futrxView(t, svc, id); view.Status != applications.StatusStopped || view.Error != "" {
		t.Fatalf("after the restart: %+v", view)
	}
	if len(svcInstalledIDs(&installer.svcFailingInstaller)) != started {
		t.Fatal("a stopped app was started")
	}
	if !svc.UsesFutrxAppPort(t.Context(), view.FutrxApp.Port) {
		t.Fatal("stopping released the port")
	}
	view, err := svc.Start(t.Context(), id)
	if err != nil || view.Status != applications.StatusRunning || view.LaunchURL == "" {
		t.Fatalf("start: %+v %v", view, err)
	}
	if got := store.lastPut(t); got.Status != applications.StatusRunning {
		t.Fatalf("stored %+v", got)
	}
}

func TestFailedFutrxAppUpdateKeepsThePreviousVersionOpen(t *testing.T) {
	registry := &svcSingleRegistry{application: futrxApplication("notes", "one")}
	svc, _, installer := futrxSetup(registry)
	id := futrxInstall(t, svc, "notes").ID
	before := *futrxView(t, svc, id).FutrxApp

	next := futrxApplication("notes", "two")
	next.Version, next.FutrxApp.Port = "2.0.0", 9100
	registry.set(next)
	installer.installErr = fmt.Errorf("%w; output: exit 3", applications.ErrFutrxAppRestored)
	installer.previous = true
	check := func(step string) {
		t.Helper()
		view := futrxView(t, svc, id)
		if view.Status != applications.StatusRunning || view.ApplicationVersion != "1.0.0" || *view.FutrxApp != before ||
			!strings.Contains(view.Error, "exit 3") || view.LaunchURL == "" {
			t.Fatalf("%s: %+v", step, view)
		}
	}
	if outcomes := svc.UpgradeProject(t.Context(), "p1"); len(outcomes) != 1 || outcomes[0].Error == "" {
		t.Fatalf("update: %+v", outcomes)
	}
	check("update")
	if _, err := svc.Stop(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Start(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	check("start")

	// Any other failure closes the address.
	installer.installErr, installer.previous = errors.New("no previous version"), false
	svc.UpgradeProject(t.Context(), "p1")
	if view := futrxView(t, svc, id); view.Status != applications.StatusError || view.LaunchURL != "" {
		t.Fatalf("failed update: %+v", view)
	}
}

func TestFutrxAppManifestRules(t *testing.T) {
	scopes := []applications.Scope{applications.ScopeProject}
	unit := &service.ApplicationService{Name: "worker", Command: []string{"/bin/worker"}}
	for want, app := range map[string]service.Application{
		"":                           {FutrxApp: &service.ApplicationFutrxApp{}},
		"both":                       {FutrxApp: &service.ApplicationFutrxApp{}, Service: unit, Web: &service.ApplicationWeb{Port: 8400, Subdomain: "x"}},
		"requires the project":       {FutrxApp: &service.ApplicationFutrxApp{}, Scopes: []applications.Scope{applications.ScopeGlobal}},
		"DNS label":                  {FutrxApp: &service.ApplicationFutrxApp{Subdomain: "a--b"}},
		"non-privileged":             {FutrxApp: &service.ApplicationFutrxApp{Port: 80}},
		"also used by":               {FutrxApp: &service.ApplicationFutrxApp{Port: 9000}, Service: unit, Socket: &service.ApplicationSocket{Port: 9000}},
		"service.name cannot start":  {FutrxApp: &service.ApplicationFutrxApp{}, Service: &service.ApplicationService{Name: "futrx-app-x", Command: []string{"/bin/x"}}},
		`unknown JSON field "build"`: {FutrxApp: &service.ApplicationFutrxApp{Build: "forged"}},
	} {
		app.ID, app.Name, app.Version = "example", "Example", "1"
		if app.Scopes == nil {
			app.Scopes = scopes
		}
		files := catalogApplicationFiles(t, app)
		files["applications/example/futrx-app/app.json"] = catalogFile(`{"name":"Example"}`)
		_, err := service.NewCatalog(files, nil)
		if (want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	// Source that is kept after the field is removed does no harm.
	kept := service.Application{ID: "example", Name: "Example", Version: "1", Scopes: scopes, Service: unit}
	files := catalogApplicationFiles(t, kept)
	files["applications/example/futrx-app/app.json"] = catalogFile("{}")
	if _, err := service.NewCatalog(files, nil); err != nil {
		t.Errorf("retained source: %v", err)
	}
	// The field without an app is a broken package.
	if err := catalogValidate(t, service.Application{ID: "example", Name: "Example", Version: "1", Scopes: scopes, FutrxApp: &service.ApplicationFutrxApp{}}); err == nil {
		t.Error("accepted a missing app.json")
	}
}

func TestPackagedFutrxAppIsVerified(t *testing.T) {
	data := string(staticBackendFixture(t))
	complete := map[string]string{
		"application.json":                             strings.Replace(uploadedManifest, `"id":`, `"futrxApp":{},"id":`, 1),
		"bin/futrx-app":                                data,
		"futrx-app/app.json":                           `{"name":"Uploaded","secrets":["TOKEN"]}`,
		"futrx-app/frontend/dist/index.html":           "<main>",
		"futrx-app/frontend/dist/build.txt":            "one",
		"futrx-app/frontend/dist/sw.js":                "//",
		"futrx-app/frontend/dist/manifest.webmanifest": "{}",
	}
	for want, edit := range map[string]func(map[string]string){
		"":                                   func(map[string]string) {},
		"missing futrx-app/frontend/dist/sw": func(files map[string]string) { delete(files, "futrx-app/frontend/dist/sw.js") },
		"unexpected file futrx-app/backend":  func(files map[string]string) { files["futrx-app/backend/main.go"] = "package main" },
		"must hold a JSON object":            func(files map[string]string) { files["futrx-app/app.json"] = "[]" },
		"requires futrxApp":                  func(files map[string]string) { files["application.json"] = uploadedManifest },
		"missing bin/futrx-app": func(files map[string]string) {
			delete(files, "bin/futrx-app")
			files["bin/host"] = data
		},
	} {
		files := maps.Clone(complete)
		edit(files)
		_, app := files["bin/futrx-app"]
		_, host := files["bin/host"]
		archive, err := io.ReadAll(zipOf(t, files))
		if err != nil {
			t.Fatal(err)
		}
		catalog, _, root := newTestRegistry(t)
		_, err = catalog.AddPackage(applications.PackageUpload{
			Archive: strings.NewReader(string(archive)), ReleaseID: "uploaded-app", ReleaseVersion: "1.0.0", ExpectedSHA256: binaryDigest(archive),
			Binary: &applications.BinaryRelease{Target: "linux/" + runtime.GOARCH, Host: host, FutrxApp: app, Size: int64(len(archive))},
		})
		if want != "" {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("want %q, got %v", want, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		release, err := catalog.FutrxAppFiles("uploaded-app")
		if err != nil || string(release["app"]) != data || len(release) != 6 {
			t.Fatalf("release files %v: %v", slices.Collect(maps.Keys(release)), err)
		}
		// Files that change on disk afterwards are never deployed.
		page := filepath.Join(root, "applications", "uploaded-app", "futrx-app", "frontend", "dist", "index.html")
		if err := os.WriteFile(page, []byte("changed"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := catalog.FutrxAppFiles("uploaded-app"); err == nil {
			t.Error("served changed files")
		}
	}
}

// futrxRunner runs the container script in folders under root, with fake
// system commands. "systemctl restart" fails for a release holding "broken".
func futrxRunner(t *testing.T) *managedRunner {
	t.Helper()
	runner := &managedRunner{newFakeRunner("project"), t.TempDir()}
	commands := filepath.Join(runner.root, "commands")
	for _, dir := range []string{commands, filepath.Join(runner.root, "units")} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"systemctl": `echo "$*" >> "$ROOT/calls"
for unit; do :; done
unit=${unit%.service}
release() { sed -n 's/^WorkingDirectory=//p' "$ROOT"/units/futrx-app-notes.service; }
case "$1 $*" in
  restart*|start*) if [ "$unit" = futrx-app-notes ] && grep -q broken "$(release)/app"; then rm -f "$ROOT/active.$unit"; exit 1; fi; touch "$ROOT/active.$unit" ;;
  enable*--now*) touch "$ROOT/active.$unit" ;;
  stop*|disable*--now*) [ -e "$ROOT/stuck" ] || rm -f "$ROOT/active.$unit" ;;
  is-active*) [ -e "$ROOT/active.$unit" ] ;;
  is-enabled*) exit 1 ;;
  show*) if [ -e "$ROOT/active.$unit" ]; then echo active; else echo inactive; fi ;;
esac`,
		"curl":       `case "$*" in *build.txt) cat "$(sed -n 's/^WorkingDirectory=//p' "$ROOT"/units/futrx-app-notes.service)/frontend/dist/build.txt" ;; esac`,
		"ss":         `cat "$ROOT/listening" 2>/dev/null || true`,
		"journalctl": `echo journal of the app`,
		"sleep":      `:`,
	} {
		if err := os.WriteFile(filepath.Join(commands, name), []byte("#!/bin/sh\nROOT="+runner.root+"\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", commands+":"+os.Getenv("PATH"))
	return runner
}

// futrxCatalog holds one release of an application called notes.
type futrxCatalog struct {
	*service.Catalog
	files map[string][]byte
}

func (c *futrxCatalog) FutrxAppFiles(string) (map[string][]byte, error) {
	return maps.Clone(c.files), nil
}

func TestFutrxAppReleasesInTheContainer(t *testing.T) {
	runner := futrxRunner(t)
	catalog, _, _ := newTestRegistry(t)
	source := &futrxCatalog{catalog, map[string][]byte{}}
	installer := containerinstall.New(runner, source, nil).WithPublicHost("remote.test")
	spec := service.InstallSpec{Application: futrxApplication("notes", ""), Instance: applications.Instance{
		ApplicationID: "notes", ApplicationVersion: "1.0.0", Scope: applications.ScopeProject, ContainerName: "project",
		FutrxApp: &applications.FutrxAppInstance{Subdomain: "notes", Port: 18100, Build: "one"},
	}}
	release := func(build, app string) error {
		source.files = map[string][]byte{
			"app": []byte(app), "app.json": []byte(`{"name":"Notes","port":1,"secrets":["TOKEN"],"frameAncestors":["https://*"]}`),
			"frontend/dist/build.txt": []byte(build),
		}
		spec.Application.FutrxApp = &service.ApplicationFutrxApp{Build: build}
		return installer.Install(t.Context(), spec)
	}
	live := func(name string) string {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(runner.root, "releases", "notes", "live", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}

	if err := release("one", "broken"); err == nil || errors.Is(err, applications.ErrFutrxAppRestored) || !strings.Contains(err.Error(), "journal of the app") {
		t.Fatalf("first broken release: %v", err)
	}
	if _, err := os.Stat(filepath.Join(runner.root, "units", "futrx-app-notes.service")); !os.IsNotExist(err) {
		t.Fatal("a failed first installation left its unit")
	}
	if err := release("one", "works"); err != nil {
		t.Fatal(err)
	}
	if config := live("app.json"); !strings.Contains(config, `"host": "remote.test"`) || !strings.Contains(config, `"port": 18100`) || strings.Contains(config, "https://*") {
		t.Fatalf("runtime app.json: %s", config)
	}
	unit := live("unit.service")
	for _, line := range []string{"Type=notify", "Restart=always", "RestartSec=2s", "WatchdogSec=150", "MemoryMax=512M", "EnvironmentFile=-" + runner.root + "/workspace/.env", "PORT=18100"} {
		if !strings.Contains(unit, line) {
			t.Errorf("unit lacks %s:\n%s", line, unit)
		}
	}
	if err := release("two", "broken"); !errors.Is(err, applications.ErrFutrxAppRestored) {
		t.Fatalf("broken update: %v", err)
	}
	if live("build") != "one\n" {
		t.Fatal("the broken release is live")
	}
	spec.Application.FutrxApp = &service.ApplicationFutrxApp{Build: "one"}
	if state, err := installer.InspectProjectApp(t.Context(), spec); err != nil || !state.Healthy {
		t.Fatalf("previous release: %+v %v", state, err)
	}

	// A server that does not stop is reported, and stopping again works.
	stuck := filepath.Join(runner.root, "stuck")
	if err := os.WriteFile(stuck, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := installer.Stop(t.Context(), spec); err == nil || !strings.Contains(err.Error(), "is still active") {
		t.Fatalf("stuck server: %v", err)
	}
	if err := os.Remove(stuck); err != nil {
		t.Fatal(err)
	}
	if err := installer.Stop(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	if state, err := installer.InspectProjectApp(t.Context(), spec); err != nil || !state.Installed || state.Healthy {
		t.Fatalf("stopped release: %+v %v", state, err)
	}
	// Another program took the port meanwhile.
	listening := filepath.Join(runner.root, "listening")
	if err := os.WriteFile(listening, []byte("LISTEN 0 128 0.0.0.0:18100 0.0.0.0:*\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := installer.Start(t.Context(), spec); err == nil || !strings.Contains(err.Error(), "used by something else") {
		t.Fatalf("busy port: %v", err)
	}
	if used, err := installer.FutrxAppPorts(t.Context(), "project"); err != nil || !used[18100] {
		t.Fatalf("used ports %v: %v", used, err)
	}
	if err := os.Remove(listening); err != nil {
		t.Fatal(err)
	}
	if err := installer.Start(t.Context(), spec); err != nil {
		t.Fatal(err)
	}

	if err := installer.Uninstall(t.Context(), spec); err != nil {
		t.Fatal(err)
	}
	for path, kept := range map[string]bool{"releases/notes": false, "units/futrx-app-notes.service": false, "idle/futrx-app-notes": false, "data/notes": true} {
		if _, err := os.Stat(filepath.Join(runner.root, path)); (err == nil) != kept {
			t.Errorf("%s kept = %v, want %v", path, err == nil, kept)
		}
	}
}
