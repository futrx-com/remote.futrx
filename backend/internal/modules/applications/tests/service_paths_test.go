package tests

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	runservice "github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// svcPathsErr is the failure every collaborator in these tests reports.
var svcPathsErr = errors.New("collaborator failed")

// svcContainerApplication is a database-like application: an install script,
// a port, and a required input, installable globally and in projects.
func svcContainerApplication(mutate func(*service.Application)) service.Application {
	application := service.Application{
		ID: "db", Name: "DB", Version: "2",
		Scopes:  []applications.Scope{applications.ScopeGlobal, applications.ScopeProject},
		Install: "install.sh",
		Port:    service.Port{Internal: 5432},
	}
	if mutate != nil {
		mutate(&application)
	}
	return application
}

// svcPathsService builds a service over one application with the given
// collaborators.
func svcPathsService(application service.Application, store *svcFakeStore, installer service.Installer, projects service.ProjectContainers, host service.BackendHost) *service.Service {
	options := []service.Option{}
	if host != nil {
		options = append(options, service.WithBackendHost(host))
	}
	return service.New(&svcSingleRegistry{application: application}, store, installer, projects, &svcCountingAllocator{}, options...)
}

// svcStatusOf returns the stored status of id.
func svcStatusOf(t *testing.T, store *svcFakeStore, id string) (applications.InstanceStatus, string) {
	t.Helper()
	instance, ok, err := store.Get(context.Background(), id)
	if err != nil || !ok {
		t.Fatalf("instance %s: %v %v", id, ok, err)
	}
	return instance.Status, instance.Error
}

// Every step of a start or stop that fails leaves the copy in the error state
// with the reason, or reports the failure without changing anything when the
// copy was never touched.
func TestLifecycleTransitionFailuresAreRecorded(t *testing.T) {
	stopped := func(scope applications.Scope) applications.Instance {
		instance := applications.Instance{ID: "i1", ApplicationID: "db", ApplicationVersion: "2", Scope: scope, Status: applications.StatusStopped}
		if scope == applications.ScopeProject {
			instance.ProjectID = "p1"
		}
		return instance
	}
	storeWith := func(instance applications.Instance) *svcFakeStore {
		if instance.Scope == applications.ScopeProject {
			return &svcFakeStore{byProject: map[string][]applications.Instance{instance.ProjectID: {instance}}}
		}
		return &svcFakeStore{global: []applications.Instance{instance}}
	}

	t.Run("unreadable record", func(t *testing.T) {
		store := storeWith(stopped(applications.ScopeGlobal))
		store.getErr = svcPathsErr
		s := svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{}, nil, nil)
		if _, err := s.Start(context.Background(), "i1"); !errors.Is(err, svcPathsErr) {
			t.Fatalf("start = %v", err)
		}
	})
	t.Run("backend-only start fails", func(t *testing.T) {
		store := storeWith(stopped(applications.ScopeGlobal))
		s := svcPathsService(svcBackendApplication(func(a *service.Application) { a.ID = "db" }), store, nil, nil, &svcRecordingHost{ensureErr: svcPathsErr})
		if _, err := s.Start(context.Background(), "i1"); !errors.Is(err, svcPathsErr) {
			t.Fatalf("start = %v", err)
		}
		if status, message := svcStatusOf(t, store, "i1"); status != applications.StatusError || !strings.Contains(message, svcPathsErr.Error()) {
			t.Fatalf("status = %s %q", status, message)
		}
	})
	t.Run("backend-only record cannot be saved", func(t *testing.T) {
		store := storeWith(stopped(applications.ScopeGlobal))
		store.failPut = func(applications.Instance) error { return svcPathsErr }
		s := svcPathsService(svcBackendApplication(func(a *service.Application) { a.ID = "db" }), store, nil, nil, &svcRecordingHost{})
		if _, err := s.Stop(context.Background(), "i1"); !errors.Is(err, svcPathsErr) {
			t.Fatalf("stop = %v", err)
		}
	})
	t.Run("no container runtime", func(t *testing.T) {
		s := svcPathsService(svcContainerApplication(nil), storeWith(stopped(applications.ScopeGlobal)), nil, nil, nil)
		if _, err := s.Start(context.Background(), "i1"); !errors.Is(err, applications.ErrUnavailable) {
			t.Fatalf("start = %v", err)
		}
	})
	t.Run("project container does not start", func(t *testing.T) {
		store := storeWith(stopped(applications.ScopeProject))
		s := svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{}, &svcStaticProjects{ensureErr: svcPathsErr}, nil)
		if _, err := s.Start(context.Background(), "i1"); !errors.Is(err, svcPathsErr) {
			t.Fatalf("start = %v", err)
		}
		if status, _ := svcStatusOf(t, store, "i1"); status != applications.StatusStopped {
			t.Fatalf("a failed project start changed the record to %s", status)
		}
	})
	t.Run("upgrade lacks a newly required input", func(t *testing.T) {
		instance := stopped(applications.ScopeGlobal)
		instance.ApplicationVersion = "1"
		store := storeWith(instance)
		application := svcContainerApplication(func(a *service.Application) {
			a.Env = []service.EnvVar{{Key: "TOKEN", Required: true}}
		})
		s := svcPathsService(application, store, &svcFailingInstaller{}, nil, nil)
		if _, err := s.Start(context.Background(), "i1"); !errors.Is(err, applications.ErrRequiredEnv) {
			t.Fatalf("start = %v", err)
		}
		if status, _ := svcStatusOf(t, store, "i1"); status != applications.StatusError {
			t.Fatalf("status = %s", status)
		}
	})
	t.Run("container does not start", func(t *testing.T) {
		store := storeWith(stopped(applications.ScopeGlobal))
		s := svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{startErr: svcPathsErr}, nil, nil)
		if _, err := s.Start(context.Background(), "i1"); !errors.Is(err, svcPathsErr) {
			t.Fatalf("start = %v", err)
		}
		if status, _ := svcStatusOf(t, store, "i1"); status != applications.StatusError {
			t.Fatalf("status = %s", status)
		}
	})
	t.Run("backend after container does not start", func(t *testing.T) {
		store := storeWith(stopped(applications.ScopeGlobal))
		application := svcContainerApplication(func(a *service.Application) { a.Backend = &service.ApplicationBackend{} })
		s := svcPathsService(application, store, &svcFailingInstaller{}, nil, &svcRecordingHost{ensureErr: svcPathsErr})
		if _, err := s.Start(context.Background(), "i1"); !errors.Is(err, svcPathsErr) {
			t.Fatalf("start = %v", err)
		}
		if status, _ := svcStatusOf(t, store, "i1"); status != applications.StatusError {
			t.Fatalf("status = %s", status)
		}
	})
	t.Run("final record cannot be saved", func(t *testing.T) {
		store := storeWith(stopped(applications.ScopeGlobal))
		store.failPut = func(instance applications.Instance) error {
			if instance.Status == applications.StatusRunning {
				return svcPathsErr
			}
			return nil
		}
		s := svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{}, nil, nil)
		if _, err := s.Start(context.Background(), "i1"); !errors.Is(err, svcPathsErr) {
			t.Fatalf("start = %v", err)
		}
	})
}

