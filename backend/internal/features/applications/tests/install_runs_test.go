package tests

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

type svcObservedTestInstaller struct {
	svcRecordingInstaller
	entered chan context.Context
	result  chan error
	calls   atomic.Int32
}

func (i *svcObservedTestInstaller) Install(ctx context.Context, spec service.InstallSpec) error {
	i.calls.Add(1)
	service.ReportInstallProgress(ctx, "download", "Downloading application dependencies")
	_, _ = fmt.Fprint(service.InstallOutput(ctx), "Download started\npassword=super-")
	i.entered <- ctx
	select {
	case err := <-i.result:
		_, _ = fmt.Fprint(service.InstallOutput(ctx), "secret\nDownload finished\n")
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func svcAwaitInstallState(t *testing.T, s *service.Service, req service.InstallRequest, state string) service.InstallRun {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		runs, err := s.Installations(context.Background(), req.Scope, req.ProjectID)
		if err != nil {
			t.Fatal(err)
		}
		for _, run := range runs {
			if run.ApplicationID == req.ApplicationID && run.State == state {
				return run
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("installation never became %s", state)
	return service.InstallRun{}
}

// svcObservedFixture binds observed installs to runs, the context server
// shutdown cancels.
func svcObservedFixture(t *testing.T, runs context.Context) (*service.Service, *svcObservedTestInstaller, *svcFakeStore, service.InstallRequest) {
	t.Helper()
	app := svcDatabaseApplication("1")
	app.Env = []service.EnvVar{{Key: "PASSWORD", Secret: true, Required: true}}
	installer := &svcObservedTestInstaller{entered: make(chan context.Context, 2), result: make(chan error, 2)}
	store := &svcFakeStore{}
	s := service.New(&svcSingleRegistry{application: app}, store, installer, nil, &svcCountingAllocator{},
		service.WithInstallRuns(runs))
	req := service.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal, Env: map[string]string{"PASSWORD": "super-secret"}}
	return s, installer, store, req
}

func TestObservedInstallReportsLiveOutputAndRequiresManualRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s, installer, store, req := svcObservedFixture(t, ctx)
	requestCtx, cancelRequest := context.WithCancel(context.Background())
	initial, err := s.StartInstall(requestCtx, req)
	if err != nil || initial.State != "running" {
		t.Fatalf("start=%+v error=%v", initial, err)
	}
	worker := <-installer.entered
	cancelRequest()
	if worker.Err() != nil {
		t.Fatal("closing the HTTP request cancelled the installation")
	}
	live := svcAwaitInstallState(t, s, req, "running")
	if live.Progress.Phase != "download" || !strings.Contains(live.Log, "Download started") || strings.Contains(live.Log, "super-") {
		t.Fatalf("live progress leaked input or arrived too late: %+v", live)
	}
	if _, err := s.StartInstall(context.Background(), req); !errors.Is(err, applications.ErrInstallInProgress) {
		t.Fatalf("duplicate attempt=%v", err)
	}
	installer.result <- errors.New("curl: (56) connection reset, password=super-secret")
	failed := svcAwaitInstallState(t, s, req, "failed")
	if !strings.Contains(failed.Error, "connection reset") || strings.Contains(failed.Error+failed.Log, "super-secret") {
		t.Fatalf("failure=%+v", failed)
	}
	if installer.calls.Load() != 1 {
		t.Fatal("failed download was retried automatically")
	}
	service.ReportInstallProgress(worker, "late", "Late progress")
	_, _ = fmt.Fprint(service.InstallOutput(worker), "late output super-secret")
	settled := svcAwaitInstallState(t, s, req, "failed")
	if settled.Log != failed.Log || settled.Progress != failed.Progress {
		t.Fatal("completed attempt accepted late output")
	}
	instances, _ := store.ListGlobal(context.Background())
	if len(instances) != 1 || instances[0].Status != applications.StatusError {
		t.Fatalf("saved failure=%+v", instances)
	}
	retry, err := s.StartInstall(context.Background(), req)
	if err != nil || retry.ID == initial.ID {
		t.Fatalf("retry=%+v error=%v", retry, err)
	}
	<-installer.entered
	installer.result <- nil
	done := svcAwaitInstallState(t, s, req, "succeeded")
	if done.Error != "" || strings.Contains(done.Log, "connection reset") {
		t.Fatalf("retry kept previous error: %+v", done)
	}
	instances, _ = store.ListGlobal(context.Background())
	if len(instances) != 1 || instances[0].Status != applications.StatusRunning {
		t.Fatalf("retry instances=%+v", instances)
	}
}

func TestObservedInstallShutdownPersistsRetryableFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s, installer, store, req := svcObservedFixture(t, ctx)
	if _, err := s.StartInstall(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	<-installer.entered
	cancel()
	run := svcAwaitInstallState(t, s, req, "failed")
	if strings.Contains(run.Log, "super-") {
		t.Fatalf("cancelled partial secret leaked: %q", run.Log)
	}
	instances, _ := store.ListGlobal(context.Background())
	if len(instances) != 1 || instances[0].Status != applications.StatusError {
		t.Fatalf("cancelled attempt is not retryable: %+v", instances)
	}
}

type svcBlockedInstallHost struct {
	svcRecordingHost
	entered chan struct{}
	release chan struct{}
}

func (h *svcBlockedInstallHost) Ensure(ctx context.Context, _ api.Instance) (api.Descriptor, error) {
	close(h.entered)
	select {
	case <-h.release:
		return api.Descriptor{}, nil
	case <-ctx.Done():
		return api.Descriptor{}, ctx.Err()
	}
}

func TestBackendOnlyApplicationStaysInstallingUntilItsBackendIsReady(t *testing.T) {
	app := svcBackendApplication(nil)
	host := &svcBlockedInstallHost{entered: make(chan struct{}), release: make(chan struct{})}
	store := &svcFakeStore{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := service.New(&svcSingleRegistry{application: app}, store, nil, nil, nil,
		service.WithBackendHost(host), service.WithInstallRuns(ctx))
	req := service.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal}
	if _, err := s.StartInstall(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	<-host.entered
	instances, _ := store.ListGlobal(context.Background())
	if len(instances) != 1 || instances[0].Status != applications.StatusInstalling {
		t.Fatalf("backend exposed before readiness: %+v", instances)
	}
	close(host.release)
	svcAwaitInstallState(t, s, req, "succeeded")
	instances, _ = store.ListGlobal(context.Background())
	if instances[0].Status != applications.StatusRunning {
		t.Fatalf("ready backend status=%s", instances[0].Status)
	}
}

func TestInterruptedRunRecoversInstanceAndCanBeRetried(t *testing.T) {
	app := svcDatabaseApplication("1")
	store := &svcFakeStore{global: []applications.Instance{svcInstalledAt("old", "", "1", applications.StatusInstalling)}}
	s := service.New(&svcSingleRegistry{application: app}, store, &svcRecordingInstaller{}, nil, &svcCountingAllocator{}, service.WithInstallRuns(context.Background()))
	runs, err := s.Installations(context.Background(), applications.ScopeGlobal, "")
	if err != nil || len(runs) != 0 {
		t.Fatalf("restarted server retained live logs: %+v %v", runs, err)
	}
	interrupted, _, _ := store.Get(context.Background(), "old")
	if interrupted.Status != applications.StatusError || !strings.Contains(interrupted.Error, "server restart") {
		t.Fatalf("interrupted instance is not retryable: %+v", interrupted)
	}
	if _, err := s.StartInstall(context.Background(), service.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal}); err != nil {
		t.Fatal(err)
	}
	svcAwaitInstallState(t, s, service.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal}, "succeeded")
	instances, _ := store.ListGlobal(context.Background())
	if len(instances) != 1 || instances[0].ID == "old" || instances[0].Status != applications.StatusRunning {
		t.Fatalf("recovered retry=%+v", instances)
	}
}

func TestPollingDoesNotInterruptSynchronousInstall(t *testing.T) {
	app := svcBackendApplication(nil)
	host := &svcBlockedInstallHost{entered: make(chan struct{}), release: make(chan struct{})}
	s, store := svcBackendService(app, nil, host)
	done := make(chan error, 1)
	go func() {
		_, err := s.Install(context.Background(), service.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal})
		done <- err
	}()
	<-host.entered
	runs, err := s.Installations(context.Background(), applications.ScopeGlobal, "")
	instances, _ := store.ListGlobal(context.Background())
	close(host.release)
	if installErr := <-done; installErr != nil {
		t.Fatal(installErr)
	}
	if err != nil || len(runs) != 0 || len(instances) != 1 || instances[0].Status != applications.StatusInstalling {
		t.Fatalf("polling changed a live synchronous install: runs=%+v instances=%+v err=%v", runs, instances, err)
	}
}

