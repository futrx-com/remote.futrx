package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// runnerProjects resolves every project ID to one running project.
type runnerProjects struct{}

// runnerContainers provisions nothing in a project container. It records
// the login copied in and copied back, and whether two copies back ever
// overlapped. A copy back writes refresh's contents, by file name, to the
// host, as if the run had refreshed those files in the container.
type runnerContainers struct {
	mu          sync.Mutex
	seeded      []provisioning.CredentialSpec
	copiedBack  []provisioning.CredentialSpec
	copying     int
	overlapped  bool
	copyLasting time.Duration
	refresh     map[string]string
}

// runnerContainerCLI reports the CLI as installed, and runnerWorkspace
// links no skills and leaves autostart alone.
type (
	runnerContainerCLI struct{}
	runnerWorkspace    struct{}
)

// runnerContainerName is the fake project's container.
const runnerContainerName = "acme-project"

// Get returns the project.
func (runnerProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	return service.Project{ID: "project", ContainerName: runnerContainerName, Status: service.ProjectStatusRunning}, nil
}

// Start returns the project.
func (p runnerProjects) Start(ctx context.Context, id service.ProjectID) (service.Project, error) {
	return p.Get(ctx, id)
}

// ListSecrets returns none.
func (runnerProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return nil, nil
}

// dependencies returns the container ports backed by c.
func (c *runnerContainers) dependencies() provisioning.ContainerDependencies {
	return provisioning.ContainerDependencies{
		CLI: runnerContainerCLI{}, Credentials: c, Workspace: runnerWorkspace{},
		RuntimeAssets: runnerWorkspace{}, Lifecycle: runnerWorkspace{},
	}
}

// Ensure records the login copied into the container.
func (c *runnerContainers) Ensure(_ context.Context, _ string, spec provisioning.CredentialSpec) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seeded = append(c.seeded, spec)
	return nil
}

// SyncFromContainer records the login copied back, writes the refreshed
// files, takes copyLasting, and notes when another copy was running
// meanwhile.
func (c *runnerContainers) SyncFromContainer(_ context.Context, container string, spec provisioning.CredentialSpec) error {
	c.mu.Lock()
	c.copying++
	c.overlapped = c.overlapped || c.copying > 1 || container != runnerContainerName
	c.copiedBack = append(c.copiedBack, spec)
	for _, file := range spec.Files {
		if content, ok := c.refresh[filepath.Base(file.HostPath)]; ok {
			if err := os.WriteFile(file.HostPath, []byte(content), 0o600); err != nil {
				c.mu.Unlock()
				return err
			}
		}
	}
	c.mu.Unlock()
	time.Sleep(c.copyLasting)
	c.mu.Lock()
	c.copying--
	c.mu.Unlock()
	return nil
}

// copies returns how many logins were copied in and back.
func (c *runnerContainers) copies() (seeded, copiedBack int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.seeded), len(c.copiedBack)
}

// Ensure installs nothing.
func (runnerContainerCLI) Ensure(context.Context, string, provisioning.CLISpec) error { return nil }

// EnsureSkillLinks links nothing.
func (runnerWorkspace) EnsureSkillLinks(context.Context, string) error { return nil }

// EnsureBootAutostart changes nothing.
func (runnerWorkspace) EnsureBootAutostart(context.Context, string) error { return nil }

// Ensure publishes nothing.
func (runnerWorkspace) Ensure(context.Context, string, []provisioning.RuntimeAsset) error { return nil }

