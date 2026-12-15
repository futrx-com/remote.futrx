package tests

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/storage"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// catalogDecode loads raw as the application.json of a built-in catalog's
// only application, which the catalog decodes strictly.
func catalogDecode(raw []byte) error {
	_, err := service.NewCatalog(fstest.MapFS{"applications/example/application.json": {Data: raw}}, nil)
	return err
}

// catalogPersisted loads files as a package stored by an earlier release:
// written straight into a package store, then read back through a catalog with
// no built-in applications, under the decoder stored uploads are held to.
func catalogPersisted(t *testing.T, files map[string]string) *service.Catalog {
	t.Helper()
	root := t.TempDir()
	for name, contents := range files {
		target := filepath.Join(root, applications.PackageApplicationsDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := storage.NewPackageStore(root, service.CatalogPackageReader{})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := service.NewCatalog(fstest.MapFS{"applications/README.md": &fstest.MapFile{}}, store)
	if err != nil {
		t.Fatalf("load persisted catalog: %v", err)
	}
	return catalog
}

func TestDecodeApplicationManifestRequiresExactUniqueFields(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "unknown top-level field",
			raw:  `{"name":"Example","mystery":true}`,
			want: `unknown JSON field "mystery" at $`,
		},
		{
			name: "case alias at top level",
			raw:  `{"name":"Example","Publishers":[]}`,
			want: `unknown JSON field "Publishers" at $`,
		},
		{
			name: "case alias in publisher",
			raw:  `{"publishers":[{"Name":"greetings","events":[]}]}`,
			want: `unknown JSON field "Name" at $.publishers[0]`,
		},
		{
			name: "unknown nested event field",
			raw:  `{"publishers":[{"name":"greetings","events":[{"name":"sent","version":1,"schema":{}}]}]}`,
			want: `unknown JSON field "schema" at $.publishers[0].events[0]`,
		},
		{
			name: "duplicate top-level field",
			raw:  `{"name":"First","name":"Second"}`,
			want: `duplicate JSON field "name" at $`,
		},
		{
			name: "duplicate nested field",
			raw:  `{"publishers":[{"name":"first","name":"second","events":[]}]}`,
			want: `duplicate JSON field "name" at $.publishers[0]`,
		},
		{
			name: "derived source field",
			raw:  `{"name":"Example","source":"builtin"}`,
			want: `unknown JSON field "source" at $`,
		},
		{
			name: "multiple values",
			raw:  `{} {}`,
			want: "exactly one JSON value",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := catalogDecode([]byte(test.raw))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("decode = %v, want error containing %q", err, test.want)
			}
		})
	}
}

// Map keys are data, not schema: an architecture or a view name the schema
// cannot know must not be refused as an unknown field.
func TestDecodeApplicationManifestAcceptsDynamicMapKeys(t *testing.T) {
	catalog := minimalCatalog(`{
		"name":"Example",
		"version":"1",
		"scopes":["project"],
		"install":"infra/install.sh",
		"hostTools":[{
			"name":"example",
			"version":"1",
			"downloads":{"custom-architecture":{"url":"https://example.invalid/tool","sha256":"` + strings.Repeat("ab", 32) + `"}}
		}],
		"ui":{"views":{"custom-view":"views/custom.html"}}
	}`)
	catalog["applications/example/infra/install.sh"] = catalogFile("true\n")
	catalog["applications/example/ui/views/custom.html"] = catalogFile("<p></p>\n")
	application, _, err := catalogLoadOne(catalog, "example")
	if err != nil {
		t.Fatalf("decode manifest with map keys: %v", err)
	}
	if _, ok := application.HostTools[0].Downloads["custom-architecture"]; !ok {
		t.Errorf("downloads = %v, want the custom architecture", application.HostTools[0].Downloads)
	}
	if application.UI.Views["custom-view"] != "views/custom.html" {
		t.Errorf("views = %v, want the custom view", application.UI.Views)
	}
}

