package tests

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// svcColdStartupHost checks that launches receive the full backend startup
// deadline even when the request timeout is shorter.
type svcColdStartupHost struct{ *svcRecordingHost }

func (h *svcColdStartupHost) Ensure(ctx context.Context, instance api.Instance) (api.Descriptor, error) {
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) < 10*time.Minute {
		return api.Descriptor{}, context.DeadlineExceeded
	}
	return h.svcRecordingHost.Ensure(ctx, instance)
}

func TestColdBackendInstallAllowsCompilerBudget(t *testing.T) {
	app := svcBackendApplication(nil)
	s, _ := svcBackendService(app, nil, &svcColdStartupHost{&svcRecordingHost{}})
	if _, err := s.Install(context.Background(), service.InstallRequest{ApplicationID: app.ID, Scope: applications.ScopeGlobal}); err != nil {
		t.Fatalf("backend startup cut short the ten-minute compiler budget: %v", err)
	}
}

func svcBackendApplication(mutate func(*service.Application)) service.Application {
	application := service.Application{
		ID:      "demo",
		Name:    "Demo",
		Scopes:  []applications.Scope{applications.ScopeGlobal},
		Backend: &service.ApplicationBackend{},
	}
	if mutate != nil {
		mutate(&application)
	}
	return application
}

// svcBackendService builds a service with no container runtime at all, which
// is the point: a backend application installs and runs on a host with no LXD.
func svcBackendService(application service.Application, instances []applications.Instance, host service.BackendHost) (*service.Service, *svcFakeStore) {
	store := &svcFakeStore{global: instances}
	return service.New(
		&svcSingleRegistry{application: application},
		store,
		nil, nil, nil,
		service.WithBackendHost(host),
	), store
}

func svcWithInstance(application service.Application, instance applications.Instance, host service.BackendHost) (*service.Service, *svcFakeStore) {
	return svcBackendService(application, []applications.Instance{instance}, host)
}

func svcRunningInstance() applications.Instance {
	return applications.Instance{ID: "abc123", ApplicationID: "demo", Scope: applications.ScopeGlobal, Status: applications.StatusRunning}
}

func svcAnyCaller() coreaccess.Caller {
	return coreaccess.Caller{Email: "user@example.com"}
}

func TestBackendInstanceCarriesManifestMetadata(t *testing.T) {
	application := svcBackendApplication(func(application *service.Application) {
		application.Name = "Manifest Name"
		application.Version = "3.2.1"
		application.Service = &service.ApplicationService{Name: "manifest", Command: []string{"/usr/local/bin/manifest"}}
		application.Publishers = []api.PublisherDeclaration{{
			Name: "greetings",
			Events: []api.EventDeclaration{{
				Name: "sent", Version: 1,
			}},
		}}
		application.Subscriptions = []api.Subscription{{
			Publisher: "remote.applications", Events: []string{"started"},
		}}
		application.Backend = &service.ApplicationBackend{AgentTurns: true}
	})
	running := svcRunningInstance()
	running.ContainerName, running.InternalPort, running.ExternalPort = "futrx-app-abc123", 80, 8080
	running.Env = map[string]string{"KEY": "value"}
	host := &svcRecordingHost{}
	s, _ := svcWithInstance(application, running, host)
	if _, err := s.CallBackend(context.Background(), running.ID, api.Request{Path: "health"}, svcAnyCaller()); err != nil {
		t.Fatalf("call: %v", err)
	}
	if len(host.instances) != 1 {
		t.Fatalf("host saw %d instances", len(host.instances))
	}
	instance := host.instances[0]
	if instance.ApplicationName != "Manifest Name" {
		t.Fatalf("application name = %q, want Manifest Name", instance.ApplicationName)
	}
	if instance.ApplicationVersion != "3.2.1" {
		t.Fatalf("application version = %q, want 3.2.1", instance.ApplicationVersion)
	}
	if instance.Service != "manifest" {
		t.Fatalf("service = %q, want manifest", instance.Service)
	}
	if len(instance.Publishers) != 1 || instance.Publishers[0].Name != "greetings" {
		t.Fatalf("publishers = %+v", instance.Publishers)
	}
	if len(instance.Subscriptions) != 1 || instance.Subscriptions[0].Publisher != "remote.applications" {
		t.Fatalf("subscriptions = %+v", instance.Subscriptions)
	}
	if !instance.AgentTurns || instance.Scope != applications.ScopeGlobal || instance.ContainerName != "futrx-app-abc123" ||
		instance.InternalPort != 80 || instance.ExternalPort != 8080 || instance.Env["KEY"] != "value" {
		t.Fatalf("instance details = %+v", instance)
	}
}