// A port change is refused before anything is exposed when the copy, its
// application, or the port does not allow it, and reported when exposing or
// recording it fails.
func TestSetPortFailures(t *testing.T) {
	running := applications.Instance{ID: "i1", ApplicationID: "db", Scope: applications.ScopeGlobal, Status: applications.StatusRunning, ExternalPort: 5432}
	other := applications.Instance{ID: "i2", ApplicationID: "other", Scope: applications.ScopeGlobal, ExternalPort: 6000}
	for _, tc := range []struct {
		name        string
		application service.Application
		store       *svcFakeStore
		installer   *svcFailingInstaller
		port        int
		want        error
	}{
		{"unknown copy", svcContainerApplication(nil), &svcFakeStore{}, &svcFailingInstaller{}, 7000, applications.ErrNotFound},
		{"portless application", svcContainerApplication(func(a *service.Application) { a.Port = service.Port{} }),
			&svcFakeStore{global: []applications.Instance{running}}, &svcFailingInstaller{}, 7000, applications.ErrNotSupported},
		{"ports unreadable", svcContainerApplication(nil),
			&svcFakeStore{global: []applications.Instance{running}, listAllErr: svcPathsErr}, &svcFailingInstaller{}, 7000, svcPathsErr},
		{"port taken", svcContainerApplication(nil),
			&svcFakeStore{global: []applications.Instance{running, other}}, &svcFailingInstaller{}, 6000, applications.ErrPortRange},
		{"expose fails", svcContainerApplication(nil),
			&svcFakeStore{global: []applications.Instance{running}}, &svcFailingInstaller{exposeErr: svcPathsErr}, 7000, svcPathsErr},
		{"record fails", svcContainerApplication(nil),
			&svcFakeStore{global: []applications.Instance{running}, failPut: func(applications.Instance) error { return svcPathsErr }}, &svcFailingInstaller{}, 7000, svcPathsErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := svcPathsService(tc.application, tc.store, tc.installer, nil, nil)
			if _, err := s.SetPort(context.Background(), "i1", tc.port); !errors.Is(err, tc.want) {
				t.Fatalf("set port = %v, want %v", err, tc.want)
			}
		})
	}
	s := svcPathsService(svcContainerApplication(nil), &svcFakeStore{global: []applications.Instance{running}}, &svcFailingInstaller{}, nil, nil)
	view, err := s.SetPort(context.Background(), "i1", 5432)
	if err != nil || view.ExternalPort != 5432 {
		t.Fatalf("keeping the current port = %+v, %v", view, err)
	}
}

