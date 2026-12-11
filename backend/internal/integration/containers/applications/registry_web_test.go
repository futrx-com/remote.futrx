package applications

import (
	"strings"
	"testing"

	apps "github.com/futrx-com/remote.futrx.com/internal/features/applications"
	svc "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

func TestWebRouteRequiresProjectService(t *testing.T) {
	valid := svc.Application{
		ID: "editor", Name: "Editor", Version: "1", Scopes: []svc.Scope{apps.ScopeProject},
		Web:     &svc.ApplicationWeb{Port: 8400, Subdomain: "editor"},
		Service: &svc.ApplicationService{Name: "editor", Command: []string{"/usr/bin/editor"}},
	}
	if err := validateApplication(valid); err != nil {
		t.Fatalf("valid web manifest: %v", err)
	}
	mismatched := valid
	web := *valid.Web
	web.Port = 80
	mismatched.Web = &web
	if err := validateApplication(mismatched); err == nil {
		t.Fatal("accepted privileged web port")
	}
	missingService := valid
	missingService.Service = nil
	if err := validateApplication(missingService); err == nil {
		t.Fatal("accepted web route without a service")
	}
	global := valid
	global.Scopes = []svc.Scope{apps.ScopeGlobal}
	if err := validateApplication(global); err == nil {
		t.Fatal("accepted global web route")
	}
	everyProject := valid
	everyProject.Scopes = []svc.Scope{apps.ScopeProject, apps.ScopeGlobal}
	everyProject.GloballyInstalledInsideContainers = true
	if err := validateApplication(everyProject); err != nil {
		t.Fatalf("global install into project containers: %v", err)
	}
	dedicated := everyProject
	dedicated.GloballyInstalledInsideContainers = false
	if err := validateApplication(dedicated); err == nil {
		t.Fatal("accepted web route for a dedicated global container")
	}
}

func TestWebSubdomainValidation(t *testing.T) {
	for _, label := range []string{"code", "editor-2", "9"} {
		if !svc.ValidWebSubdomain(label) {
			t.Errorf("rejected valid label %q", label)
		}
	}
	for _, label := range []string{"", "code--editor", "Code", "a.b", "-code", "code-", "a_b", "code/evil", "*", strings.Repeat("a", 64)} {
		app := svc.Application{ID: "editor", Name: "Editor", Version: "1", Scopes: []svc.Scope{apps.ScopeProject}, Web: &svc.ApplicationWeb{Port: 8400, Subdomain: label}, Service: &svc.ApplicationService{Name: "editor", Command: []string{"/usr/bin/editor"}}}
		if err := validateApplication(app); err == nil {
			t.Errorf("accepted invalid label %q", label)
		}
	}
}
