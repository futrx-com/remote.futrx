package tests

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// The shipped catalog and the fixture catalog are held to the same rules, so an
// application distributed outside this repository is checked exactly as one
// embedded in it.
func TestRegistryLoadsCatalog(t *testing.T) {
	for _, tc := range []struct {
		name string
		load func() (*service.Catalog, error)
		// wantApplications is false for the shipped catalog: this repository holds
		// the format, not the apps, so applications/ may legitimately contain only
		// docs/. What is still worth asserting there is that such a catalog
		// loads at all rather than failing startup. The fixture catalog is the
		// one that must be non-empty — it exists to carry the invariants.
		wantApplications bool
	}{
		{"shipped", func() (*service.Catalog, error) { return service.NewCatalog(service.EmbeddedCatalog(), nil) }, false},
		{"fixture", func() (*service.Catalog, error) { return service.NewCatalog(fixtureCatalog(), nil) }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := tc.load()
			if err != nil {
				t.Fatalf("load registry: %v", err)
			}
			assertCatalogInvariants(t, r, tc.wantApplications)
		})
	}
}

func TestRegistryRejectsInvalidUninstallScripts(t *testing.T) {
	for _, path := range []string{"../other/uninstall.sh", "infra/missing.sh"} {
		t.Run(path, func(t *testing.T) {
			catalog := fixtureCatalog()
			manifest := string(catalog["applications/"+fixtureService+"/application.json"].Data)
			manifest = strings.Replace(manifest, `"version": "1.0.0",`, `"version": "1.0.0", "uninstall": "`+path+`",`, 1)
			catalog["applications/"+fixtureService+"/application.json"] = &fstest.MapFile{Data: []byte(manifest)}
			if _, err := service.NewCatalog(catalog, nil); err == nil {
				t.Fatal("accepted an invalid or missing uninstall script")
			}
		})
	}
}

// assertCatalogInvariants checks what every loaded application must offer.
func assertCatalogInvariants(t *testing.T, r *service.Catalog, wantApplications bool) {
	t.Helper()
	loaded := r.List()
	if wantApplications && len(loaded) == 0 {
		t.Fatal("expected at least one application in catalog")
	}
	for _, application := range loaded {
		if application.ID == "" || application.Name == "" {
			t.Errorf("application missing id/name: %+v", application)
		}
		if len(application.Scopes) == 0 {
			t.Errorf("application %s has no scopes", application.ID)
		}
		if application.Install != "" || application.Container != nil {
			if _, ok := r.Script(application.ID); !ok {
				t.Errorf("application %s missing install script", application.ID)
			}
		}
		if application.Uninstall != "" {
			if _, ok := r.UninstallScript(application.ID); !ok {
				t.Errorf("application %s missing uninstall script", application.ID)
			}
		}
		if application.NeedsPort() {
			if application.Port.Internal <= 0 {
				t.Errorf("application %s has invalid internal port %d", application.ID, application.Port.Internal)
			}
		}
		if application.Backend != nil {
			if _, ok := r.BackendSource(application.ID); !ok {
				t.Errorf("application %s exposes no backend source", application.ID)
			}
		}
	}
}

// Every directory beside the applications is loaded as one, so a reserved name that
// stopped being skipped would fail to validate and take the whole catalog —
// and the server — down at startup. The shipped catalog carries no such
// directory today, so the fixture supplies one: the guard has to hold for
// whatever a catalog is later given, not for what happens to ship now.
func TestRegistrySkipsReservedDirectories(t *testing.T) {
	catalog := fixtureCatalog()
	for _, name := range []string{"docs"} {
		catalog["applications/"+name+"/README.md"] = &fstest.MapFile{Data: []byte("# not an application\n")}
	}
	r, err := service.NewCatalog(catalog, nil)
	if err != nil {
		t.Fatalf("load registry: %v", err)
	}
	for _, name := range []string{"docs"} {
		if _, ok := r.Get(name); ok {
			t.Errorf("reserved directory %q was loaded as an application", name)
		}
		for _, application := range r.List() {
			if application.ID == name {
				t.Errorf("reserved directory %q appears in the catalog", name)
			}
		}
	}
}

func TestRegistryInfersApplicationCapabilities(t *testing.T) {
	r := testRegistry(t)
	for id, want := range map[string]struct{ container, port, backend bool }{
		fixtureService:  {true, true, false},
		fixturePortless: {true, false, false},
		fixtureBackend:  {false, false, true},
	} {
		application, ok := r.Get(id)
		if !ok {
			t.Errorf("missing application %s", id)
			continue
		}
		got := struct{ container, port, backend bool }{application.NeedsContainer(), application.NeedsPort(), application.Backend != nil}
		if got != want {
			t.Errorf("%s capabilities = %+v, want %+v", id, got, want)
		}
	}
}

func TestRegistryCombinesInfrastructureAndBackend(t *testing.T) {
	catalog := fixtureCatalog()
	catalog["applications/"+fixtureService+"/backend/main.go"] = &fstest.MapFile{
		Data: []byte("package main\n\nfunc main() {}\n"),
	}
	r, err := service.NewCatalog(catalog, nil)
	if err != nil {
		t.Fatalf("load combined application: %v", err)
	}
	application, ok := r.Get(fixtureService)
	if !ok {
		t.Fatal("combined application is missing")
	}
	if !application.NeedsContainer() || !application.NeedsPort() || application.Backend == nil {
		t.Fatalf("capabilities were not combined: %+v", application)
	}
}