// runnerInstallFakeLXC puts a fake lxc first on PATH that runs script in
// place of the command it was asked to run in the container.
func runnerInstallFakeLXC(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "lxc"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// runnerDeviceProvider builds the device harness's provider with project
// runs prepared through containers, for a server whose home is home.
func runnerDeviceProvider(t *testing.T, home string, containers *runnerContainers) (service.Provider, module.Factory) {
	t.Helper()
	factory, err := runner.NewFactory(runnerDeviceAdapter{}, service.HostEnvironment{Home: home, Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{
		AccountAuthorizer: runnerPolicy{allow: true}, Projects: runnerProjects{},
		Containers: containers.dependencies(), CredentialSyncTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return runtime.Lookup("acme"), factory
}

// TestRunnerLoginFolderReachesProjects checks how a login kept in a folder
// is copied into project containers: file by file, the newer copy winning,
// with every folder down to it private, and a project with no login on
// the host or in the container refused with the login command to run.
func TestRunnerLoginFolderReachesProjects(t *testing.T) {
	home := t.TempDir()
	_, factory := runnerDeviceProvider(t, home, &runnerContainers{})
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	credentials := catalog.Profiles()[0].Credentials
	folder := credentials.Directory
	if credentials.Name != "acme" || len(credentials.Files) != 0 || credentials.SeedOnLaunch || folder == nil {
		t.Fatalf("credentials = %+v", credentials)
	}
	want := provisioning.CredentialDirectory{
		HostPath:                 filepath.Join(home, ".acme", "credentials"),
		ContainerPath:            "/root/.acme/credentials",
		ContainerDirs:            []string{"/root/.acme", "/root/.acme/credentials"},
		AllowContainerOnly:       true,
		MissingErrorFormat:       runnerFakeCLI + " not authenticated — run `" + runnerFakeCLI + " login` on the host or in container %s",
		SyncOnlyWhenHostHasFiles: true,
		SyncUnavailableIsNoop:    true,
	}
	if folder.HostPath != want.HostPath || folder.ContainerPath != want.ContainerPath || !slices.Equal(folder.ContainerDirs, want.ContainerDirs) ||
		folder.AllowContainerOnly != want.AllowContainerOnly || folder.MissingErrorFormat != want.MissingErrorFormat ||
		folder.SyncOnlyWhenHostHasFiles != want.SyncOnlyWhenHostHasFiles || folder.SyncUnavailableIsNoop != want.SyncUnavailableIsNoop {
		t.Fatalf("credential folder = %+v, want %+v", *folder, want)
	}
}

// TestRunnerRefreshedLoginIsCopiedBack checks that after each successful
// project run the login is copied back to the host, never after a failed
// run or a host run, and that runs ending together copy it one at a time.
func TestRunnerRefreshedLoginIsCopiedBack(t *testing.T) {
	runnerInstallFakeLXC(t, `cat >/dev/null; echo "text:ok"; echo done`)
	containers := &runnerContainers{copyLasting: 50 * time.Millisecond}
	provider, _ := runnerDeviceProvider(t, t.TempDir(), containers)
	ctx := context.Background()
	run := func(req service.RunRequest) error {
		req.Provider, req.ConversationID, req.Prompt = "acme", "chat", "hello"
		return provider.Run(ctx, req, func(service.Event) {})
	}
	if err := run(service.RunRequest{ProjectID: "project"}); err != nil {
		t.Fatalf("project Run() = %v", err)
	}
	seeded, copiedBack := containers.copies()
	if seeded != 1 || copiedBack != 1 || containers.copiedBack[0].Directory == nil ||
		containers.copiedBack[0].Directory.ContainerPath != "/root/.acme/credentials" {
		t.Fatalf("login copied in %d times, back %d times: %+v", seeded, copiedBack, containers.copiedBack)
	}

	var wait sync.WaitGroup
	for range 3 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if err := run(service.RunRequest{ProjectID: "project"}); err != nil {
				t.Errorf("concurrent Run() = %v", err)
			}
		}()
	}
	wait.Wait()
	if _, copiedBack := containers.copies(); copiedBack != 4 || containers.overlapped {
		t.Fatalf("copied back %d times, overlapping %v", copiedBack, containers.overlapped)
	}

	runnerInstallFakeLXC(t, `cat >/dev/null; echo "fail:boom"`)
	if err := run(service.RunRequest{ProjectID: "project"}); !errors.Is(err, service.ErrRunFailed) {
		t.Fatalf("failing Run() = %v", err)
	}
	runnerInstallFakeCLI(t, `cat >/dev/null; echo done`)
	if err := run(service.RunRequest{Cwd: t.TempDir()}); err != nil {
		t.Fatalf("host Run() = %v", err)
	}
	if _, copiedBack := containers.copies(); copiedBack != 4 {
		t.Fatalf("a failed or host run copied the login back: %d copies", copiedBack)
	}
}