// Installing refuses, before recording anything, what it cannot place: a
// cancelled request, a missing runtime or project, an unreadable project, a
// port out of range, or no free port.
func TestInstallPlacementFailures(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name      string
		ctx       context.Context
		installer service.Installer
		projects  *svcStaticProjects
		store     *svcFakeStore
		request   service.InstallRequest
		want      error
	}{
		{"cancelled", cancelled, &svcFailingInstaller{}, nil, &svcFakeStore{},
			service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal}, context.Canceled},
		{"no container runtime", context.Background(), nil, nil, &svcFakeStore{},
			service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal}, applications.ErrUnavailable},
		{"project without id", context.Background(), &svcFailingInstaller{}, &svcStaticProjects{}, &svcFakeStore{},
			service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeProject}, applications.ErrProjectneeded},
		{"no project directory", context.Background(), &svcFailingInstaller{}, nil, &svcFakeStore{},
			service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "p1"}, applications.ErrUnavailable},
		{"project container unknown", context.Background(), &svcFailingInstaller{}, &svcStaticProjects{containerErr: svcPathsErr}, &svcFakeStore{},
			service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "p1"}, svcPathsErr},
		{"project container does not start", context.Background(), &svcFailingInstaller{}, &svcStaticProjects{container: "proj", ensureErr: svcPathsErr}, &svcFakeStore{},
			service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "p1"}, svcPathsErr},
		{"port out of range", context.Background(), &svcFailingInstaller{}, nil, &svcFakeStore{},
			service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal, ExternalPort: 70000}, applications.ErrPortRange},
		{"ports unreadable", context.Background(), &svcFailingInstaller{}, nil, &svcFakeStore{listAllErr: svcPathsErr},
			service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal}, svcPathsErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var projects service.ProjectContainers
			if tc.projects != nil {
				projects = tc.projects
			}
			s := svcPathsService(svcContainerApplication(nil), tc.store, tc.installer, projects, nil)
			if _, err := s.Install(tc.ctx, tc.request); !errors.Is(err, tc.want) {
				t.Fatalf("install = %v, want %v", err, tc.want)
			}
			if len(tc.store.puts) != 0 {
				t.Fatalf("a refused install recorded %+v", tc.store.puts)
			}
		})
	}
}

// svcRefusingAllocator has no free port.
type svcRefusingAllocator struct{}

func (svcRefusingAllocator) Allocate(context.Context, string, int, map[int]bool) (int, error) {
	return 0, svcPathsErr
}

// An install with no free host port records nothing; one that names its
// protocol and bind address keeps them on the copy.
func TestInstallPortAllocation(t *testing.T) {
	store := &svcFakeStore{}
	s := service.New(&svcSingleRegistry{application: svcContainerApplication(nil)}, store, &svcFailingInstaller{}, nil, svcRefusingAllocator{})
	if _, err := s.Install(context.Background(), service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal}); !errors.Is(err, svcPathsErr) {
		t.Fatalf("install without a free port = %v", err)
	}

	application := svcContainerApplication(func(a *service.Application) {
		a.Port = service.Port{Internal: 53, Protocol: applications.ProtocolUDP, BindAddress: "0.0.0.0"}
	})
	store = &svcFakeStore{}
	s = svcPathsService(application, store, &svcFailingInstaller{}, nil, nil)
	view, err := s.Install(context.Background(), service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal, BindAddress: "10.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if view.Protocol != applications.ProtocolUDP || view.BindAddress != "10.0.0.1" || view.ContainerName != applications.AppContainerPrefix+view.ID {
		t.Fatalf("copy = %+v", view.Instance)
	}
	store = &svcFakeStore{}
	s = svcPathsService(application, store, &svcFailingInstaller{}, nil, nil)
	if view, err = s.Install(context.Background(), service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal}); err != nil || view.BindAddress != "0.0.0.0" {
		t.Fatalf("application bind address = %+v, %v", view.Instance, err)
	}
}

