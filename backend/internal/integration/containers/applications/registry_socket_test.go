package applications

import (
	"testing"

	apps "github.com/futrx-com/remote.futrx.com/internal/features/applications"
	svc "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

func TestSocketRequiresAProjectServiceAndAnUnprivilegedPort(t *testing.T) {
	valid := svc.Application{
		ID: "viewer", Name: "Viewer", Version: "1", Scopes: []svc.Scope{apps.ScopeProject},
		Socket:  &svc.ApplicationSocket{Port: 8856},
		Service: &svc.ApplicationService{Name: "viewer", Command: []string{"/usr/bin/viewer"}},
	}
	if err := validateApplication(valid); err != nil {
		t.Fatalf("valid socket manifest: %v", err)
	}

	privileged := valid
	privileged.Socket = &svc.ApplicationSocket{Port: 80}
	if err := validateApplication(privileged); err == nil {
		t.Error("accepted a privileged socket port")
	}
	zero := valid
	zero.Socket = &svc.ApplicationSocket{}
	if err := validateApplication(zero); err == nil {
		t.Error("accepted a socket without a port")
	}
	noService := valid
	noService.Service = nil
	if err := validateApplication(noService); err == nil {
		t.Error("accepted a socket without a service")
	}
	global := valid
	global.Scopes = []svc.Scope{apps.ScopeGlobal}
	if err := validateApplication(global); err == nil {
		t.Error("accepted a socket on a global-only application")
	}
	dedicated := valid
	dedicated.Scopes = []svc.Scope{apps.ScopeProject, apps.ScopeGlobal}
	dedicated.GloballyInstalledInsideContainers = false
	if err := validateApplication(dedicated); err == nil {
		t.Error("accepted a socket for a dedicated global container")
	}
}

func TestCloningAnApplicationCopiesItsSocket(t *testing.T) {
	original := svc.Application{ID: "viewer", Socket: &svc.ApplicationSocket{Port: 8856}}
	cloned := cloneApplication(original)
	cloned.Socket.Port = 9999
	if original.Socket.Port != 8856 {
		t.Fatal("a caller changed the catalog's socket through a clone")
	}
}
