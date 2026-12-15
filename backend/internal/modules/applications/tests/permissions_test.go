package tests

import (
	"reflect"
	"strings"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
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
			{"action": "project-use", "description": "Open it.", "scope": "project", "baseline": "project-member"},
			{"action": "platform-use", "description": "Open the host.", "scope": "platform"}
		]
	}`)
	application, ok := catalog.Get("example")
	if !ok {
		t.Fatal("application did not load")
	}
	want := []service.ApplicationPermission{
		{Action: "project-use", Description: "Open it.", Scope: "project", Baseline: "project-member"},
		{Action: "platform-use", Description: "Open the host.", Scope: "platform"},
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
			"permissions":[{"action":"project-use","description":"Open it.","scope":"project"}],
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
		{"project-use at platform scope", func(a *service.Application) {
			a.Permissions[0].Action = "project-use"
			a.Permissions[0].Scope = "platform"
		}, "reserved action"},
		{"platform-use at project scope", func(a *service.Application) {
			a.Permissions[0].Action = "platform-use"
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
		service.ApplicationPermission{Action: "platform-use", Description: "Host.", Scope: "platform", Baseline: "admin"})
	application.Permissions = application.Permissions[1:]
	if err := catalogValidate(t, application); err != nil {
		t.Fatalf("validate = %v", err)
	}
}

// A bare "use" or "host-use" is an ordinary action: valid at either scope. Only
// project-use and platform-use are reserved.
func TestBareUseAndHostUseAreOrdinaryActions(t *testing.T) {
	for _, action := range []string{"use", "host-use"} {
		for _, scope := range []string{"project", "platform"} {
			t.Run(action+" at "+scope, func(t *testing.T) {
				application := permissionApp()
				application.Permissions = []service.ApplicationPermission{
					{Action: action, Description: "Ordinary.", Scope: scope},
				}
				if err := catalogValidate(t, application); err != nil {
					t.Fatalf("validate = %v, want accepted", err)
				}
			})
		}
	}
}

func TestPermissionKey(t *testing.T) {
	if got := service.PermissionKey("example", "project-use"); got != "app.example.project-use" {
		t.Fatalf("key = %q", got)
	}
}

func TestPermissionDefinitionsMapping(t *testing.T) {
	apps := []service.Application{
		{ID: "zeta", Permissions: []service.ApplicationPermission{
			{Action: "project-use", Description: "Use zeta.", Scope: "project", Baseline: "project-member"},
			{Action: "platform-use", Description: "Host zeta.", Scope: "platform", Baseline: "admin"},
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
		{Key: "app.zeta.platform-use", Description: "Host zeta.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopePlatform}, Baseline: coreaccess.BaselineAdmin},
		{Key: "app.zeta.project-use", Description: "Use zeta.", Scopes: []coreaccess.ScopeKind{coreaccess.ScopeProject}, Baseline: coreaccess.BaselineProjectMember},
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

// TestManifestValidationMatchesCoreRegistry pins that what the manifest
// validator accepts is always accepted by the core registry: an accepted
// application must yield definitions that pass Definition.Validate and install
// into a fresh registry through ReplaceApplicationDefinitions, and the manifest
// validator may be stricter than the core, never looser.
func TestManifestValidationMatchesCoreRegistry(t *testing.T) {
	type permission = service.ApplicationPermission
	one := func(action, scope, baseline string) []permission {
		return []permission{{Action: action, Description: "Does it.", Scope: scope, Baseline: baseline}}
	}
	both := []applications.Scope{applications.ScopeProject, applications.ScopeGlobal}
	projectOnly := []applications.Scope{applications.ScopeProject}
	globalOnly := []applications.Scope{applications.ScopeGlobal}
	// An id of length n leaves 100-n-5 characters ("app." and "." are 5) for
	// the action.
	idOf := func(n int) string { return strings.Repeat("a", n) }
	actionOf := func(n int) string { return strings.Repeat("b", n) }

	for _, test := range []struct {
		name        string
		id          string
		scopes      []applications.Scope
		permissions []permission
	}{
		{"key length 100", idOf(50), both, one(actionOf(45), "project", "")},
		{"key length 101", idOf(50), both, one(actionOf(46), "project", "")},
		{"single character segments", "a", both, one("b", "project", "")},
		{"hyphenated segments", "my-app", both, one("do-it-2", "project", "")},
		{"trailing hyphen", "my-app", both, one("do-", "project", "")},
		{"leading hyphen", "my-app", both, one("-do", "project", "")},
		{"double hyphen", "my-app", both, one("do--it", "project", "")},
		{"leading digit action", "my-app", both, one("2do", "project", "")},
		{"digit-leading id", "1app", both, one("do", "project", "")},
		{"id with underscore", "my_app", both, one("do", "project", "")},
		{"uppercase action", "my-app", both, one("Do", "project", "")},
		{"empty action", "my-app", both, one("", "project", "")},
		{"baseline none", "my-app", both, one("do", "project", "none")},
		{"baseline admin", "my-app", both, one("do", "platform", "admin")},
		{"baseline authenticated", "my-app", both, one("do", "platform", "authenticated")},
		{"baseline project-member project", "my-app", both, one("do", "project", "project-member")},
		{"baseline project-member platform", "my-app", both, one("do", "platform", "project-member")},
		{"baseline unknown", "my-app", both, one("do", "project", "everyone")},
		{"project scope on global-only app", "my-app", globalOnly, one("do", "project", "")},
		{"platform scope on project-only app", "my-app", projectOnly, one("do", "platform", "")},
		{"platform scope on global-only app", "my-app", globalOnly, one("do", "platform", "admin")},
		{"unknown scope", "my-app", both, one("do", "provider-account", "")},
		{"empty scope", "my-app", both, one("do", "", "")},
		{"reserved project-use project", "my-app", both, one("project-use", "project", "project-member")},
		{"reserved project-use platform", "my-app", both, one("project-use", "platform", "")},
		{"reserved platform-use platform", "my-app", both, one("platform-use", "platform", "admin")},
		{"reserved platform-use project", "my-app", both, one("platform-use", "project", "")},
		{"bare use project", "my-app", both, one("use", "project", "")},
		{"bare use platform", "my-app", both, one("use", "platform", "admin")},
		{"bare host-use project", "my-app", both, one("host-use", "project", "")},
		{"bare host-use platform", "my-app", both, one("host-use", "platform", "")},
		{"two permissions", "my-app", both, append(one("a", "project", ""), one("b", "platform", "")...)},
	} {
		t.Run(test.name, func(t *testing.T) {
			application := permissionApp()
			application.ID = test.id
			application.Scopes = test.scopes
			application.Permissions = test.permissions

			accepted := catalogValidate(t, application) == nil
			definitions := service.PermissionDefinitions([]service.Application{application})

			coreOK := len(definitions) == len(test.permissions)
			for _, definition := range definitions {
				if definition.Validate() != nil {
					coreOK = false
				}
			}
			if coreOK {
				registry, err := coreaccess.NewRegistry(coreaccess.ManagementDefinitions())
				if err != nil {
					t.Fatalf("new registry: %v", err)
				}
				coreOK = registry.ReplaceApplicationDefinitions(definitions) == nil
			}
			// The manifest adds application-level rules the core cannot know
			// (declared app scopes, reserved actions), so it may reject what
			// the core would take. It must never accept what the core rejects.
			if accepted && !coreOK {
				t.Fatalf("manifest validation accepted a declaration the core registry rejects")
			}
		})
	}
}
