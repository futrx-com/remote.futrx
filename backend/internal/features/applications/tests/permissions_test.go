package tests

import (
	"reflect"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// permissionApp is a valid application with one project permission.
func permissionApp() service.Application {
	return service.Application{
		ID:      "example",
		Name:    "Permissions",
		Version: "1",
		Scopes:  []applications.Scope{applications.ScopeProject, applications.ScopeGlobal},
		Backend: &service.ApplicationBackend{},
		Permissions: []service.ApplicationPermission{
			{Action: "export", Description: "Export data.", Scope: "project"},
		},
	}
}

func TestStrictManifestAcceptsPermissions(t *testing.T) {
	catalog := fstestCatalog(t, `{
		"name": "Example", "version": "1", "scopes": ["project", "global"],
		"backend": {},
		"permissions": [
			{"action": "use", "description": "Open it.", "scope": "project", "baseline": "project-member"},
			{"action": "host-use", "description": "Open the host.", "scope": "platform"}
		]
	}`)
	application, ok := catalog.Get("example")
	if !ok {
		t.Fatal("application did not load")
	}
	want := []service.ApplicationPermission{
		{Action: "use", Description: "Open it.", Scope: "project", Baseline: "project-member"},
		{Action: "host-use", Description: "Open the host.", Scope: "platform"},
	}
	if !reflect.DeepEqual(application.Permissions, want) {
		t.Fatalf("permissions = %+v, want %+v", application.Permissions, want)
	}
}

func TestStrictManifestRejectsUnknownPermissionField(t *testing.T) {
	err := catalogDecode([]byte(`{"permissions":[{"action":"a","descripton":"x"}]}`))
	if err == nil || !strings.Contains(err.Error(), `unknown JSON field "descripton"`) {
		t.Fatalf("decode = %v", err)
	}
}

func TestLegacyManifestSchemaDoesNotGainPermissions(t *testing.T) {
	catalog := catalogPersisted(t, map[string]string{
		"legacy/application.json": `{"ID":"legacy","name":"Legacy","version":"1","scopes":["project"],
			"oldUnknownField":true,
			"permissions":[{"action":"use","description":"Open it.","scope":"project"}],
			"ui":{"entry":"main.js"}}`,
		"legacy/ui/main.js": "export default function () {}\n",
	})
	application, ok := catalog.Get("legacy")
	if !ok {
		t.Fatalf("legacy package did not load: %+v", catalog.Packages())
	}
	if len(application.Permissions) != 0 {
		t.Fatalf("legacy schema activated permissions: %+v", application.Permissions)
	}
}

func TestValidatePermissionsRejections(t *testing.T) {
	many := make([]service.ApplicationPermission, applications.MaxApplicationPermissions+1)
	for i := range many {
		many[i] = service.ApplicationPermission{
			Action: "a" + strings.Repeat("b", i), Description: "d", Scope: "project",
		}
	}
	for _, test := range []struct {
		name   string
		mutate func(*service.Application)
		want   string
	}{
		{"count", func(a *service.Application) { a.Permissions = many }, "permissions must not contain more than"},
		{"action uppercase", func(a *service.Application) { a.Permissions[0].Action = "Export" }, "permissions[0].action"},
		{"action empty", func(a *service.Application) { a.Permissions[0].Action = "" }, "permissions[0].action"},
		{"action leading digit", func(a *service.Application) { a.Permissions[0].Action = "1x" }, "permissions[0].action"},
		{"action double hyphen", func(a *service.Application) { a.Permissions[0].Action = "a--b" }, "permissions[0].action"},
		{"action dot", func(a *service.Application) { a.Permissions[0].Action = "a.b" }, "permissions[0].action"},
		{"duplicate", func(a *service.Application) {
			a.Permissions = append(a.Permissions, a.Permissions[0])
		}, "permissions[1].action"},
		{"description empty", func(a *service.Application) { a.Permissions[0].Description = "  " }, "permissions[0].description"},
		{"description long", func(a *service.Application) {
			a.Permissions[0].Description = strings.Repeat("é", applications.MaxPermissionDescriptionRunes+1)
		}, "permissions[0].description"},
		{"project scope without project app scope", func(a *service.Application) {
			a.Scopes = []applications.Scope{applications.ScopeGlobal}
		}, "permissions[0].scope"},
		{"platform scope without global app scope", func(a *service.Application) {
			a.Scopes = []applications.Scope{applications.ScopeProject}
			a.Permissions[0].Scope = "platform"
		}, "permissions[0].scope"},
		{"unknown scope", func(a *service.Application) { a.Permissions[0].Scope = "provider-account" }, "permissions[0].scope"},
		{"baseline unknown", func(a *service.Application) { a.Permissions[0].Baseline = "everyone" }, "permissions[0].baseline"},
		{"project-member on platform", func(a *service.Application) {
			a.Permissions[0].Scope = "platform"
			a.Permissions[0].Baseline = "project-member"
		}, "permissions[0].baseline"},
		{"use at platform scope", func(a *service.Application) {
			a.Permissions[0].Action = "use"
			a.Permissions[0].Scope = "platform"
		}, "reserved action"},
		{"host-use at project scope", func(a *service.Application) {
			a.Permissions[0].Action = "host-use"
		}, "reserved action"},
		{"id is not a key segment", func(a *service.Application) { a.ID = "1app" }, "valid permission key segment"},
		{"key too long", func(a *service.Application) {
			a.ID = strings.Repeat("a", 60)
			a.Permissions[0].Action = strings.Repeat("b", 40)
		}, "longer than 100"},
	} {
		t.Run(test.name, func(t *testing.T) {
			application := permissionApp()
			test.mutate(&application)
			err := catalogValidate(t, application)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("validate = %v, want error containing %q", err, test.want)
			}
		})
	}
}