func TestValidateRejectsBadApplications(t *testing.T) {
	base := func() service.Application {
		return service.Application{
			Name: "Test", Version: "1.0.0", Install: "infra/install.sh",
			Scopes: []applications.Scope{applications.ScopeGlobal}, Port: service.Port{Internal: 1234},
		}
	}
	for _, tc := range []struct {
		name   string
		mutate func(*service.Application)
		want   string
	}{
		{"no version", func(i *service.Application) { i.Version = "" }, "missing version"},
		{"blank version", func(i *service.Application) { i.Version = "   " }, "missing version"},
		{"missing scopes", func(i *service.Application) { i.Scopes = nil }, "missing scopes"},
		{"port without infra", func(i *service.Application) { i.Install = "" }, "port and healthcheck require a container capability"},
		{"healthcheck without internal port", func(i *service.Application) { i.Port.Internal = 0; i.Healthcheck.Command = "true" },
			"healthcheck require port.internal"},
		{"service without command", func(i *service.Application) {
			i.Service = &service.ApplicationService{Name: "unit"}
		}, "service.command must start with an absolute executable path"},
		{"service name with suffix", func(i *service.Application) {
			i.Service = &service.ApplicationService{Name: "unit.service", Command: []string{"/usr/local/bin/unit"}}
		}, "service.name must be a valid unit name"},
		{"service with relative executable", func(i *service.Application) {
			i.Service = &service.ApplicationService{Name: "unit", Command: []string{"unit"}}
		}, "service.command must start with an absolute executable path"},
		{"service environment references undeclared input", func(i *service.Application) {
			i.Service = &service.ApplicationService{
				Name: "unit", Command: []string{"/usr/local/bin/unit"},
				Environment: []service.ServiceEnvironment{{Key: "TOKEN_B64", FromEnv: "TOKEN", Encoding: "base64"}},
			}
		}, "references undeclared env"},
		{"no capabilities", func(i *service.Application) { i.Install = ""; i.Port = service.Port{} }, "application has no infra, backend, ui, or skills"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			application := base()
			tc.mutate(&application)
			if err := catalogValidate(t, application); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("validate = %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

func TestInfrastructureApplicationCanInstallWithoutExposingAPort(t *testing.T) {
	r := testRegistry(t)
	application, ok := r.Get(fixturePortless)
	if !ok {
		t.Fatal("expected the portless fixture application")
	}
	if !application.NeedsContainer() {
		t.Error("infrastructure must reach a container")
	}
	if application.NeedsPort() {
		t.Error("portless infrastructure must not need a host port")
	}
	if application.Port.Internal != 0 {
		t.Errorf("internal port = %d, want none", application.Port.Internal)
	}
	if _, ok := r.Script(application.ID); !ok {
		t.Error("portless infrastructure must ship an install script")
	}
	if application.SupportsScope(applications.ScopeGlobal) {
		t.Error("the fixture must not offer undeclared global scope")
	}
	if !application.SupportsScope(applications.ScopeProject) {
		t.Error("the fixture must offer its declared project scope")
	}
	// Stop and uninstall act on the unit, so infrastructure that provisions a
	// long-running thing has to name one.
	if application.Service == nil {
		t.Error("supervised infrastructure must name its systemd unit")
	}
}

func TestValidateAcceptsInfrastructureWithoutAPort(t *testing.T) {
	application := service.Application{
		Name:    "Worker",
		Version: "1.0.0",
		Install: "infra/install.sh",
		Scopes:  []applications.Scope{applications.ScopeProject},
		Service: &service.ApplicationService{Name: "unit", Command: []string{"/usr/local/bin/worker"}},
	}
	if err := catalogValidate(t, application); err != nil {
		t.Errorf("validate(portless infrastructure) = %v, want nil", err)
	}
}

func TestValidateAcceptsADeclarativeServiceWithoutAnInstallScript(t *testing.T) {
	application := service.Application{
		Name:    "Worker",
		Version: "1.0.0",
		Scopes:  []applications.Scope{applications.ScopeProject},
		Service: &service.ApplicationService{
			Name: "worker", Command: []string{"/usr/local/bin/worker"},
		},
	}
	if err := catalogValidate(t, application); err != nil {
		t.Errorf("validate(declarative service) = %v, want nil", err)
	}
	if !application.NeedsContainer() {
		t.Error("a declarative service must provision a container")
	}
}

func TestRegistryGetKnownApplication(t *testing.T) {
	r := testRegistry(t)
	application, ok := r.Get(fixtureService)
	if !ok {
		t.Fatal("expected the fixture service application")
	}
	if !application.SupportsScope(applications.ScopeGlobal) || !application.SupportsScope(applications.ScopeProject) {
		t.Errorf("application should support both scopes, got %v", application.Scopes)
	}
	if application.Port.Internal != 5432 {
		t.Errorf("internal port = %d, want 5432", application.Port.Internal)
	}
}
