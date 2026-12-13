package tests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

func TestStartPersistsAndReturnsLaunchError(t *testing.T) {
	wantErr := errors.New("prepare workspace: dangling browser lock")
	repo := &startTestRepository{meta: project.Meta{
		ID:            project.ID("abcd"),
		Name:          "project",
		ContainerName: "project",
		Status:        project.StatusMissing,
	}}
	lifecycle := &startTestLifecycle{state: project.ContainerStateMissing, launchErr: wantErr}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))

	got, err := svc.Start(context.Background(), repo.meta.ID)
	if !errors.Is(err, wantErr) {
		t.Fatalf("Start() error = %v, want %v", err, wantErr)
	}
	if got.Status != project.StatusError || got.ErrorMsg != wantErr.Error() {
		t.Fatalf("Start() meta = %#v, want persisted launch error", got)
	}
	if repo.meta.Status != project.StatusError || repo.meta.ErrorMsg != wantErr.Error() {
		t.Fatalf("repository meta = %#v, want persisted launch error", repo.meta)
	}
}

func TestCanceledStartPreservesProjectStatus(t *testing.T) {
	meta := project.Meta{
		ID:            project.ID("abcd"),
		Name:          "project",
		ContainerName: "project",
		Status:        project.StatusRunning,
	}
	repo := &startTestRepository{meta: meta}
	started := make(chan struct{})
	release := make(chan struct{})
	lifecycle := &startTestLifecycle{
		state:         project.ContainerStateRunning,
		launchErr:     context.Canceled,
		launchStarted: started,
		releaseLaunch: release,
	}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := svc.Start(ctx, meta.ID)
		done <- err
	}()
	<-started
	cancel()
	close(release)

	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Start() error = %v, want cancellation", err)
	}
	if repo.meta.Status != meta.Status || repo.meta.ErrorMsg != "" {
		t.Fatalf("project status = %q, error = %q, want running with no error", repo.meta.Status, repo.meta.ErrorMsg)
	}
}

func TestConcurrentStartSerializesContainerEnsure(t *testing.T) {
	repo := &startTestRepository{meta: project.Meta{
		ID:            project.ID("abcd"),
		Name:          "project",
		ContainerName: "project",
		Status:        project.StatusRunning,
	}}
	lifecycle := &startTestLifecycle{state: project.ContainerStateMissing}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))

	start := make(chan struct{})
	errs := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := svc.Start(context.Background(), repo.meta.ID)
			errs <- err
		}()
	}
	close(start)
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}

	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if lifecycle.launchCalls != 2 {
		t.Fatalf("Ensure() calls = %d, want 2 serialized idempotent checks", lifecycle.launchCalls)
	}
}

func TestStartRestoresApplicationsAfterMissingContainerRecovery(t *testing.T) {
	repo := &startTestRepository{meta: project.Meta{
		ID: project.ID("abcd"), Name: "project", ContainerName: "project", Status: project.StatusMissing,
	}}
	lifecycle := &startTestLifecycle{state: project.ContainerStateMissing}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))
	calls := 0
	svc.SetContainerRestorer(func(_ context.Context, projectID string) error {
		calls++
		if projectID != "abcd" {
			t.Errorf("restored wrong project: %s", projectID)
		}
		return nil
	})
	if _, err := svc.Start(context.Background(), repo.meta.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Start(context.Background(), repo.meta.ID); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("restore calls = %d, want 1", calls)
	}
}

func TestStartDelegatesFrozenRecoveryToContainerEnsure(t *testing.T) {
	repo := &startTestRepository{meta: project.Meta{
		ID:            project.ID("abcd"),
		Name:          "project",
		ContainerName: "project",
		Status:        project.StatusRunning,
	}}
	lifecycle := &startTestLifecycle{state: project.ContainerStateFrozen}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))

	got, err := svc.Start(context.Background(), repo.meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != project.StatusRunning {
		t.Fatalf("Start() status = %q, want %q", got.Status, project.StatusRunning)
	}

	lifecycle.mu.Lock()
	defer lifecycle.mu.Unlock()
	if lifecycle.launchCalls != 1 {
		t.Fatalf("Ensure() calls = %d, want 1", lifecycle.launchCalls)
	}
	if lifecycle.restartCalls != 0 || lifecycle.startCalls != 0 {
		t.Fatalf("project svc bypassed Ensure: restart=%d start=%d", lifecycle.restartCalls, lifecycle.startCalls)
	}
	if lifecycle.state != project.ContainerStateRunning {
		t.Fatalf("container state = %q, want %q", lifecycle.state, project.ContainerStateRunning)
	}
}