// Retrying over a failed attempt tears the attempt down first; an attempt
// whose application is gone, or whose teardown fails, blocks the retry.
func TestInstallRetryOverFailedAttemptFailures(t *testing.T) {
	failed := applications.Instance{ID: "old", ApplicationID: "db", Scope: applications.ScopeGlobal, Status: applications.StatusError}

	store := &svcFakeStore{global: []applications.Instance{failed}}
	s := svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{uninstallErr: svcPathsErr}, nil, nil)
	if _, err := s.Install(context.Background(), service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal}); !errors.Is(err, svcPathsErr) {
		t.Fatalf("retry with a failing teardown = %v", err)
	}

	store = &svcFakeStore{global: []applications.Instance{failed}, listGlobalErr: svcPathsErr}
	s = svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{}, nil, nil)
	if _, err := s.Install(context.Background(), service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal}); !errors.Is(err, svcPathsErr) {
		t.Fatalf("retry over unreadable copies = %v", err)
	}
}

// An upgrade that cannot run reports why on the copy's outcome and leaves it
// in the error state, and one that has nothing to read upgrades nothing.
func TestUpgradeFailuresAreReported(t *testing.T) {
	outdated := func(scope applications.Scope) applications.Instance {
		instance := applications.Instance{ID: "i1", Name: "db", ApplicationID: "db", ApplicationVersion: "1", Scope: scope, Status: applications.StatusRunning}
		if scope == applications.ScopeProject {
			instance.ProjectID = "p1"
		}
		return instance
	}
	for _, tc := range []struct {
		name        string
		application service.Application
		installer   service.Installer
		projects    service.ProjectContainers
		host        service.BackendHost
		scope       applications.Scope
	}{
		{"no container runtime", svcContainerApplication(nil), nil, nil, nil, applications.ScopeGlobal},
		{"new required input", svcContainerApplication(func(a *service.Application) { a.Env = []service.EnvVar{{Key: "TOKEN", Required: true}} }),
			&svcFailingInstaller{}, nil, nil, applications.ScopeGlobal},
		{"project container does not start", svcContainerApplication(nil), &svcFailingInstaller{},
			&svcRunningProjects{svcStaticProjects: svcStaticProjects{ensureErr: svcPathsErr}, up: map[string]bool{"p1": true}}, nil, applications.ScopeProject},
		{"backend does not stop", svcContainerApplication(func(a *service.Application) { a.Backend = &service.ApplicationBackend{} }),
			&svcFailingInstaller{}, nil, &svcRecordingHost{stopErr: svcPathsErr}, applications.ScopeGlobal},
		{"install fails", svcContainerApplication(nil), &svcFailingInstaller{installErr: svcPathsErr}, nil, nil, applications.ScopeGlobal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance := outdated(tc.scope)
			store := &svcFakeStore{global: []applications.Instance{instance}}
			if tc.scope == applications.ScopeProject {
				store = &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {instance}}}
			}
			s := svcPathsService(tc.application, store, tc.installer, tc.projects, tc.host)
			outcomes := s.UpgradeOutdated(context.Background())
			if len(outcomes) != 1 || outcomes[0].Error == "" || outcomes[0].From != "1" || outcomes[0].To != "2" {
				t.Fatalf("outcomes = %+v", outcomes)
			}
			if status, _ := svcStatusOf(t, store, "i1"); status != applications.StatusError {
				t.Fatalf("status = %s", status)
			}
		})
	}

	store := &svcFakeStore{listAllErr: svcPathsErr, listProjectErr: svcPathsErr}
	s := svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{}, nil, nil)
	if outcomes := s.UpgradeOutdated(context.Background()); outcomes != nil {
		t.Fatalf("unreadable copies upgraded %+v", outcomes)
	}
	if outcomes := s.UpgradeProject(context.Background(), "p1"); outcomes != nil {
		t.Fatalf("unreadable project upgraded %+v", outcomes)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	store = &svcFakeStore{global: []applications.Instance{outdated(applications.ScopeGlobal)}, byProject: map[string][]applications.Instance{"p1": {outdated(applications.ScopeProject)}}}
	s = svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{}, nil, nil)
	if outcomes := s.UpgradeOutdated(cancelled); len(outcomes) != 0 {
		t.Fatalf("a cancelled startup upgraded %+v", outcomes)
	}
	if outcomes := s.UpgradeProject(cancelled, "p1"); len(outcomes) != 0 {
		t.Fatalf("a cancelled project start upgraded %+v", outcomes)
	}
	if outcomes := s.UpgradeProject(context.Background(), "p1"); len(outcomes) != 1 || outcomes[0].Error != "" {
		t.Fatalf("project upgrade = %+v", outcomes)
	}
}