func TestDecodeApplicationManifestRejectsOversizeInput(t *testing.T) {
	raw := append([]byte(`{}`), []byte(strings.Repeat(" ", applications.MaxManifestBytes))...)
	err := catalogDecode(raw)
	if err == nil || !strings.Contains(err.Error(), "larger than 256 KiB") {
		t.Fatalf("decode = %v, want manifest size error", err)
	}
}

func TestPersistedUploadKeepsLegacyManifestJSONCompatibility(t *testing.T) {
	legacyPadding := strings.Repeat("x", applications.MaxManifestBytes)
	manifest := `{
			"ID":"legacy",
			"name":"Legacy",
			"version":"1",
			"scopes":["global"],
			"source":"builtin",
			"container":{"commands":["claimed"],"sourceDigest":"claimed","buildVersion":"claimed"},
			"skills":["claimed"],
			"futureField":{"ignored":true},
			"publishers":"Acme Publishing",
			"subscriptions":{"note":"not an event contract"},
			"legacyPadding":"` + legacyPadding + `",
			"ui":{"entry":"main.js"}
		}`
	files := map[string]string{
		"legacy/application.json": manifest,
		"legacy/ui/main.js":       "export default function () {}\n",
	}
	builtin := fstest.MapFS{}
	for name, contents := range files {
		builtin["applications/"+name] = catalogFile(contents)
	}

	if _, err := service.NewCatalog(builtin, nil); err == nil {
		t.Fatal("strict new-package load accepted legacy manifest fields")
	}
	catalog := catalogPersisted(t, files)
	packages := catalog.Packages()
	if len(packages) != 1 || packages[0].Error != "" {
		t.Fatalf("persisted package was skipped: %+v", packages)
	}
	application, ok := catalog.Get("legacy")
	if !ok {
		t.Fatal("persisted package is missing from the live catalog")
	}
	if application.Source != applications.SourceUploaded {
		t.Fatalf("source = %q, want host-derived uploaded", application.Source)
	}
	if application.Container != nil || len(application.Skills) != 0 {
		t.Fatalf(
			"manifest-derived fields were trusted: container=%+v skills=%v",
			application.Container,
			application.Skills,
		)
	}
	if len(application.Publishers) != 0 || len(application.Subscriptions) != 0 {
		t.Fatalf(
			"legacy unknown fields activated event capabilities: publishers=%v subscriptions=%v",
			application.Publishers,
			application.Subscriptions,
		)
	}
}

func TestPersistedUploadRetainsStrictCurrentEventManifest(t *testing.T) {
	catalog := catalogPersisted(t, map[string]string{
		"current/application.json": `{
		"id":"current",
		"name":"Current",
		"version":"1",
		"scopes":["global"],
		"publishers":[{"name":"jobs","events":[{"name":"completed","version":1}]}],
		"subscriptions":[{"publisher":"remote.applications","events":["installed"]}]
	}`,
		"current/backend/main.go": validBackendMain,
	})
	application, ok := catalog.Get("current")
	if !ok {
		t.Fatalf("current persisted manifest did not load: %+v", catalog.Packages())
	}
	if len(application.Publishers) != 1 || application.Publishers[0].Name != "jobs" {
		t.Fatalf("publishers = %+v, want current strict declaration", application.Publishers)
	}
	if len(application.Subscriptions) != 1 ||
		application.Subscriptions[0].Publisher != api.RemoteApplicationsPublisher {
		t.Fatalf("subscriptions = %+v, want current strict declaration", application.Subscriptions)
	}
}

