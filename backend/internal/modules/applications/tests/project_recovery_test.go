package tests

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

type recoveryRepo struct {
	projectservice.Repository
	meta project.Meta
}

func (r *recoveryRepo) Get(context.Context, project.ID) (project.Meta, error) { return r.meta, nil }
func (r *recoveryRepo) List(context.Context) ([]project.Meta, error) {
	return []project.Meta{r.meta}, nil
}
func (r *recoveryRepo) Update(_ context.Context, _ project.ID, edit func(*project.Meta)) (project.Meta, error) {
	edit(&r.meta)
	return r.meta, nil
}
func (r *recoveryRepo) SetStatus(_ context.Context, _ project.ID, status project.Status, msg string) (project.Meta, error) {
	r.meta.Status, r.meta.ErrorMsg = status, msg
	return r.meta, nil
}

type recoveryContainer struct {
	projectservice.ContainerLifecycle
	state projectservice.ContainerState
}

func (c *recoveryContainer) Available() bool { return true }
func (c *recoveryContainer) State(context.Context, string) (projectservice.ContainerState, error) {
	return c.state, nil
}
func (c *recoveryContainer) EnsureResources(context.Context, string) error { return nil }
func (c *recoveryContainer) Ensure(context.Context, project.Meta) error {
	c.state = project.ContainerStateRunning
	return nil
}
func (c *recoveryContainer) Stop(context.Context, string) error {
	c.state = project.ContainerStateStopped
	return nil
}
func (c *recoveryContainer) Restart(context.Context, string) error {
	c.state = project.ContainerStateRunning
	return nil
}

type recoveryInstaller struct {
	svcFailingInstaller
	inspect func(context.Context, service.InstallSpec) (service.ProjectAppState, error)
}

func (i *recoveryInstaller) InspectProjectApp(ctx context.Context, spec service.InstallSpec) (service.ProjectAppState, error) {
	return i.inspect(ctx, spec)
}

// Use both real services and no harness registry, run service or chat.
func TestProjectRecoveryWithoutHarness(t *testing.T) {
	for _, transition := range []string{"server startup", "restart", "stop and start"} {
		t.Run(transition, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx := coreaccess.ContextWithSystemActor(t.Context())
				repo := &recoveryRepo{meta: project.Meta{ID: "abcd", Status: project.StatusRunning, ContainerName: "workspace"}}
				container := &recoveryContainer{state: project.ContainerStateRunning}
				projects := projectservice.New(repo, projectservice.ContainerDependencies{Lifecycle: container}, nil, nil, projectservice.WithLifecycleContext(t.Context()))
				registry := svcMapRegistry{}
				store := &svcFakeStore{byProject: map[string][]applications.Instance{}}
				for _, id := range []string{"file-manager", "terminal", "browser", "scheduled-tasks", "code-server", "stopped", "failed", "unconfirmed", "installing"} {
					app := svcDatabaseApplication("1")
					app.ID = id
					app.UI = &service.ApplicationUI{Entry: "main.js"}
					registry[id] = app
					inst := svcInstalledAt(id, "abcd", "1", applications.StatusError)
					inst.ApplicationID = id
					inst.Env = map[string]string{"CONFIG": "keep"}
					inst.Error = "check commands for " + id + ": application command (limit 30s): context canceled; output: "
					switch id {
					case "code-server":
						inst.Error = "install code-server: application command (limit 8m0s): context canceled; output: "
					case "stopped":
						inst.Status = applications.StatusStopped
					case "failed":
						inst.Error = "invalid configuration"
					case "installing":
						inst.Status = applications.StatusInstalling
					}
					store.byProject["abcd"] = append(store.byProject["abcd"], inst)
				}
				installer := &recoveryInstaller{inspect: func(_ context.Context, spec service.InstallSpec) (service.ProjectAppState, error) {
					switch spec.Instance.ID {
					case "terminal":
						return service.ProjectAppState{Installed: true}, nil
					case "unconfirmed":
						return service.ProjectAppState{}, nil
					case "failed", "stopped", "installing":
						t.Errorf("touched %s", spec.Instance.ID)
					}
					return service.ProjectAppState{Installed: true, Healthy: true}, nil
				}}
				apps := service.New(registry, store, installer, nil, nil, service.WithProjectVisibility(&svcAccounts{}, &svcProjectDirectory{all: []project.Meta{repo.meta}}))
				defer apps.Close()
				projects.SetApplicationRecovery(apps)
				var err error
				switch transition {
				case "server startup":
					err = projects.Reconcile(ctx)
				case "restart":
					_, err = projects.Restart(ctx, "abcd")
				case "stop and start":
					if _, err = projects.Stop(ctx, "abcd"); err == nil {
						_, err = projects.Start(ctx, "abcd")
					}
				}
				if err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				ui, err := apps.VisibleUIExtensions(ctx, svcCaller("admin@example.com", true))
				if err != nil || len(ui) != 5 {
					t.Fatalf("visible apps=%d err=%v", len(ui), err)
				}
				if len(store.puts) != 5 || len(installer.started) != 1 || installer.started[0].Instance.ID != "terminal" || len(installer.installed) != 1 || len(store.deleted) != 0 {
					t.Fatalf("writes=%d starts=%d installs including starts=%d", len(store.puts), len(installer.started), len(installer.installed))
				}
				for _, inst := range store.puts {
					if inst.Status != applications.StatusRunning || inst.Error != "" || inst.Env["CONFIG"] != "keep" || inst.ExternalPort != 5433 {
						t.Errorf("did not recover %s in place", inst.ID)
					}
				}
			})
		})
	}
}