// Background backends are restored once started and on every pass until the
// service is closed; ordinary backends stay lazy, and a backend that cannot
// start does not stop the others.
func TestBackgroundBackendsAreRestoredUntilClose(t *testing.T) {
	background := svcBackendApplication(func(a *service.Application) { a.Backend.Background = true })
	store := &svcFakeStore{global: []applications.Instance{
		{ID: "a", ApplicationID: "demo", Scope: applications.ScopeGlobal, Status: applications.StatusRunning},
		{ID: "b", ApplicationID: "demo", Scope: applications.ScopeGlobal, Status: applications.StatusStopped},
	}}
	host := &svcRecordingHost{}
	s := service.New(&svcSingleRegistry{application: background}, store, nil, nil, nil, service.WithBackendHost(host))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.StartBackground(ctx)
	s.StartBackground(ctx)
	svcEventually(t, func() bool { return len(host.ensuredIDs()) > 0 })
	s.Close()
	s.Close()
	if ids := host.ensuredIDs(); ids[0] != "a" {
		t.Fatalf("restored %v, want only the running copy", ids)
	}

	// An unreadable store and a failing backend are logged, not fatal.
	failing := service.New(&svcSingleRegistry{application: background}, &svcFakeStore{listAllErr: svcPathsErr}, nil, nil, nil, service.WithBackendHost(host))
	failing.RestoreBackground(context.Background())
	broken := service.New(&svcSingleRegistry{application: background}, &svcFakeStore{global: store.global}, nil, nil, nil,
		service.WithBackendHost(&svcRecordingHost{ensureErr: svcPathsErr}))
	broken.RestoreBackground(context.Background())
	cancelled, stop := context.WithCancel(context.Background())
	stop()
	before := len(host.ensuredIDs())
	s.RestoreBackground(cancelled)
	if len(host.ensuredIDs()) != before {
		t.Fatal("a cancelled restore started a backend")
	}
}

// svcRedactingInstaller uses the progress helpers an installer is given,
// the way the container installer does.
type svcRedactingInstaller struct {
	svcFailingInstaller
	redacted chan string
}

// Install reports a phase, writes output, and fails with output that carries
// the secret it was given.
func (i *svcRedactingInstaller) Install(ctx context.Context, spec service.InstallSpec) error {
	service.ReportInstallProgress(ctx, "script", "Running the install script")
	fmt.Fprintf(service.InstallOutput(ctx), "password is %s\n", spec.Instance.Env["PASSWORD"])
	i.redacted <- service.RedactInstallText(ctx, "failed with "+spec.Instance.Env["PASSWORD"])
	return svcPathsErr
}

// Install output, errors, and the text an installer redacts never carry a
// secret input, and a global install into every project reports each one.
func TestObservedInstallRedactsWhatInstallersReport(t *testing.T) {
	if got := service.RedactInstallText(context.Background(), "secret"); got != "secret" {
		t.Fatalf("an unobserved install redacted %q", got)
	}
	application := svcContainerApplication(func(a *service.Application) {
		a.Env = []service.EnvVar{{Key: "PASSWORD", Secret: true, Required: true}}
		a.GloballyInstalledInsideContainers = true
	})
	installer := &svcRedactingInstaller{redacted: make(chan string, 1)}
	store := &svcFakeStore{}
	s := service.New(&svcSingleRegistry{application: application}, store, installer,
		&svcStaticProjects{container: "proj", projectIDs: []string{"p1"}}, &svcCountingAllocator{},
		service.WithInstallRuns(context.Background()))
	if _, err := s.StartInstall(context.Background(), service.InstallRequest{
		ApplicationID: "db", Scope: applications.ScopeGlobal, Env: map[string]string{"PASSWORD": "hunter22"},
	}); err != nil {
		t.Fatal(err)
	}
	if redacted := <-installer.redacted; strings.Contains(redacted, "hunter22") || !strings.Contains(redacted, "[redacted]") {
		t.Fatalf("installer redaction = %q", redacted)
	}
	var run service.InstallRun
	svcEventually(t, func() bool {
		runs, err := s.Installations(context.Background(), applications.ScopeGlobal, "")
		if err != nil || len(runs) != 1 {
			return false
		}
		run = runs[0]
		return run.State == "failed"
	})
	if strings.Contains(run.Log, "hunter22") || strings.Contains(run.Error, "hunter22") ||
		!strings.Contains(run.Log, "Installing application in project containers") || run.Progress.CurrentItem != "p1" {
		t.Fatalf("run = %+v", run)
	}
}

