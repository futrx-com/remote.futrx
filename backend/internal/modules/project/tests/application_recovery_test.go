package tests

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

type readyFunc func(context.Context, string, bool)

func (f readyFunc) ProjectReady(ctx context.Context, id string, replaced bool) { f(ctx, id, replaced) }
func (readyFunc) ProjectStopping(string)                                       {}

// A canceled chat leaves setup running. Another canceled chat can withdraw
// from the queue. A real stop still waits for the project to finish setup.
func TestHarnessCancellationLeavesProjectRecoveryRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError}}
		lifecycle := &startTestLifecycle{state: project.ContainerStateRunning}
		release := make(chan struct{})
		setup := setupFunc(func(ctx context.Context, _ string, _ map[string]string) error {
			<-release
			return ctx.Err()
		})
		server, shutdown := context.WithCancel(t.Context())
		defer shutdown()
		svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle, Setup: setup}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}), service.WithLifecycleContext(server))
		var work context.Context
		svc.SetApplicationRecovery(readyFunc(func(ctx context.Context, _ string, _ bool) { work = ctx }))
		for range 2 {
			run, cancel := context.WithCancel(t.Context())
			done := make(chan error, 1)
			go func() {
				_, err := svc.StartForHarness(run, "abcd")
				done <- err
			}()
			synctest.Wait()
			cancel()
			if err := <-done; !errors.Is(err, context.Canceled) {
				t.Fatalf("run returned %v", err)
			}
		}
		stopped := make(chan error, 1)
		go func() {
			_, err := svc.Stop(t.Context(), "abcd")
			stopped <- err
		}()
		synctest.Wait()
		if lifecycle.launchCalls != 1 || lifecycle.state != project.ContainerStateRunning || work != nil {
			t.Error("another operation overlapped setup")
		}
		close(release)
		if err := <-stopped; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if lifecycle.launchCalls != 1 || repo.meta.Status != project.StatusStopped || work == nil || work.Err() != nil {
			t.Fatal("chat cancellation affected startup or the application context")
		}
		shutdown()
		if !errors.Is(work.Err(), context.Canceled) {
			t.Fatal("server shutdown did not reach the application context")
		}
	})
}

func TestVerifiedRepairHandsRecoveryToServer(t *testing.T) {
	repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError, SetupFailed: true}}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: &startTestLifecycle{state: project.ContainerStateRunning}, Setup: verifyingSetup{func() error { return nil }}}, nil, nil)
	run, cancel := context.WithCancel(t.Context())
	defer cancel()
	var work context.Context
	svc.SetApplicationRecovery(readyFunc(func(ctx context.Context, _ string, replaced bool) {
		if !replaced || repo.meta.Status != project.StatusRunning {
			t.Fatal("repair not committed before handoff")
		}
		work = ctx
		cancel()
	}))
	if _, err := svc.VerifySetup(run, "abcd"); err != nil || work == nil || work.Err() != nil {
		t.Fatalf("repair cancellation reached application recovery: %v", err)
	}
}