func TestCurrentManifestControlsReportedEnvironment(t *testing.T) {
	application := svcBackendApplication(func(application *service.Application) {
		application.Env = []service.EnvVar{
			{Key: "VISIBLE"},
			{Key: "SECRET", Secret: true},
		}
		application.Connection = service.Connection{UserEnv: "VISIBLE", PasswordEnv: "SECRET"}
	})
	instance := svcRunningInstance()
	instance.Env = map[string]string{
		"VISIBLE": "current-user",
		"SECRET":  "current-secret",
		"REMOVED": "stale-value",
	}
	s, _ := svcWithInstance(application, instance, &svcRecordingHost{})

	view, ok, err := s.Get(context.Background(), instance.ID)
	if err != nil || !ok {
		t.Fatalf("get: ok=%v err=%v", ok, err)
	}
	if len(view.EnvPublic) != 1 || view.EnvPublic["VISIBLE"] != "current-user" {
		t.Fatalf("public env = %v, want only VISIBLE", view.EnvPublic)
	}

	credentials, err := s.Credentials(context.Background(), instance.ID)
	if err != nil {
		t.Fatal(err)
	}
	if credentials.Username != "current-user" || credentials.Password != "current-secret" {
		t.Fatalf("connection mapping = %+v", credentials)
	}
	if len(credentials.Env) != 2 || credentials.Env["REMOVED"] != "" {
		t.Fatalf("credential env = %v, want only currently declared inputs", credentials.Env)
	}
}

// The caller a backend sees is the one the transport resolved, never the one a
// request claimed. A backend authorizes against it, so it has to be unforgeable.
func TestCallBackendStampsTheResolvedCaller(t *testing.T) {
	host := &svcRecordingHost{response: api.Response{Body: []byte("ok")}}
	s, _ := svcWithInstance(svcBackendApplication(nil), svcRunningInstance(), host)

	response, err := s.CallBackend(
		context.Background(),
		"abc123",
		api.Request{
			Method: "GET",
			Path:   "health",
			Caller: api.Caller{Email: "attacker@example.com", IsAdmin: true},
			Agent:  &api.AgentContext{ChatID: "forged", Background: true},
		},
		coreaccess.Caller{Email: "user@example.com", IsAdmin: false},
	)
	if err != nil {
		t.Fatalf("call: %v", err)
	}
	if len(host.requests) != 1 {
		t.Fatalf("host saw %d requests", len(host.requests))
	}
	if got := host.requests[0].Caller; got.Email != "user@example.com" || got.IsAdmin {
		t.Errorf("caller = %+v, want the resolved one", got)
	}
	if host.requests[0].Agent != nil {
		t.Errorf("a browser request carried agent context: %+v", host.requests[0].Agent)
	}
	// A backend that answers without a status means 200; forwarding a zero
	// would produce an invalid HTTP response.
	if response.Status != 200 {
		t.Errorf("status = %d, want 200 by default", response.Status)
	}
	if !host.deadline {
		t.Error("the host was called without a deadline")
	}
}