// Starting an observed install refuses what the synchronous install would,
// before it starts anything.
func TestStartInstallRefusals(t *testing.T) {
	application := svcContainerApplication(func(a *service.Application) {
		a.Env = []service.EnvVar{{Key: "TOKEN", Required: true}}
	})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	installing := applications.Instance{ID: "i1", ApplicationID: "db", Scope: applications.ScopeGlobal, Status: applications.StatusInstalling}
	running := applications.Instance{ID: "i1", ApplicationID: "db", Scope: applications.ScopeGlobal, Status: applications.StatusRunning}
	valid := service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal, Env: map[string]string{"TOKEN": "x"}}
	for _, tc := range []struct {
		name    string
		ctx     context.Context
		store   *svcFakeStore
		request service.InstallRequest
		worker  context.Context
		want    error
	}{
		{"unknown application", context.Background(), &svcFakeStore{}, service.InstallRequest{ApplicationID: "nope", Scope: applications.ScopeGlobal}, nil, applications.ErrUnknownApplication},
		{"unsupported scope", context.Background(), &svcFakeStore{}, service.InstallRequest{ApplicationID: "db", Scope: "elsewhere"}, nil, applications.ErrScope},
		{"project without id", context.Background(), &svcFakeStore{}, service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeProject}, nil, applications.ErrProjectneeded},
		{"port out of range", context.Background(), &svcFakeStore{}, service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal, ExternalPort: -1}, nil, applications.ErrPortRange},
		{"missing input", context.Background(), &svcFakeStore{}, service.InstallRequest{ApplicationID: "db", Scope: applications.ScopeGlobal}, nil, applications.ErrRequiredEnv},
		{"cancelled request", cancelled, &svcFakeStore{}, valid, nil, context.Canceled},
		{"unreadable copies", context.Background(), &svcFakeStore{listAllErr: svcPathsErr}, valid, nil, svcPathsErr},
		{"unreadable scope", context.Background(), &svcFakeStore{listGlobalErr: svcPathsErr}, valid, nil, svcPathsErr},
		{"installing elsewhere", context.Background(), &svcFakeStore{global: []applications.Instance{installing}, missing: map[string]bool{"i1": true}}, valid, nil, applications.ErrInstallInProgress},
		{"already installed", context.Background(), &svcFakeStore{global: []applications.Instance{running}}, valid, nil, applications.ErrAlreadyInstalled},
		{"server shutting down", context.Background(), &svcFakeStore{}, valid, cancelled, context.Canceled},
		{"interrupted install not recorded", context.Background(), &svcFakeStore{global: []applications.Instance{installing}, failPut: func(applications.Instance) error { return svcPathsErr }}, valid, nil, svcPathsErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			options := []service.Option{}
			if tc.worker != nil {
				options = append(options, service.WithInstallRuns(tc.worker))
			}
			s := service.New(&svcSingleRegistry{application: application}, tc.store, &svcFailingInstaller{}, nil, &svcCountingAllocator{}, options...)
			if _, err := s.StartInstall(tc.ctx, tc.request); !errors.Is(err, tc.want) {
				t.Fatalf("start install = %v, want %v", err, tc.want)
			}
		})
	}

	s := service.New(&svcSingleRegistry{application: application}, &svcFakeStore{listAllErr: svcPathsErr}, nil, nil, nil)
	if _, err := s.Installations(context.Background(), applications.ScopeGlobal, ""); !errors.Is(err, svcPathsErr) {
		t.Fatalf("installations over unreadable copies = %v", err)
	}
	store := &svcFakeStore{global: []applications.Instance{installing}, failPut: func(applications.Instance) error { return svcPathsErr }}
	s = service.New(&svcSingleRegistry{application: application}, store, nil, nil, nil)
	if _, err := s.Installations(context.Background(), applications.ScopeGlobal, ""); !errors.Is(err, svcPathsErr) {
		t.Fatalf("installations that cannot record an interruption = %v", err)
	}
}

// A project restore that cannot read the project, or one of whose copies
// cannot be reprovisioned, reports it; copies outside a container are left
// alone.
func TestRestoreProjectFailures(t *testing.T) {
	running := applications.Instance{ID: "i1", ApplicationID: "db", Scope: applications.ScopeProject, ProjectID: "p1", Status: applications.StatusRunning}
	s := svcPathsService(svcContainerApplication(nil), &svcFakeStore{listProjectErr: svcPathsErr}, &svcFailingInstaller{}, nil, nil)
	if err := s.RestoreProject(context.Background(), "p1"); !errors.Is(err, svcPathsErr) {
		t.Fatalf("restore over an unreadable project = %v", err)
	}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {running}}}
	s = svcPathsService(svcContainerApplication(nil), store, nil, nil, nil)
	if err := s.RestoreProject(context.Background(), "p1"); !errors.Is(err, applications.ErrUnavailable) {
		t.Fatalf("restore without a runtime = %v", err)
	}
	if status, _ := svcStatusOf(t, store, "i1"); status != applications.StatusError {
		t.Fatalf("status = %s", status)
	}
	// A formerly host-only record needs a project lookup before restore.
	store = &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {running}}}
	s = svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{}, nil, nil)
	if err := s.RestoreProject(t.Context(), "p1"); !errors.Is(err, applications.ErrUnavailable) {
		t.Fatalf("restore without a container target = %v", err)
	}
	running.ContainerName = "project-p1"
	store = &svcFakeStore{byProject: map[string][]applications.Instance{"p1": {running}}}
	s = svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{installErr: svcPathsErr}, nil, nil)
	if err := s.RestoreProject(context.Background(), "p1"); !errors.Is(err, svcPathsErr) || !strings.Contains(err.Error(), "restore application db") {
		t.Fatalf("restore with a failing install = %v", err)
	}
}