func TestUpgradeSkipsBusyProjectUnlessExplicitlyIncluded(t *testing.T) {
	repo := &startTestRepository{meta: project.Meta{
		ID: project.ID("abcd"), Name: "project", ContainerName: "project", Status: project.StatusRunning,
	}}
	lifecycle := &startTestLifecycle{state: project.ContainerStateRunning, busy: true}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))

	if _, err := svc.Upgrade(context.Background(), repo.meta.ID, false); !errors.Is(err, project.ErrProjectBusy) {
		t.Fatalf("Upgrade() error = %v, want busy", err)
	}
	if lifecycle.launchCalls != 0 {
		t.Fatalf("busy project was changed: ensure calls = %d", lifecycle.launchCalls)
	}

	if _, err := svc.Upgrade(context.Background(), repo.meta.ID, true); err != nil {
		t.Fatal(err)
	}
	if lifecycle.launchCalls != 2 {
		t.Fatalf("Ensure() calls = %d, want legacy migration and fresh-container validation", lifecycle.launchCalls)
	}
	if lifecycle.state != project.ContainerStateRunning {
		t.Fatalf("state = %q, want running", lifecycle.state)
	}
}

func TestRunStateTransitionsWaitForConcurrentStart(t *testing.T) {
	tests := []struct {
		name      string
		wantCall  string
		operation func(context.Context, *service.Service, project.ID) error
	}{
		{
			name:     "stop",
			wantCall: "stop",
			operation: func(ctx context.Context, svc *service.Service, id project.ID) error {
				_, err := svc.Stop(ctx, id)
				return err
			},
		},
		{
			name:     "restart",
			wantCall: "restart",
			operation: func(ctx context.Context, svc *service.Service, id project.ID) error {
				_, err := svc.Restart(ctx, id)
				return err
			},
		},
		{
			name:     "delete",
			wantCall: "delete",
			operation: func(ctx context.Context, svc *service.Service, id project.ID) error {
				return svc.Delete(ctx, id)
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := &startTestRepository{meta: project.Meta{
				ID:            project.ID("abcd"),
				Name:          "project",
				ContainerName: "project",
				Status:        project.StatusRunning,
			}}
			launchStarted := make(chan struct{})
			releaseLaunch := make(chan struct{})
			transitionCalls := make(chan string, 1)
			lifecycle := &startTestLifecycle{
				state:           project.ContainerStateMissing,
				launchStarted:   launchStarted,
				releaseLaunch:   releaseLaunch,
				transitionCalls: transitionCalls,
			}
			svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))

			startResult := make(chan error, 1)
			go func() {
				_, err := svc.Start(context.Background(), repo.meta.ID)
				startResult <- err
			}()
			<-launchStarted

			operationStarted := make(chan struct{})
			operationResult := make(chan error, 1)
			go func() {
				close(operationStarted)
				operationResult <- test.operation(context.Background(), svc, repo.meta.ID)
			}()
			<-operationStarted
			select {
			case call := <-transitionCalls:
				close(releaseLaunch)
				<-startResult
				<-operationResult
				t.Fatalf("%s reached lifecycle before concurrent launch completed", call)
			case <-time.After(50 * time.Millisecond):
			}

			close(releaseLaunch)
			if err := <-startResult; err != nil {
				t.Fatalf("Start() error: %v", err)
			}
			if err := <-operationResult; err != nil {
				t.Fatalf("%s error: %v", test.name, err)
			}
			if call := <-transitionCalls; call != test.wantCall {
				t.Fatalf("lifecycle call = %q, want %q", call, test.wantCall)
			}
		})
	}
}

type startTestRepository struct {
	mu   sync.Mutex
	meta project.Meta
}

func (r *startTestRepository) List(context.Context) ([]project.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return []project.Meta{r.meta}, nil
}

func (r *startTestRepository) Create(_ context.Context, meta project.Meta) (project.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.meta = meta
	return meta, nil
}

func (r *startTestRepository) Get(context.Context, project.ID) (project.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.meta, nil
}

func (r *startTestRepository) GetBySlug(context.Context, string) (project.Meta, error) {
	return r.Get(context.Background(), r.meta.ID)
}

func (r *startTestRepository) Update(_ context.Context, _ project.ID, fn func(*project.Meta)) (project.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fn(&r.meta)
	return r.meta, nil
}