func TestValidateRejectsOversizeApplicationEventSchema(t *testing.T) {
	base := func() service.Application {
		return service.Application{
			Name:    "Events",
			Version: "1",
			Scopes:  []applications.Scope{applications.ScopeProject},
			Backend: &service.ApplicationBackend{},
			Publishers: []api.PublisherDeclaration{{
				Name: "greetings",
				Events: []api.EventDeclaration{{
					Name: "sent", Version: 1, Description: "A greeting was sent.",
				}},
			}},
			Subscriptions: []api.Subscription{{
				Publisher: api.RemoteApplicationsPublisher,
				Events:    []string{"installed"},
			}},
		}
	}

	for _, test := range []struct {
		name   string
		mutate func(*service.Application)
		want   string
	}{
		{
			name: "publisher count",
			mutate: func(application *service.Application) {
				application.Publishers = make([]api.PublisherDeclaration, applications.MaxApplicationPublishers+1)
			},
			want: "publishers must not contain more than",
		},
		{
			name: "publisher name length",
			mutate: func(application *service.Application) {
				application.Publishers[0].Name = strings.Repeat("a", applications.MaxLocalPublisherNameBytes+1)
			},
			want: "publisher name must not exceed",
		},
		{
			name: "published event count",
			mutate: func(application *service.Application) {
				application.Publishers[0].Events = make([]api.EventDeclaration, applications.MaxPublisherEvents+1)
			},
			want: "must not declare more than",
		},
		{
			name: "published event name length",
			mutate: func(application *service.Application) {
				application.Publishers[0].Events[0].Name = strings.Repeat("a", applications.MaxEventNameBytes+1)
			},
			want: "event name must not exceed",
		},
		{
			name: "published event description length",
			mutate: func(application *service.Application) {
				application.Publishers[0].Events[0].Description = strings.Repeat("a", applications.MaxEventDescriptionBytes+1)
			},
			want: "description must not exceed",
		},
		{
			name: "subscription count",
			mutate: func(application *service.Application) {
				application.Subscriptions = make([]api.Subscription, applications.MaxApplicationSubscriptions+1)
			},
			want: "subscriptions must not contain more than",
		},
		{
			name: "subscription publisher length",
			mutate: func(application *service.Application) {
				application.Subscriptions[0].Publisher = strings.Repeat("a", applications.MaxCanonicalPublisherNameBytes+1)
			},
			want: "subscription publisher must not exceed",
		},
		{
			name: "subscribed event count",
			mutate: func(application *service.Application) {
				application.Subscriptions[0].Events = make([]string, applications.MaxSubscriptionEvents+1)
			},
			want: "must not declare more than",
		},
		{
			name: "subscribed event name length",
			mutate: func(application *service.Application) {
				application.Subscriptions[0].Events[0] = strings.Repeat("a", applications.MaxEventNameBytes+1)
			},
			want: "event name must not exceed",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			application := base()
			test.mutate(&application)
			err := catalogValidate(t, application)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("validate = %v, want error containing %q", err, test.want)
			}
		})
	}
}

// A catalog hands out copies: changing anything reachable from what List or
// Get returned must not change what the next caller reads. The fixture
// carries every kind of reference an application can hold.
func TestRegistryListAndGetDeepCloneApplications(t *testing.T) {
	files := catalogMinimalWithReferences()
	registry, err := service.NewCatalog(files, nil)
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	// An independent load is what the catalog held before any caller touched it.
	reference, err := service.NewCatalog(files, nil)
	if err != nil {
		t.Fatal(err)
	}
	original, _ := reference.Get("cloned")

	listed := registry.List()[0]
	mutateEveryApplicationReference(&listed)
	got, ok := registry.Get(original.ID)
	if !ok {
		t.Fatal("Get did not find application")
	}
	if !reflect.DeepEqual(got, original) {
		t.Fatalf("List result mutated registry:\n got: %#v\nwant: %#v", got, original)
	}

	mutateEveryApplicationReference(&got)
	fresh := registry.List()[0]
	if !reflect.DeepEqual(fresh, original) {
		t.Fatalf("Get result mutated registry:\n got: %#v\nwant: %#v", fresh, original)
	}
}