// An uninstall that cannot finish reports the step that failed and keeps the
// record.
func TestUninstallFailures(t *testing.T) {
	instance := applications.Instance{ID: "i1", ApplicationID: "db", Scope: applications.ScopeGlobal, Status: applications.StatusRunning}
	store := &svcFakeStore{global: []applications.Instance{instance}}
	s := svcPathsService(svcContainerApplication(nil), store, nil, nil, nil)
	if err := s.Uninstall(context.Background(), "i1"); !errors.Is(err, applications.ErrUnavailable) {
		t.Fatalf("uninstall without a runtime = %v", err)
	}
	store = &svcFakeStore{global: []applications.Instance{instance}, deleteErr: svcPathsErr}
	s = svcPathsService(svcContainerApplication(nil), store, &svcFailingInstaller{}, nil, nil)
	if err := s.Uninstall(context.Background(), "i1"); !errors.Is(err, svcPathsErr) {
		t.Fatalf("uninstall that cannot delete = %v", err)
	}
	if err := s.Uninstall(context.Background(), "missing"); !errors.Is(err, applications.ErrNotFound) {
		t.Fatalf("uninstall of nothing = %v", err)
	}
}

// Removing a package whose copies the catalog no longer describes drops
// their records and backends, and reports a copy that changed application,
// a backend that cannot be removed, or a record that cannot be deleted.
func TestRemovePackageOfUnknownApplicationFailures(t *testing.T) {
	orphan := applications.Instance{ID: "i1", ApplicationID: "gone", Scope: applications.ScopeGlobal, Status: applications.StatusRunning}
	for _, tc := range []struct {
		name  string
		store *svcFakeStore
		host  *svcRecordingHost
	}{
		{"backend not removed", &svcFakeStore{global: []applications.Instance{orphan}}, &svcRecordingHost{removeErr: svcPathsErr}},
		{"record not deleted", &svcFakeStore{global: []applications.Instance{orphan}, deleteErr: svcPathsErr}, &svcRecordingHost{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := service.New(&svcSingleRegistry{absent: true}, tc.store, nil, nil, nil,
				service.WithBackendHost(tc.host), service.WithPackageCatalog(&svcRecordingCatalog{}))
			_, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{ID: "gone", UninstallInstalled: true})
			if !errors.Is(err, applications.ErrPackageInUse) || !strings.Contains(err.Error(), svcPathsErr.Error()) {
				t.Fatalf("remove = %v", err)
			}
		})
	}
	catalog := &svcRecordingCatalog{stored: []service.PackageView{{Package: applications.Package{ID: "gone"}}}}
	s := service.New(&svcSingleRegistry{absent: true}, &svcFakeStore{listAllErr: svcPathsErr}, nil, nil, nil, service.WithPackageCatalog(catalog))
	if _, err := s.RemovePackage(context.Background(), service.RemovePackageRequest{ID: "gone"}); !errors.Is(err, svcPathsErr) {
		t.Fatalf("remove over unreadable copies = %v", err)
	}
	if _, err := s.Packages(context.Background()); !errors.Is(err, svcPathsErr) {
		t.Fatalf("packages over unreadable copies = %v", err)
	}
}

