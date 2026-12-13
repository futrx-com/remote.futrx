package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// runnerWhereAdapter is the pasted-code harness whose catalog names the CLI
// home it was probed in, in its Warning, without running anything.
type runnerWhereAdapter struct {
	runnerCodeAdapter
	// seeded makes the login copied into containers when they start.
	seeded bool
}

// Manifest copies the login into containers when they start, if seeded.
func (a runnerWhereAdapter) Manifest() adapter.Manifest {
	manifest := a.runnerCodeAdapter.Manifest()
	manifest.Auth.Methods[0].Credentials.SeedOnLaunch = a.seeded
	return manifest
}

// Capabilities reports the Machine's CLI home.
func (runnerWhereAdapter) Capabilities(_ context.Context, login adapter.Login) (service.Capabilities, error) {
	return service.Capabilities{Source: service.CapabilitySourceLive, Warning: login.Machine.Home()}, nil
}

// runnerProbeHome returns the CLI home a project's capability probe ran in,
// for harness on a server whose home is home.
func runnerProbeHome(t *testing.T, harness adapter.RemoteHarnessAdapter, home string) string {
	t.Helper()
	factory, err := runner.NewFactory(harness, service.HostEnvironment{Home: home, Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: runnerPolicy{allow: true}, CredentialSyncTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	provider := runtime.Lookup("acme").(service.CapabilityProvider)
	caps, err := provider.Capabilities(context.Background(), service.CapabilityRequest{ContainerName: "remote-project"})
	if err != nil {
		t.Fatalf("Capabilities() = %v", err)
	}
	return caps.Warning
}

// TestRunnerProjectCatalogUsesTheHostLoginRunsCopyIn checks where a project's
// catalog is read. Before a run, a project container holds only a login made
// in it, so while the host holds the login runs copy in, the catalog is read
// on the host: otherwise the harness would look signed out in every project
// until a run, which it could not start. With no host login, or a login the
// container already gets when it starts, the catalog is read in the
// container. Nothing is copied into the container to read it.
func TestRunnerProjectCatalogUsesTheHostLoginRunsCopyIn(t *testing.T) {
	home := t.TempDir()
	hostHome := filepath.Join(home, ".acme")
	if got := runnerProbeHome(t, runnerWhereAdapter{}, home); got != "/root/.acme" {
		t.Fatalf("without a host login the catalog was read in %q, want the container's home", got)
	}
	token := filepath.Join(hostHome, "state", "token")
	if err := os.MkdirAll(filepath.Dir(token), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(token, []byte(`{"refresh_token":"r"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := runnerProbeHome(t, runnerWhereAdapter{}, home); got != hostHome {
		t.Fatalf("with a host login the catalog was read in %q, want the host's %q", got, hostHome)
	}
	if got := runnerProbeHome(t, runnerWhereAdapter{seeded: true}, home); got != "/root/.acme" {
		t.Fatalf("a login seeded at launch: the catalog was read in %q, want the container's home", got)
	}
}