// catalogMinimalWithReferences is a catalog whose one application has host
// tools, scopes, env, a service with command and environment, UI styles and
// views, a backend, publishers, subscriptions, container commands, and skills.
func catalogMinimalWithReferences() fstest.MapFS {
	catalog := fstest.MapFS{
		"applications/cloned/application.json": catalogFile(`{
			"name": "Cloned",
			"version": "1",
			"scopes": ["project"],
			"hostTools": [{
				"name": "tool", "version": "1", "versionArgs": ["version"],
				"downloads": {"amd64": {"url": "https://example.invalid/tool", "sha256": "` + strings.Repeat("ab", 32) + `"}}
			}],
			"env": [{"key": "GREETING"}],
			"service": {
				"name": "cloned",
				"command": ["/usr/local/bin/cloned", "serve"],
				"environment": [{"key": "GREETING_B64", "fromEnv": "GREETING", "encoding": "base64"}]
			},
			"ui": {"styles": ["styles/main.css"], "views": {"panel": "views/panel.html"}},
			"backend": {"timeoutMs": 1234},
			"publishers": [{"name": "greetings", "events": [{"name": "sent", "version": 1}]}],
			"subscriptions": [{"publisher": "remote.applications", "events": ["installed"]}],
			"permissions": [{"action": "project-use", "description": "Open it.", "scope": "project"}]
		}`),
		"applications/cloned/ui/styles/main.css":                   catalogFile(".main{}\n"),
		"applications/cloned/ui/views/panel.html":                  catalogFile("<p></p>\n"),
		"applications/cloned/backend/main.go":                      catalogFile(validBackendMain),
		"applications/cloned/backend/container/cmd/server/main.go": catalogFile(validBackendMain),
		"applications/cloned/skills/inspector/SKILL.md":            catalogFile("# Inspector\n"),
	}
	return catalog
}

// mutateEveryApplicationReference changes every value application reaches
// through a slice, map, or pointer.
func mutateEveryApplicationReference(application *service.Application) {
	application.HostTools[0].Name = "changed"
	application.HostTools[0].VersionArgs[0] = "changed"
	application.HostTools[0].Downloads["amd64"] = service.HostToolDownload{URL: "changed"}
	application.Scopes[0] = applications.ScopeGlobal
	application.Env[0].Key = "CHANGED"
	application.Service.Name = "changed"
	application.Service.Command[0] = "changed"
	application.Service.Environment[0].Key = "CHANGED"
	application.UI.Styles[0] = "changed"
	application.UI.Views["panel"] = "changed"
	application.Backend.TimeoutMS = 9999
	application.Publishers[0].Name = "changed"
	application.Publishers[0].Events[0].Name = "changed"
	application.Subscriptions[0].Publisher = "changed"
	application.Subscriptions[0].Events[0] = "changed"
	application.Container.Commands[0] = "changed"
	application.Skills[0] = "changed"
	application.Permissions[0].Action = "changed"
}

func TestLegacyBackendDoesNotActivateNewRuntimeFlags(t *testing.T) {
	catalog := catalogPersisted(t, map[string]string{
		"legacy/application.json": `{"ID":"legacy","name":"Legacy","version":"1","scopes":["global"],"backend":{"access":"admin","timeoutMs":10000,"background":true,"agentTurns":true,"agentTools":true},"oldUnknownField":true}`,
		"legacy/backend/main.go":  validBackendMain,
	})
	application, ok := catalog.Get("legacy")
	if !ok {
		t.Fatalf("legacy package did not load: %+v", catalog.Packages())
	}
	if application.Backend == nil || application.Backend.Access != applications.BackendAccessAdmin || application.Backend.TimeoutMS != 10000 {
		t.Fatal("legacy backend settings lost")
	}
	if application.Backend.Background || application.Backend.AgentTurns || application.Backend.AgentTools {
		t.Fatal("legacy unknown fields activated new capabilities")
	}
}
