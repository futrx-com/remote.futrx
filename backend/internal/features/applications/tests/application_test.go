package tests

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

func TestApplicationJSONReportsCapabilitiesWithoutAType(t *testing.T) {
	application := service.Application{
		ID:      "complete",
		Name:    "Complete",
		Install: "infra/install.sh",
		Port:    service.Port{Internal: 8080},
		Backend: &service.ApplicationBackend{},
	}

	raw, err := json.Marshal(application)
	if err != nil {
		t.Fatalf("marshal application: %v", err)
	}
	jsonText := string(raw)
	if strings.Contains(jsonText, `"type"`) {
		t.Fatalf("application JSON still exposes a type: %s", jsonText)
	}
	if !strings.Contains(jsonText, `"needsContainer":true`) || !strings.Contains(jsonText, `"needsPort":true`) {
		t.Fatalf("application JSON does not expose inferred capabilities: %s", jsonText)
	}
}

// A UI-only application provisions nothing and exposes nothing; a service
// without a declared port reaches a container but claims no host port.
func TestApplicationCapabilitiesFollowTheLayout(t *testing.T) {
	uiOnly := service.Application{ID: "ui", UI: &service.ApplicationUI{}}
	if uiOnly.NeedsContainer() || uiOnly.NeedsPort() || uiOnly.ServiceName() != "" {
		t.Fatalf("ui-only application claims infrastructure: %+v", uiOnly)
	}
	raw, err := json.Marshal(uiOnly)
	if err != nil || !strings.Contains(string(raw), `"needsContainer":false`) || !strings.Contains(string(raw), `"needsPort":false`) {
		t.Fatalf("ui-only JSON = %s, %v", raw, err)
	}

	portless := service.Application{Service: &service.ApplicationService{Name: "agent"}}
	if !portless.NeedsContainer() || portless.NeedsPort() || portless.ServiceName() != "agent" {
		t.Fatalf("portless service capabilities wrong: %+v", portless)
	}
	program := service.Application{Container: &service.ApplicationContainer{BuildVersion: "1+abc"}, Port: service.Port{Internal: 80}}
	if !program.NeedsContainer() || !program.NeedsPort() {
		t.Fatalf("container program capabilities wrong: %+v", program)
	}

	scoped := service.Application{Scopes: []applications.Scope{applications.ScopeProject}}
	if !scoped.SupportsScope(applications.ScopeProject) || scoped.SupportsScope(applications.ScopeGlobal) {
		t.Fatal("SupportsScope ignored the declared scopes")
	}
	for scope, valid := range map[applications.Scope]bool{
		applications.ScopeGlobal: true, applications.ScopeProject: true, "host": false, "": false,
	} {
		if scope.Valid() != valid {
			t.Errorf("Scope(%q).Valid() = %v", scope, !valid)
		}
	}
	for access, valid := range map[service.BackendAccess]bool{
		applications.BackendAccessRegistered: true, applications.BackendAccessAdmin: true, "everyone": false, "": false,
	} {
		if access.Valid() != valid {
			t.Errorf("BackendAccess(%q).Valid() = %v", access, !valid)
		}
	}
}

func TestBackendPolicyDefaultsAndBounds(t *testing.T) {
	for _, tc := range []struct {
		timeout, want int
	}{
		{0, applications.DefaultBackendTimeoutMS},
		{-5, applications.DefaultBackendTimeoutMS},
		{2500, 2500},
		{applications.MaxBackendTimeoutMS + 1, applications.MaxBackendTimeoutMS},
	} {
		if got := (service.ApplicationBackend{TimeoutMS: tc.timeout}).Timeout(); got != tc.want {
			t.Errorf("Timeout(%d) = %d, want %d", tc.timeout, got, tc.want)
		}
	}
	if got := (service.ApplicationBackend{}).Audience(); got != applications.BackendAccessRegistered {
		t.Errorf("default audience = %q", got)
	}
	if got := (service.ApplicationBackend{Access: applications.BackendAccessAdmin}).Audience(); got != applications.BackendAccessAdmin {
		t.Errorf("admin audience = %q", got)
	}
}

// The catalog, its UI assets, and the admin gate are served straight from the
// registry and the caller the transport resolved.
func TestCatalogUIAssetsAndAdminGate(t *testing.T) {
	application := service.Application{ID: "panel", Name: "Panel", UI: &service.ApplicationUI{Entry: "main.js"}}
	s := service.New(&svcSingleRegistry{application: application}, &svcFakeStore{}, nil, nil, nil)

	if catalog := s.Catalog(); len(catalog) != 1 || catalog[0].ID != "panel" {
		t.Fatalf("catalog = %+v", catalog)
	}
	if asset, ok := s.UIAsset("panel", "main.js"); !ok || string(asset) != "panel/main.js" {
		t.Fatalf("asset = %q, %v", asset, ok)
	}
	if _, ok := s.UIAsset("other", "main.js"); ok {
		t.Fatal("an unknown application served an asset")
	}
	if err := s.AuthorizeAdmin(svcCaller("admin@example.com", true)); err != nil {
		t.Fatalf("admin refused: %v", err)
	}
	if err := s.AuthorizeAdmin(svcCaller("user@example.com", false)); err != applications.ErrAdminRequired {
		t.Fatalf("non-admin = %v, want ErrAdminRequired", err)
	}
	if _, err := s.ApplyMarketplace(context.Background(), svcCaller("user@example.com", false), "panel", "1"); err != applications.ErrAdminRequired {
		t.Fatalf("non-admin marketplace apply = %v, want ErrAdminRequired", err)
	}
}