// Agent turns and tools report the runtime unavailable without one, and a
// backend reached without a host reports the module unavailable.
func TestAgentCapabilitiesWithoutRuntime(t *testing.T) {
	s := service.New(&svcSingleRegistry{application: svcBackendApplication(nil)}, &svcFakeStore{}, nil, nil, nil)
	turns := s.AgentTurnsForInstance("i1")
	if _, err := turns.Start(api.AgentTurnRequest{RequestID: "r", ChatID: "c", Prompt: "p"}); !errors.Is(err, api.ErrAgentUnavailable) {
		t.Fatalf("start = %v", err)
	}
	if _, err := turns.Read(api.AgentTurnQuery{RequestID: "r"}); !errors.Is(err, api.ErrAgentUnavailable) {
		t.Fatalf("read = %v", err)
	}
	if err := turns.Forget("r"); !errors.Is(err, api.ErrAgentUnavailable) {
		t.Fatalf("forget = %v", err)
	}
	if _, err := s.CallAgentApplication(context.Background(), "token", "demo", api.Request{}); !errors.Is(err, applications.ErrInvalidAgentGrant) {
		t.Fatalf("call = %v", err)
	}
	withTools := service.New(&svcSingleRegistry{application: svcBackendApplication(nil)}, &svcFakeStore{}, nil, nil, nil, service.WithAgentToolURL("https://remote.test"))
	if _, err := withTools.CallAgentApplication(context.Background(), "token", "demo", api.Request{}); !errors.Is(err, applications.ErrInvalidAgentGrant) {
		t.Fatalf("call without a runtime = %v", err)
	}
	if err := s.RestoreBackend(context.Background(), "missing"); !errors.Is(err, applications.ErrNotFound) {
		t.Fatalf("restore of nothing = %v", err)
	}
	if _, err := s.DescribeBackend(context.Background(), "i1", svcAnyCaller()); !errors.Is(err, applications.ErrUnavailable) {
		t.Fatalf("describe without a host = %v", err)
	}
}

// svcListingStore counts inventory reads, failing every one of them.
type svcListingStore struct {
	svcFakeStore
	listed chan struct{}
}

// ListAll reports the read and fails it.
func (s *svcListingStore) ListAll(context.Context) ([]applications.Instance, error) {
	select {
	case s.listed <- struct{}{}:
	default:
	}
	return nil, svcPathsErr
}

// An event whose subscribers cannot be read is dropped and later events
// still route; an event arriving after the router stopped is ignored.
func TestEventRoutingSurvivesAnUnreadableInventory(t *testing.T) {
	source := svcNewEventSource()
	store := &svcListingStore{listed: make(chan struct{}, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	s := service.New(&svcSingleRegistry{application: svcBackendApplication(nil)}, store, nil, nil, nil,
		service.WithBackendHost(&svcRecordingHost{}), service.WithEventSource(ctx, source))
	source.publish(api.Event{Source: api.EventSource{Publisher: "core.projects"}, Name: "project.created", Version: 1})
	svcAwaitSignal(t, store.listed, "the router reading its subscribers")
	source.publish(api.Event{Source: api.EventSource{Publisher: "core.projects"}, Name: "project.created", Version: 1})
	svcAwaitSignal(t, store.listed, "the router reading its subscribers again")
	cancel()
	source.publish(api.Event{Source: api.EventSource{Publisher: "core.projects"}, Name: "project.deleted", Version: 1})
	s.Close()
}

// The error an instance keeps masks a secret even when the message ends
// part-way through it.
func TestInstanceErrorMasksATrailingPartialSecret(t *testing.T) {
	application := svcContainerApplication(func(a *service.Application) {
		a.Env = []service.EnvVar{{Key: "PASSWORD", Secret: true}}
	})
	store := &svcFakeStore{}
	s := svcPathsService(application, store, &svcFailingInstaller{installErr: errors.New("could not use hunt")}, nil, nil)
	if _, err := s.Install(context.Background(), service.InstallRequest{
		ApplicationID: "db", Scope: applications.ScopeGlobal, Env: map[string]string{"PASSWORD": "hunter22"},
	}); err == nil {
		t.Fatal("a failing install succeeded")
	}
	views, err := s.ListGlobal(context.Background())
	if err != nil || len(views) != 1 {
		t.Fatalf("views = %+v, %v", views, err)
	}
	if views[0].Error != "could not use [redacted]" {
		t.Fatalf("instance error = %q", views[0].Error)
	}
}

// svcClosedPrompts starts runs that end without reporting a result.
type svcClosedPrompts struct{ started chan struct{} }

// Start returns a run whose result channel is already closed.
func (p *svcClosedPrompts) Start(runservice.StartInput, func(chat.Event)) (runservice.RunHandle, error) {
	done := make(chan runservice.RunResult)
	close(done)
	close(p.started)
	return runservice.RunHandle{TurnID: "turn", Done: done}, nil
}

// A run that ends without a result is recorded as failed, not left running.
func TestAgentTurnEndingWithoutAResultFails(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	prompts := &svcClosedPrompts{started: make(chan struct{})}
	deps := f.dependencies()
	deps.Prompts = prompts
	s := svcAgentService(t, f, context.Background(), deps)
	turns := s.AgentTurnsForInstance("reminders")
	if _, err := turns.Start(svcAgentInput("job")); err != nil {
		t.Fatal(err)
	}
	svcEventually(t, func() bool {
		turn, err := turns.Read(api.AgentTurnQuery{RequestID: "job"})
		return err == nil && turn.Status == "failed" && turn.Error == "agent run ended without a result"
	})
}