func TestCallBackendRefusals(t *testing.T) {
	for _, tc := range []struct {
		name        string
		application service.Application
		instance    applications.Instance
		caller      coreaccess.Caller
		host        service.BackendHost
		want        error
	}{
		{
			name:        "no backend host configured",
			application: svcBackendApplication(nil),
			instance:    svcRunningInstance(),
			caller:      svcAnyCaller(),
			host:        nil,
			want:        applications.ErrUnavailable,
		},
		{
			name:        "the application ships no backend",
			application: svcBackendApplication(func(i *service.Application) { i.Backend = nil }),
			instance:    svcRunningInstance(),
			caller:      svcAnyCaller(),
			host:        &svcRecordingHost{},
			want:        applications.ErrNoBackend,
		},
		{
			name:        "the app is stopped",
			application: svcBackendApplication(nil),
			instance: applications.Instance{
				ID: "abc123", ApplicationID: "demo", Scope: applications.ScopeGlobal, Status: applications.StatusStopped,
			},
			caller: svcAnyCaller(),
			host:   &svcRecordingHost{},
			want:   applications.ErrNotRunning,
		},
		{
			name: "an admin-only backend and an ordinary caller",
			application: svcBackendApplication(func(i *service.Application) {
				i.Backend = &service.ApplicationBackend{Access: applications.BackendAccessAdmin}
			}),
			instance: svcRunningInstance(),
			caller:   svcAnyCaller(),
			host:     &svcRecordingHost{},
			want:     applications.ErrBackendAccess,
		},
		{
			name:        "an unknown instance",
			application: svcBackendApplication(nil),
			instance:    applications.Instance{ID: "other", ApplicationID: "demo", Status: applications.StatusRunning},
			caller:      svcAnyCaller(),
			host:        &svcRecordingHost{},
			want:        applications.ErrNotFound,
		},
		{
			name:        "an instance whose application left the catalog",
			application: svcBackendApplication(nil),
			instance:    applications.Instance{ID: "abc123", ApplicationID: "gone", Status: applications.StatusRunning},
			caller:      svcAnyCaller(),
			host:        &svcRecordingHost{},
			want:        applications.ErrUnknownApplication,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := svcWithInstance(tc.application, tc.instance, tc.host)
			_, err := s.CallBackend(
				context.Background(), "abc123", api.Request{Path: "health"}, tc.caller)
			if !errors.Is(err, tc.want) {
				t.Errorf("call error = %v, want %v", err, tc.want)
			}
			_, err = s.DescribeBackend(context.Background(), "abc123", tc.caller)
			if !errors.Is(err, tc.want) {
				t.Errorf("describe error = %v, want %v", err, tc.want)
			}
		})
	}
}

// An admin-only backend still answers an administrator: the access level is a
// gate, not a ban.
func TestCallBackendAllowsAnAdministratorThroughAnAdminGate(t *testing.T) {
	host := &svcRecordingHost{}
	application := svcBackendApplication(func(i *service.Application) {
		i.Backend = &service.ApplicationBackend{Access: applications.BackendAccessAdmin}
	})
	s, _ := svcWithInstance(application, svcRunningInstance(), host)

	if _, err := s.CallBackend(
		context.Background(),
		"abc123",
		api.Request{Path: "health"},
		coreaccess.Caller{Email: "admin@example.com", IsAdmin: true},
	); err != nil {
		t.Fatalf("call: %v", err)
	}
	if len(host.requests) != 1 {
		t.Errorf("the admin was not let through")
	}
}

func TestDescribeBackendReportsTheImagePolicy(t *testing.T) {
	host := &svcRecordingHost{}
	application := svcBackendApplication(func(i *service.Application) { i.Backend = &service.ApplicationBackend{TimeoutMS: 2500} })
	s, _ := svcWithInstance(application, svcRunningInstance(), host)

	described, err := s.DescribeBackend(context.Background(), "abc123", svcAnyCaller())
	if err != nil {
		t.Fatalf("describe: %v", err)
	}
	if described.InstanceID != "abc123" || described.ApplicationID != "demo" {
		t.Errorf("identity = %+v", described)
	}
	if described.TimeoutMS != 2500 || described.Access != applications.BackendAccessRegistered {
		t.Errorf("policy = %+v, want the application's timeout and the default access", described)
	}
	if described.Descriptor.APIVersion != api.APIVersion {
		t.Errorf("descriptor = %+v", described.Descriptor)
	}
}

func TestBackendHostFailuresReachTheCaller(t *testing.T) {
	host := &svcRecordingHost{ensureErr: svcErr, callErr: svcErr}
	s, _ := svcWithInstance(svcBackendApplication(nil), svcRunningInstance(), host)
	if _, err := s.DescribeBackend(context.Background(), "abc123", svcAnyCaller()); !errors.Is(err, svcErr) {
		t.Fatalf("describe = %v, want the host failure", err)
	}
	if _, err := s.CallBackend(context.Background(), "abc123", api.Request{}, svcAnyCaller()); !errors.Is(err, svcErr) {
		t.Fatalf("call = %v, want the host failure", err)
	}
	host.response = api.Response{Status: 418}
	host.callErr = nil
	response, err := s.CallBackend(context.Background(), "abc123", api.Request{}, svcAnyCaller())
	if err != nil || response.Status != 418 {
		t.Fatalf("an explicit status was rewritten: %+v %v", response, err)
	}
}

