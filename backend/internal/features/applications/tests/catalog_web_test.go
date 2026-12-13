package tests

import (
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

func TestSocketRequiresAProjectServiceAndAnUnprivilegedPort(t *testing.T) {
	valid := service.Application{
		ID: "viewer", Name: "Viewer", Version: "1", Scopes: []applications.Scope{applications.ScopeProject},
		Socket:  &service.ApplicationSocket{Port: 8856},
		Service: &service.ApplicationService{Name: "viewer", Command: []string{"/usr/bin/viewer"}},
	}
	if err := catalogValidate(t, valid); err != nil {
		t.Fatalf("valid socket manifest: %v", err)
	}

	privileged := valid
	privileged.Socket = &service.ApplicationSocket{Port: 80}
	if err := catalogValidate(t, privileged); err == nil || !strings.Contains(err.Error(), "socket.port requires") {
		t.Error("accepted a privileged socket port")
	}
	zero := valid
	zero.Socket = &service.ApplicationSocket{}
	if err := catalogValidate(t, zero); err == nil || !strings.Contains(err.Error(), "socket.port requires") {
		t.Error("accepted a socket without a port")
	}
	noService := valid
	noService.Service = nil
	if err := catalogValidate(t, noService); err == nil || !strings.Contains(err.Error(), "socket.port requires") {
		t.Error("accepted a socket without a service")
	}
	global := valid
	global.Scopes = []applications.Scope{applications.ScopeGlobal}
	if err := catalogValidate(t, global); err == nil || !strings.Contains(err.Error(), "socket.port requires") {
		t.Error("accepted a socket on a global-only application")
	}
	dedicated := valid
	dedicated.Scopes = []applications.Scope{applications.ScopeProject, applications.ScopeGlobal}
	dedicated.GloballyInstalledInsideContainers = false
	if err := catalogValidate(t, dedicated); err == nil || !strings.Contains(err.Error(), "socket.port requires") {
		t.Error("accepted a socket for a dedicated global container")
	}
}

func TestCloningAnApplicationCopiesItsSocket(t *testing.T) {
	valid := service.Application{
		ID: "viewer", Name: "Viewer", Version: "1", Scopes: []applications.Scope{applications.ScopeProject},
		Socket:  &service.ApplicationSocket{Port: 8856},
		Service: &service.ApplicationService{Name: "viewer", Command: []string{"/usr/bin/viewer"}},
	}
	catalog, err := service.NewCatalog(catalogApplicationFiles(t, valid), nil)
	if err != nil {
		t.Fatal(err)
	}
	cloned, _ := catalog.Get("viewer")
	cloned.Socket.Port = 9999
	if original, _ := catalog.Get("viewer"); original.Socket.Port != 8856 {
		t.Fatal("a caller changed the catalog's socket through a clone")
	}
}

func TestWebRouteRequiresProjectService(t *testing.T) {
	valid := service.Application{
		ID: "editor", Name: "Editor", Version: "1", Scopes: []applications.Scope{applications.ScopeProject},
		Web:     &service.ApplicationWeb{Port: 8400, Subdomain: "editor"},
		Service: &service.ApplicationService{Name: "editor", Command: []string{"/usr/bin/editor"}},
	}
	if err := catalogValidate(t, valid); err != nil {
		t.Fatalf("valid web manifest: %v", err)
	}
	mismatched := valid
	web := *valid.Web
	web.Port = 80
	mismatched.Web = &web
	if err := catalogValidate(t, mismatched); err == nil || !strings.Contains(err.Error(), "web.port requires") {
		t.Fatal("accepted privileged web port")
	}
	missingService := valid
	missingService.Service = nil
	if err := catalogValidate(t, missingService); err == nil || !strings.Contains(err.Error(), "web.port requires") {
		t.Fatal("accepted web route without a service")
	}
	global := valid
	global.Scopes = []applications.Scope{applications.ScopeGlobal}
	if err := catalogValidate(t, global); err == nil || !strings.Contains(err.Error(), "web.port requires") {
		t.Fatal("accepted global web route")
	}
	everyProject := valid
	everyProject.Scopes = []applications.Scope{applications.ScopeProject, applications.ScopeGlobal}
	everyProject.GloballyInstalledInsideContainers = true
	if err := catalogValidate(t, everyProject); err != nil {
		t.Fatalf("global install into project containers: %v", err)
	}
	dedicated := everyProject
	dedicated.GloballyInstalledInsideContainers = false
	if err := catalogValidate(t, dedicated); err == nil || !strings.Contains(err.Error(), "web.port requires") {
		t.Fatal("accepted web route for a dedicated global container")
	}
}

func TestWebSubdomainValidation(t *testing.T) {
	for _, label := range []string{"code", "editor-2", "9"} {
		if !service.ValidWebSubdomain(label) {
			t.Errorf("rejected valid label %q", label)
		}
	}
	for _, label := range []string{"", "code--editor", "Code", "a.b", "-code", "code-", "a_b", "code/evil", "*", strings.Repeat("a", 64)} {
		app := service.Application{ID: "editor", Name: "Editor", Version: "1", Scopes: []applications.Scope{applications.ScopeProject}, Web: &service.ApplicationWeb{Port: 8400, Subdomain: label}, Service: &service.ApplicationService{Name: "editor", Command: []string{"/usr/bin/editor"}}}
		if err := catalogValidate(t, app); err == nil || !strings.Contains(err.Error(), "web.subdomain must be") {
			t.Errorf("accepted invalid label %q", label)
		}
	}
}

// A half-declared mapping produces a destination the store cannot use, so it is
// rejected when the catalog loads rather than on someone's host.
func TestRegistryRejectsIncompleteApplicationDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name        string
		application service.Application
		want        string
	}{
		{
			name: "a host tool without a checksum",
			application: service.Application{Name: "Test", Install: "infra/install.sh", Scopes: []applications.Scope{applications.ScopeProject}, HostTools: []service.HostTool{{
				Name:      "tool",
				Version:   "1",
				Downloads: map[string]service.HostToolDownload{"amd64": {URL: "https://example.invalid/tool"}},
			}}},
			want: "needs a hex sha256 digest",
		},
		{
			name: "a host tool on an application that provisions nothing",
			application: service.Application{Name: "Test", Scopes: []applications.Scope{applications.ScopeProject}, UI: &service.ApplicationUI{}, HostTools: []service.HostTool{{
				Name:      "tool",
				Version:   "1",
				Downloads: map[string]service.HostToolDownload{"amd64": {URL: "https://example.invalid/tool", SHA256: "00"}},
			}}},
			want: "host tools require a provisioned application",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := catalogValidate(t, tc.application); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("validate = %v, want an error containing %q", err, tc.want)
			}
		})
	}
}