func (r *startTestRepository) SetStatus(_ context.Context, _ project.ID, status project.Status, errMsg string) (project.Meta, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.meta.Status = status
	r.meta.ErrorMsg = errMsg
	return r.meta, nil
}

func (r *startTestRepository) Delete(context.Context, project.ID) error { return nil }

type startTestLifecycle struct {
	mu              sync.Mutex
	state           service.ContainerState
	launchErr       error
	launchCalls     int
	startCalls      int
	restartCalls    int
	launchStarted   chan struct{}
	releaseLaunch   <-chan struct{}
	transitionCalls chan<- string
	busy            bool
	capacityErr     error
}

func (l *startTestLifecycle) Available() bool { return true }

func (l *startTestLifecycle) State(context.Context, string) (service.ContainerState, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state, nil
}

func (l *startTestLifecycle) CheckCapacity(context.Context) error { return l.capacityErr }

func (l *startTestLifecycle) Ensure(context.Context, project.Meta) error {
	l.mu.Lock()
	l.launchCalls++
	launchErr := l.launchErr
	launchStarted := l.launchStarted
	releaseLaunch := l.releaseLaunch
	l.mu.Unlock()

	if launchStarted != nil {
		close(launchStarted)
	}
	if releaseLaunch != nil {
		<-releaseLaunch
	}
	if launchErr != nil {
		return launchErr
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.state = project.ContainerStateRunning
	return nil
}

func (l *startTestLifecycle) Busy(context.Context, string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.busy, nil
}

func (l *startTestLifecycle) Start(context.Context, string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.startCalls++
	l.state = project.ContainerStateRunning
	return nil
}

func (l *startTestLifecycle) Stop(context.Context, string) error {
	l.recordTransition("stop", project.ContainerStateStopped)
	l.mu.Lock()
	l.busy = false
	l.mu.Unlock()
	return nil
}

func (l *startTestLifecycle) Restart(context.Context, string) error {
	l.recordTransition("restart", project.ContainerStateRunning)
	return nil
}

func (l *startTestLifecycle) Delete(context.Context, string) error {
	l.recordTransition("delete", project.ContainerStateMissing)
	return nil
}

func (l *startTestLifecycle) recordTransition(name string, state service.ContainerState) {
	l.mu.Lock()
	if name == "restart" {
		l.restartCalls++
	}
	l.state = state
	transitionCalls := l.transitionCalls
	l.mu.Unlock()
	if transitionCalls != nil {
		transitionCalls <- name
	}
}

func (l *startTestLifecycle) EnsureResources(context.Context, string) error { return nil }

func (l *startTestLifecycle) SetResourceLimits(context.Context, string, project.ContainerLimits) error {
	return nil
}

// Copies that went out of date while a container was down catch up when it
// starts again, without the start waiting for them. A container that was
// already up, or that was just restored in full, has nothing to catch up.
func TestStartUpgradesApplicationsOnlyAfterAStoppedContainerStarts(t *testing.T) {
	for _, tc := range []struct {
		state service.ContainerState
		want  bool
	}{
		{project.ContainerStateStopped, true},
		{project.ContainerStateRunning, false},
		{project.ContainerStateMissing, false},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			repo := &startTestRepository{meta: project.Meta{ID: project.ID("abcd"), Name: "project", ContainerName: "project", Status: project.StatusStopped}}
			svc := service.New(repo, service.ContainerDependencies{Lifecycle: &startTestLifecycle{state: tc.state}}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))
			svc.SetContainerRestorer(func(context.Context, string) error { return nil })
			upgraded := make(chan string, 2)
			svc.SetContainerUpgrader(func(_ context.Context, projectID string) { upgraded <- projectID })
			if _, err := svc.Start(coreaccess.ContextWithSystemActor(context.Background()), repo.meta.ID); err != nil {
				t.Fatal(err)
			}
			select {
			case projectID := <-upgraded:
				if !tc.want || projectID != "abcd" {
					t.Fatalf("upgraded %q, want upgrade=%v", projectID, tc.want)
				}
			case <-time.After(200 * time.Millisecond):
				if tc.want {
					t.Fatal("a started container's applications were not upgraded")
				}
			}
			if _, err := svc.Start(coreaccess.ContextWithSystemActor(context.Background()), repo.meta.ID); err != nil {
				t.Fatal(err)
			}
			select {
			case <-upgraded:
				t.Fatal("starting a running container upgraded its applications again")
			case <-time.After(50 * time.Millisecond):
			}
		})
	}
}