func TestApplicationFailureCannotBlockHarnessOrOtherCopies(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &recoveryRepo{meta: project.Meta{ID: "abcd", Status: project.StatusStopped, ContainerName: "workspace"}}
		projects := projectservice.New(repo, projectservice.ContainerDependencies{Lifecycle: &recoveryContainer{state: project.ContainerStateStopped}}, nil, nil)
		store := &svcFakeStore{byProject: map[string][]applications.Instance{"abcd": {
			svcInstalledAt("broken", "abcd", "1", applications.StatusRunning),
			svcInstalledAt("healthy", "abcd", "1", applications.StatusRunning),
		}}}
		release := make(chan struct{})
		checks := 0
		installer := &recoveryInstaller{inspect: func(ctx context.Context, spec service.InstallSpec) (service.ProjectAppState, error) {
			checks++
			if spec.Instance.ID == "broken" {
				<-release
				return service.ProjectAppState{Installed: true}, ctx.Err()
			}
			return service.ProjectAppState{Installed: true, Healthy: true}, nil
		}}
		installer.startErr = errors.New("service failed")
		apps := svcUpgradeService(store, svcDatabaseApplication("1"), installer)
		defer apps.Close()
		projects.SetApplicationRecovery(apps)
		run, cancel := context.WithCancel(t.Context())
		defer cancel()
		for range 2 {
			meta, err := projects.StartForHarness(run, "abcd")
			if err != nil || meta.Status != project.StatusRunning {
				t.Fatalf("project start=%s %v", meta.Status, err)
			}
		}
		synctest.Wait()
		cancel()
		close(release)
		synctest.Wait()
		failed, _, _ := store.Get(t.Context(), "broken")
		if checks != 2 || failed.Status != applications.StatusError || !failed.RecoveryPending || repo.meta.Status != project.StatusRunning {
			t.Fatalf("checks=%d status=%s project=%s", checks, failed.Status, repo.meta.Status)
		}
		installer.startErr = nil
		if _, err := projects.Restart(coreaccess.ContextWithSystemActor(t.Context()), "abcd"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		recovered, _, _ := store.Get(t.Context(), "broken")
		if recovered.Status != applications.StatusRunning || recovered.RecoveryPending {
			t.Fatal("same-version repair was not retried")
		}
	})
}

// Stopping or deleting a container must cancel a check before the runtime
// touches its files. Repeated readiness signals only need one active check.
func TestProjectRecoveryDrainsOnStopAndShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &svcFakeStore{byProject: map[string][]applications.Instance{"abcd": {
			svcInstalledAt("copy", "abcd", "1", applications.StatusRunning),
		}}}
		entered, exited := 0, 0
		installer := &recoveryInstaller{inspect: func(ctx context.Context, _ service.InstallSpec) (service.ProjectAppState, error) {
			entered++
			<-ctx.Done()
			exited++
			return service.ProjectAppState{}, ctx.Err()
		}}
		apps := svcUpgradeService(store, svcDatabaseApplication("1"), installer)
		apps.ProjectReady(t.Context(), "abcd", false)
		apps.ProjectReady(t.Context(), "abcd", false)
		synctest.Wait()
		apps.ProjectStopping("abcd")
		if entered != 1 || exited != 1 || len(store.puts) != 0 {
			t.Fatal("container stop left a worker or changed app status")
		}
		apps.ProjectReady(t.Context(), "abcd", false)
		synctest.Wait()
		apps.Close()
		apps.ProjectReady(t.Context(), "abcd", false)
		synctest.Wait()
		if entered != 2 || exited != 2 || len(store.puts) != 0 {
			t.Fatal("work survived application shutdown")
		}
	})
}

func TestProjectRecoverySkipsIdleContainersAndReprovisionsReplacements(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &recoveryRepo{meta: project.Meta{ID: "abcd", Status: project.StatusStopped, ContainerName: "workspace"}}
		container := &recoveryContainer{state: project.ContainerStateStopped}
		projects := projectservice.New(repo, projectservice.ContainerDependencies{Lifecycle: container}, nil, nil)
		store := &svcFakeStore{byProject: map[string][]applications.Instance{"abcd": {
			svcInstalledAt("copy", "abcd", "1", applications.StatusRunning),
			svcInstalledAt("stopped", "abcd", "1", applications.StatusStopped),
		}}}
		installer := &svcRecordingInstaller{}
		apps := svcUpgradeService(store, svcDatabaseApplication("1"), installer)
		defer apps.Close()
		projects.SetApplicationRecovery(apps)
		if err := projects.Reconcile(t.Context()); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(installer.installed) != 0 || container.state != project.ContainerStateStopped {
			t.Fatal("woke an idle project")
		}
		container.state = project.ContainerStateMissing
		if _, err := projects.Restart(coreaccess.ContextWithSystemActor(t.Context()), "abcd"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(installer.installed) != 1 || installer.installed[0].Instance.ID != "copy" || len(installer.started) != 0 {
			t.Fatal("replacement did not reprovision the running copy")
		}
	})
}
