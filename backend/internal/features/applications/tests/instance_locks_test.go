package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// A backend's agent-turn callbacks (Start, Read, Forget) arrive while the
// host may be holding the instance's read lock for the call that made them.
// They must be admitted under that read lock, and must answer busy instead
// of waiting behind a lifecycle operation that holds the write lock.
func TestReverseCallbackReadLockDoesNotWaitBehindLifecycle(t *testing.T) {
	f := svcNewRuntimeFixture(t)
	application := service.Application{
		ID: "reminders", Name: "Reminders", Version: "1",
		Scopes:  []applications.Scope{applications.ScopeProject},
		Install: "infra/install.sh",
		Service: &service.ApplicationService{Name: "reminders", Command: []string{"/usr/local/bin/reminders"}},
		Backend: &service.ApplicationBackend{AgentTurns: true},
	}
	store := &svcFakeStore{byProject: map[string][]applications.Instance{"project": {{
		ID: "reminders", ApplicationID: "reminders", ApplicationVersion: "1",
		Scope: applications.ScopeProject, ProjectID: "project", Status: applications.StatusRunning,
	}}}}
	host := svcNewGatedCallHost()
	stop := svcNewGate()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := service.New(svcMapRegistry{"reminders": application}, store, &svcGatedInstaller{stop: stop}, nil, nil,
		service.WithBackendHost(host), service.WithAgentRuntime(ctx, f.dependencies()))
	t.Cleanup(s.Close)
	turns := s.AgentTurnsForInstance("reminders")

	// While a backend call holds the read lock, its callback re-enters.
	called := make(chan error, 1)
	go func() {
		_, err := s.CallBackend(ctx, "reminders", api.Request{Path: "run"}, svcCaller("owner@example.com", false))
		called <- err
	}()
	svcAwaitSignal(t, host.entered, "backend call to hold its read lock")
	started, err := turns.Start(svcAgentInput("job"))
	if err != nil || started.Status != "running" {
		t.Fatalf("callback during a backend call: %+v %v", started, err)
	}
	if _, err := turns.Read(api.AgentTurnQuery{RequestID: "job"}); err != nil {
		t.Fatalf("read during a backend call: %v", err)
	}
	host.release <- struct{}{}
	if err := svcAwaitError(t, called, "backend call"); err != nil {
		t.Fatalf("backend call: %v", err)
	}

	// While Stop holds the write lock, every callback answers busy at once.
	stopped := make(chan error, 1)
	go func() {
		_, err := s.Stop(ctx, "reminders")
		stopped <- err
	}()
	svcAwaitSignal(t, stop.entered, "stop to hold the instance")
	busy := make(chan error, 3)
	go func() {
		_, err := turns.Start(svcAgentInput("job-2"))
		busy <- err
		_, err = turns.Read(api.AgentTurnQuery{RequestID: "job"})
		busy <- err
		busy <- turns.Forget("job")
	}()
	for _, callback := range []string{"start", "read", "forget"} {
		select {
		case err := <-busy:
			if !errors.Is(err, api.ErrAgentBusy) {
				t.Fatalf("%s during lifecycle mutation: %v", callback, err)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s waited behind the lifecycle mutation", callback)
		}
	}
	close(stop.release)
	if err := svcAwaitError(t, stopped, "stop"); err != nil {
		t.Fatalf("stop: %v", err)
	}

	// Once the lock is free again, the callback is decided on the new state.
	if _, err := turns.Start(svcAgentInput("job-2")); !errors.Is(err, api.ErrAgentAccess) {
		t.Fatalf("callback after stop: %v", err)
	}
}