// A backend's process follows its instance's status: installing or starting
// runs it, stopping ends it, and only uninstalling discards its data.
func TestLifecycleMovesTheBackendProcess(t *testing.T) {
	host := &svcRecordingHost{}
	s, _ := svcBackendService(svcBackendApplication(nil), nil, host)
	ctx := context.Background()

	installed, err := s.Install(ctx, service.InstallRequest{ApplicationID: "demo", Scope: applications.ScopeGlobal})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	id := installed.ID
	if installed.Status != applications.StatusRunning {
		t.Errorf("status = %q, want running", installed.Status)
	}
	if len(host.ensured) != 1 || host.ensured[0] != id {
		t.Errorf("install did not start the backend: %v", host.ensured)
	}

	if _, err := s.Stop(ctx, id); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if len(host.stopped) != 1 || host.stopped[0] != id {
		t.Errorf("stopped = %v", host.stopped)
	}
	if len(host.removed) != 0 {
		t.Error("stop discarded the backend's data; only uninstall may")
	}

	if _, err := s.Start(ctx, id); err != nil {
		t.Fatalf("start: %v", err)
	}
	if len(host.ensured) != 2 {
		t.Errorf("start did not run the backend again: %v", host.ensured)
	}

	if err := s.Uninstall(ctx, id); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if len(host.removed) != 1 || host.removed[0] != id {
		t.Errorf("removed = %v", host.removed)
	}
}

func TestFailedAttemptCannotBeStartedOrStopped(t *testing.T) {
	host := &svcRecordingHost{}
	failed := svcRunningInstance()
	failed.Status = applications.StatusError
	failed.Error = "install failed"
	s, store := svcWithInstance(svcBackendApplication(nil), failed, host)

	for _, action := range []struct {
		name string
		run  func() (service.View, error)
	}{
		{name: "start", run: func() (service.View, error) { return s.Start(context.Background(), failed.ID) }},
		{name: "stop", run: func() (service.View, error) { return s.Stop(context.Background(), failed.ID) }},
	} {
		t.Run(action.name, func(t *testing.T) {
			if _, err := action.run(); !errors.Is(err, applications.ErrInvalidState) {
				t.Fatalf("error = %v, want ErrInvalidState", err)
			}
		})
	}
	if len(host.ensured) != 0 || len(host.stopped) != 0 {
		t.Fatalf("failed attempt reached backend host: ensured=%v stopped=%v", host.ensured, host.stopped)
	}
	if len(store.puts) != 0 {
		t.Fatalf("failed attempt was rewritten: %+v", store.puts)
	}
}

// A backend that will not start is an install failure the user can see, not a
// silently half-installed app.
func TestInstallRecordsAFailingBackend(t *testing.T) {
	host := &svcRecordingHost{ensureErr: errors.New("compile backend: syntax error")}
	s, store := svcBackendService(svcBackendApplication(nil), nil, host)

	if _, err := s.Install(
		context.Background(), service.InstallRequest{ApplicationID: "demo", Scope: applications.ScopeGlobal},
	); err == nil {
		t.Fatal("a backend that failed to start reported a successful install")
	}
	last := store.lastPut(t)
	if last.Status != applications.StatusError || last.Error == "" {
		t.Errorf("stored instance = %+v, want an error status carrying the reason", last)
	}
}

func TestStoredAndReportedInstanceErrorsAreBounded(t *testing.T) {
	host := &svcRecordingHost{ensureErr: errors.New("prefix " + strings.Repeat("x", 9000) + " tail")}
	s, store := svcBackendService(svcBackendApplication(nil), nil, host)

	if _, err := s.Install(
		context.Background(), service.InstallRequest{ApplicationID: "demo", Scope: applications.ScopeGlobal},
	); err == nil {
		t.Fatal("install succeeded despite the backend failure")
	}
	stored := store.lastPut(t)
	if got := len([]rune(stored.Error)); got > applications.MaxInstanceErrorRunes {
		t.Fatalf("stored error has %d runes, want at most %d", got, applications.MaxInstanceErrorRunes)
	}
	if !strings.Contains(stored.Error, "prefix ") || !strings.HasSuffix(stored.Error, " tail") {
		t.Fatalf("bounded error lost its context: %q", stored.Error)
	}
	if !strings.Contains(stored.Error, "characters omitted") {
		t.Fatalf("bounded error does not say it was cut: %q", stored.Error)
	}

	// The read-side bound also protects records written by older releases.
	legacy := svcFailedInstanceWithError(strings.Repeat("legacy", 2000))
	reader, _ := svcWithInstance(svcBackendApplication(nil), legacy, &svcRecordingHost{})
	view, ok, err := reader.Get(context.Background(), legacy.ID)
	if err != nil || !ok {
		t.Fatalf("get legacy: %v %v", ok, err)
	}
	if got := len([]rune(view.Error)); got > applications.MaxInstanceErrorRunes {
		t.Fatalf("reported error has %d runes, want at most %d", got, applications.MaxInstanceErrorRunes)
	}
	views, err := reader.ListGlobal(context.Background())
	if err != nil || len(views) != 1 || len([]rune(views[0].Error)) > applications.MaxInstanceErrorRunes {
		t.Fatalf("listed legacy error is unbounded: %v", err)
	}
}