// svcChunkedInstaller writes its first chunk of install output, waits for
// the test to read the live log, then writes the rest — the shape of a
// secret split across two pipe reads.
type svcChunkedInstaller struct {
	svcRecordingInstaller
	first, rest string
	written     chan struct{}
	resume      chan struct{}
	once        sync.Once
}

func svcNewChunkedInstaller(first, rest string) *svcChunkedInstaller {
	return &svcChunkedInstaller{first: first, rest: rest, written: make(chan struct{}), resume: make(chan struct{})}
}

func (i *svcChunkedInstaller) Install(ctx context.Context, spec service.InstallSpec) error {
	_, _ = fmt.Fprint(service.InstallOutput(ctx), i.first)
	i.once.Do(func() { close(i.written) })
	select {
	case <-i.resume:
	case <-ctx.Done():
		return ctx.Err()
	}
	_, _ = fmt.Fprint(service.InstallOutput(ctx), i.rest)
	return i.svcRecordingInstaller.Install(ctx, spec)
}

// svcChunkedInstall runs one observed install of an application whose KEY
// input is secret, through installer, and returns the live log after the
// first chunk and the finished log.
func svcChunkedInstall(t *testing.T, secret string, installer *svcChunkedInstaller) (string, string) {
	t.Helper()
	application := svcPortlessApplication()
	application.Scopes = []applications.Scope{applications.ScopeGlobal}
	application.Env = []service.EnvVar{{Key: "KEY", Secret: true}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := service.New(&svcSingleRegistry{application: application}, &svcFakeStore{}, installer, nil, nil,
		service.WithInstallRuns(ctx))
	req := service.InstallRequest{ApplicationID: application.ID, Scope: applications.ScopeGlobal, Env: map[string]string{"KEY": secret}}
	if _, err := s.StartInstall(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	svcAwaitSignal(t, installer.written, "the first chunk of install output")
	live := svcAwaitInstallState(t, s, req, "running").Log
	close(installer.resume)
	return live, svcAwaitInstallState(t, s, req, "succeeded").Log
}

func TestInstallLogRedactsSecretsSplitAcrossEveryByteBoundary(t *testing.T) {
	secret := "a multi-line\nsecret-value"
	encoded := base64.StdEncoding.EncodeToString([]byte(secret))
	for _, value := range []string{secret, encoded} {
		for split := 1; split < len(value); split++ {
			installer := svcNewChunkedInstaller("before\n"+value[:split], value[split:]+"\nafter")
			live, finished := svcChunkedInstall(t, secret, installer)
			if !strings.HasSuffix(live, "before\n") {
				t.Fatalf("partial secret exposed at %d: %q", split, live)
			}
			if !strings.Contains(finished, "before\n[redacted]\nafter") || strings.Contains(finished, "secret-value") {
				t.Fatalf("redaction=%q", finished)
			}
		}
	}
	installer := svcNewChunkedInstaller(strings.Repeat("x", applications.InstallLogLimit*2)+"\nlast line", "")
	live, _ := svcChunkedInstall(t, "unused-secret", installer)
	if len(live) > applications.InstallLogLimit || !strings.HasSuffix(live, "last line") {
		t.Fatal("log tail is not bounded")
	}
}

func TestLegacyInstanceErrorRedactsSecretsBeforeTruncation(t *testing.T) {
	secret := "fixture-\"private\"\nsecret-value"
	encodedJSON, _ := json.Marshal(secret)
	for name, value := range map[string]string{
		"plain":  secret,
		"base64": base64.StdEncoding.EncodeToString([]byte(secret)),
		"json":   string(encodedJSON[1 : len(encodedJSON)-1]),
	} {
		for _, boundary := range []struct {
			name     string
			before   string
			after    string
			fragment string
		}{
			// Put ten characters of the secret on the retained side of each
			// cut. Multibyte padding also exercises the rune-based limit.
			{"prefix", strings.Repeat("界", 1190), strings.Repeat("x", 5000), value[:10]},
			{"tail", strings.Repeat("x", 5000), strings.Repeat("界", 2726), value[len(value)-10:]},
		} {
			t.Run(name+"/"+boundary.name, func(t *testing.T) {
				application := svcBackendApplication(func(app *service.Application) {
					app.Env = []service.EnvVar{{Key: "PASSWORD", Secret: true}}
				})
				legacy := svcFailedInstanceWithError(boundary.before + value + boundary.after)
				legacy.Env = map[string]string{"PASSWORD": secret}
				s, _ := svcWithInstance(application, legacy, &svcRecordingHost{})

				view, ok, err := s.Get(context.Background(), legacy.ID)
				if err != nil || !ok {
					t.Fatalf("get legacy instance: found=%v err=%v", ok, err)
				}
				if strings.Contains(view.Error, boundary.fragment) {
					t.Fatal("legacy error exposed a secret fragment at the truncation boundary")
				}
				if !strings.Contains(view.Error, "[redacted]") {
					t.Fatal("legacy error did not mask the secret before truncation")
				}
				if len([]rune(view.Error)) > applications.MaxInstanceErrorRunes {
					t.Fatal("legacy error exceeded the response limit")
				}
			})
		}
	}
}

// Both halves of the error bound are exercised from outside: the view of a
// stored record that is already too long, and the record a failed install
// writes when its installer reports the same long message.
func TestInstanceErrorRetainsContextBeyondLiveLogLimit(t *testing.T) {
	const secret = "fixture-private-value"
	application := svcBackendApplication(func(app *service.Application) {
		app.Install = "infra/install.sh"
		app.Env = []service.EnvVar{{Key: "PASSWORD", Secret: true}}
	})
	message := "install failed: " + secret + strings.Repeat("x", applications.InstallLogLimit*2) + " connection reset"
	legacy := svcFailedInstanceWithError(message)
	legacy.Env = map[string]string{"PASSWORD": secret}
	store := &svcFakeStore{global: []applications.Instance{legacy}}
	installer := &svcFailingInstaller{installErr: errors.New(message)}
	s := service.New(&svcSingleRegistry{application: application}, store, installer, nil, nil,
		service.WithBackendHost(&svcRecordingHost{}))
	view, _, err := s.Get(context.Background(), legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Installing again retries the failed attempt, and fails the same way.
	if _, err := s.Install(context.Background(), service.InstallRequest{
		ApplicationID: application.ID, Scope: applications.ScopeGlobal, Env: map[string]string{"PASSWORD": secret},
	}); err == nil {
		t.Fatal("the failing install reported success")
	}
	saved := store.lastPut(t)
	if saved.Status != applications.StatusError {
		t.Fatalf("saved status = %q, want %q", saved.Status, applications.StatusError)
	}
	for _, text := range []string{view.Error, saved.Error} {
		if !strings.HasPrefix(text, "install failed: [redacted]") || !strings.HasSuffix(text, " connection reset") {
			t.Fatal("error lost its masked diagnostic prefix or tail")
		}
		if len([]rune(text)) > applications.MaxInstanceErrorRunes || strings.Contains(text, secret) {
			t.Fatal("error exceeded its bound or exposed a secret")
		}
	}
}

func TestGlobalInstallStopsAtFirstFailureAndRetrySkipsCompletedProjects(t *testing.T) {
	app := svcPortlessApplication()
	app.Scopes, app.GloballyInstalledInsideContainers = []applications.Scope{applications.ScopeGlobal}, true
	installer := &svcProjectFailureInstaller{failProject: "p2"}
	store := &svcFakeStore{}
	s := service.New(&svcSingleRegistry{application: app}, store, installer,
		&svcStaticProjects{projectIDs: []string{"p1", "p2", "p3"}, container: "project"}, nil)
	req := service.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal}
	if _, err := s.Install(context.Background(), req); err == nil {
		t.Fatal("connection failure reported success")
	}
	if strings.Join(installer.projects, ",") != "p1,p2" {
		t.Fatalf("continued after failure: %v", installer.projects)
	}
	installer.failProject = ""
	if _, err := s.Install(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if strings.Join(installer.projects, ",") != "p1,p2,p2,p3" {
		t.Fatalf("retry repeated completed work: %v", installer.projects)
	}
}

type svcProjectFailureInstaller struct {
	svcRecordingInstaller
	failProject string
	projects    []string
}

func (i *svcProjectFailureInstaller) Install(_ context.Context, spec service.InstallSpec) error {
	i.projects = append(i.projects, spec.Instance.ProjectID)
	if spec.Instance.ProjectID == i.failProject {
		return errors.New("connection reset")
	}
	return nil
}
