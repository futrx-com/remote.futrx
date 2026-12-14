package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/backendhost"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/marketplace"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// TestStagedMarketplace exercises an explicitly supplied, signed QA export.
// No private catalog, source or executable is checked into this repository.
func TestStagedMarketplace(t *testing.T) {
	dir := os.Getenv("REMOTE_TEST_APP_SNAPSHOT")
	if dir == "" {
		t.Skip("requires a trusted local staging export")
	}
	key, err := os.ReadFile("../../../../cmd/remote/staging-signing.pub")
	if err != nil {
		t.Fatal(err)
	}
	client := marketplace.NewSnapshot(dir, os.Getenv("REMOTE_APP_SNAPSHOT_SHA256"), key)
	entries, err := client.Entries(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for id, entry := range entries {
		t.Run(id, func(t *testing.T) {
			release := entry.Latest()
			catalog, store, _ := newTestRegistry(t)
			svc := svcMarketplaceService(catalog, &svcFakeStore{}, nil, catalog, client)
			if _, err := svcApply(t, svc, id, release.Version); err != nil {
				t.Fatal(err)
			}
			if _, err := svcApply(t, svc, id, release.Version); err != nil {
				t.Fatal(err)
			}
			catalog, err := service.NewCatalog(fixtureCatalog(), store)
			if err != nil {
				t.Fatal(err)
			}
			app, ok := catalog.Get(id)
			if !ok || (app.Backend != nil) != release.Binary.Host || app.Version != release.Version {
				t.Fatalf("package did not reload: %v", catalog.Packages())
			}
			if _, ok := catalog.BackendSource(id); ok {
				t.Fatal("unexpected backend source")
			}
			if app.UI != nil && app.UI.Entry != "" {
				if asset, found := catalog.UIAsset(id, app.UI.Entry); !found || len(asset) == 0 {
					t.Fatal("missing UI module")
				}
			}
			if len(release.Binary.Commands) > 0 {
				script, ok := catalog.Script(id)
				if !ok || app.Container == nil || strings.Contains(string(script), "go build") {
					t.Fatal("missing precompiled installer")
				}
				for _, cmd := range release.Binary.Commands {
					if !strings.Contains(string(script), "/usr/local/bin/"+cmd+"'") {
						t.Fatalf("missing command %s", cmd)
					}
				}
			}
			if app.Backend != nil {
				t.Run("host", func(t *testing.T) {
					host := backendhost.New(t.TempDir(), catalog, backendhost.Options{GoTool: filepath.Join(t.TempDir(), "no-go")})
					defer host.Shutdown()
					spec := hostInstance(id, "qa-"+id)
					spec.ApplicationName = app.Name
					spec.ApplicationVersion = app.Version
					spec.Env = nil
					spec.ContainerName = "qa-fixture"
					for range 2 {
						if _, err := host.Ensure(t.Context(), spec); err != nil {
							t.Fatal(err)
						}
						if err := host.Stop(t.Context(), spec.ID); err != nil {
							t.Fatal(err)
						}
					}
				})
			}
			if err := catalog.RemovePackage(id); err != nil {
				t.Fatal(err)
			}
			if _, ok := catalog.Get(id); ok {
				t.Fatal("removed package still available")
			}
		})
	}
}