func TestValidatePermissionsAcceptsBoundaries(t *testing.T) {
	application := permissionApp()
	application.Permissions = nil
	for i := 0; i < applications.MaxApplicationPermissions; i++ {
		application.Permissions = append(application.Permissions, service.ApplicationPermission{
			Action: "a" + strings.Repeat("b", i), Description: strings.Repeat("é", applications.MaxPermissionDescriptionRunes),
			Scope: "project", Baseline: "project-member",
		})
	}
	application.Permissions = append(application.Permissions,
		service.ApplicationPermission{Action: "host-use", Description: "Host.", Scope: "platform", Baseline: "admin"})
	application.Permissions = application.Permissions[1:]
	if err := catalogValidate(t, application); err != nil {
		t.Fatalf("validate = %v", err)
	}
}

func TestPermissionKey(t *testing.T) {
	if got := service.PermissionKey("example", "use"); got != "app.example.use" {
		t.Fatalf("key = %q", got)
	}
}

func TestPermissionDefinitionsMapping(t *testing.T) {
	apps := []service.Application{
		{ID: "zeta", Permissions: []service.ApplicationPermission{
			{Action: "use", Description: "Use zeta.", Scope: "project", Baseline: "project-member"},
			{Action: "host-use", Description: "Host zeta.", Scope: "platform", Baseline: "admin"},
		}},
		{ID: "alpha", Permissions: []service.ApplicationPermission{
			{Action: "write", Description: "Write.", Scope: "project"},
			{Action: "read", Description: "Read.", Scope: "project", Baseline: "authenticated"},
		}},
		{ID: "none"},
	}
	got := service.PermissionDefinitions(apps)
	want := []coreaccess.Definition{
		{Key: "app.alpha.read", Description: "Read.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopeProject}, Baseline: coreaccess.BaselineAuthenticated},
		{Key: "app.alpha.write", Description: "Write.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopeProject}, Baseline: coreaccess.BaselineNone},
		{Key: "app.zeta.host-use", Description: "Host zeta.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopePlatform}, Baseline: coreaccess.BaselineAdmin},
		{Key: "app.zeta.use", Description: "Use zeta.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopeProject}, Baseline: coreaccess.BaselineProjectMember},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("definitions:\n got: %+v\nwant: %+v", got, want)
	}
	for _, definition := range got {
		if definition.Delegable {
			t.Errorf("%s is delegable", definition.Key)
		}
		if err := definition.Validate(); err != nil {
			t.Errorf("%s: %v", definition.Key, err)
		}
	}
	if again := service.PermissionDefinitions(apps); !reflect.DeepEqual(again, got) {
		t.Fatal("mapping is not deterministic")
	}
	if len(service.PermissionDefinitions(nil)) != 0 {
		t.Fatal("no applications must yield no definitions")
	}
}

// fstestCatalog loads raw as the manifest of a built-in application "example"
// that ships a backend.
func fstestCatalog(t *testing.T, raw string) *service.Catalog {
	t.Helper()
	files := minimalCatalog(raw)
	files["applications/example/backend/main.go"] = catalogFile(validBackendMain)
	catalog, err := service.NewCatalog(files, nil)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return catalog
}

func TestPersistedStrictPackageKeepsPermissions(t *testing.T) {
	catalog := catalogPersisted(t, map[string]string{
		"stored/application.json": `{
			"id":"stored","name":"Stored","version":"1","scopes":["project"],
			"backend":{},
			"permissions":[{"action":"export","description":"Export data.","scope":"project","baseline":"admin"}]
		}`,
		"stored/backend/main.go": validBackendMain,
	})
	application, ok := catalog.Get("stored")
	if !ok {
		t.Fatalf("persisted package did not load: %+v", catalog.Packages())
	}
	want := []service.ApplicationPermission{
		{Action: "export", Description: "Export data.", Scope: "project", Baseline: "admin"},
	}
	if !reflect.DeepEqual(application.Permissions, want) {
		t.Fatalf("permissions = %+v, want %+v", application.Permissions, want)
	}
}