func svcFailedInstanceWithError(message string) applications.Instance {
	instance := svcRunningInstance()
	instance.Status = applications.StatusError
	instance.Error = message
	return instance
}

// A failed install leaves a record so its error and whatever it left in a
// container stay readable — but that record is an attempt, not an
// installation. Installing again has to retry it rather than refuse, or the
// only way out of a failed install is to uninstall something the user was
// never told they had.
func TestInstallingOverAFailedAttemptRetriesIt(t *testing.T) {
	host := &svcRecordingHost{ensureErr: errors.New("compile backend: syntax error")}
	s, store := svcBackendService(svcBackendApplication(nil), nil, host)
	ctx := context.Background()
	request := service.InstallRequest{ApplicationID: "demo", Scope: applications.ScopeGlobal}

	if _, err := s.Install(ctx, request); err == nil {
		t.Fatal("the first install was expected to fail")
	}
	failed := store.lastPut(t)
	if failed.Status != applications.StatusError {
		t.Fatalf("first attempt = %q, want error", failed.Status)
	}

	host.ensureErr = nil
	retried, err := s.Install(ctx, request)
	if err != nil {
		t.Fatalf("retry: %v", err)
	}
	if retried.Status != applications.StatusRunning {
		t.Errorf("retry status = %q, want running", retried.Status)
	}
	// The failed attempt is torn down, not left beside the working one: one
	// instance per application per scope is the invariant the rest of the system
	// reads.
	if len(host.removed) != 1 || host.removed[0] != failed.ID {
		t.Errorf("removed = %v, want the failed attempt %s", host.removed, failed.ID)
	}
	if !slices.Contains(store.deleted, failed.ID) {
		t.Errorf("deleted = %v, want the failed attempt %s", store.deleted, failed.ID)
	}
	instances, _ := store.ListGlobal(ctx)
	if len(instances) != 1 || instances[0].ID != retried.ID {
		t.Errorf("store holds %+v, want only the retried instance", instances)
	}
}

// Installing over a *working* instance is still refused: the retry path must
// not become a way to silently destroy a running app.
func TestInstallingOverAWorkingInstanceIsStillRefused(t *testing.T) {
	host := &svcRecordingHost{}
	s, _ := svcWithInstance(svcBackendApplication(nil), svcRunningInstance(), host)

	_, err := s.Install(
		context.Background(), service.InstallRequest{ApplicationID: "demo", Scope: applications.ScopeGlobal})
	if !errors.Is(err, applications.ErrAlreadyInstalled) {
		t.Fatalf("error = %v, want ErrAlreadyInstalled", err)
	}
	if len(host.removed) != 0 {
		t.Errorf("a running instance was torn down: %v", host.removed)
	}
}

func TestRestoreBackendStartsRunningInstanceAndRefusesStoppedInstance(t *testing.T) {
	host := &svcRecordingHost{}
	instance := svcRunningInstance()
	s, _ := svcWithInstance(svcBackendApplication(nil), instance, host)
	if err := s.RestoreBackend(context.Background(), instance.ID); err != nil {
		t.Fatal(err)
	}
	if len(host.ensured) != 1 {
		t.Fatalf("restore ensure calls=%d", len(host.ensured))
	}
	instance.Status = applications.StatusStopped
	stopped, _ := svcWithInstance(svcBackendApplication(nil), instance, &svcRecordingHost{})
	if err := stopped.RestoreBackend(context.Background(), instance.ID); !errors.Is(err, applications.ErrNotRunning) {
		t.Fatalf("stopped restore=%v", err)
	}
	if err := stopped.RestoreBackend(context.Background(), "missing"); !errors.Is(err, applications.ErrNotFound) {
		t.Fatalf("missing restore=%v", err)
	}
	failing, _ := svcWithInstance(svcBackendApplication(nil), svcRunningInstance(), &svcRecordingHost{ensureErr: svcErr})
	if err := failing.RestoreBackend(context.Background(), "abc123"); !errors.Is(err, svcErr) {
		t.Fatalf("failing restore=%v", err)
	}
}
