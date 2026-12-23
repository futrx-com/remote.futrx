package tests

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

// A chat may leave during setup or application recovery. The project keeps
// the lock and finishes the same start for subsequent callers.
func TestHarnessCancellationLeavesProjectRecoveryRunning(t *testing.T) {
	for _, phase := range []string{"setup", "restore", "repair restore"} {
		t.Run(phase, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError}}
				lifecycle := &startTestLifecycle{state: project.ContainerStateRunning}
				run, cancel := context.WithCancel(t.Context())
				defer cancel()
				release := make(chan struct{})
				var setup service.ContainerSetup = setupFunc(func(ctx context.Context, _ string, _ map[string]string) error {
					if phase == "setup" {
						<-release
					}
					return ctx.Err()
				})
				if phase == "repair restore" {
					setup = verifyingSetup{func() error { return nil }}
				}
				svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle, Setup: setup}, nil, nil)
				start := svc.StartForHarness
				if phase == "repair restore" {
					start = svc.VerifySetup
				}
				restored := 0
				svc.SetContainerRestorer(func(ctx context.Context, _ string) error {
					<-release
					if err := ctx.Err(); err != nil {
						return err
					}
					restored++
					return nil
				})
				done := make(chan error, 1)
				go func() {
					_, err := start(run, "abcd")
					done <- err
				}()
				synctest.Wait()
				cancel()
				synctest.Wait()
				select {
				case err := <-done:
					if !errors.Is(err, context.Canceled) {
						t.Errorf("canceled run returned %v", err)
					}
				default:
					t.Error("canceled run still waiting for recovery")
				}
				close(release)
				synctest.Wait()
				if restored != 1 {
					t.Fatalf("successful restores = %d, want 1", restored)
				}
				if phase != "repair restore" && repo.meta.Status != project.StatusRunning {
					t.Fatalf("project left in %q: %s", repo.meta.Status, repo.meta.ErrorMsg)
				}
			})
		})
	}
}

// An abandoned start must not release its lock early or admit a second
// request that has already been canceled while queued behind it.
func TestProjectRecoverySerializesAfterHarnessLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError}}
		lifecycle := &startTestLifecycle{state: project.ContainerStateRunning}
		svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))
		release := make(chan struct{})
		svc.SetContainerRestorer(func(context.Context, string) error {
			<-release
			return nil
		})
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
		if lifecycle.launchCalls != 1 || lifecycle.state != project.ContainerStateRunning {
			t.Errorf("other operations overlapped recovery: launches=%d state=%s", lifecycle.launchCalls, lifecycle.state)
		}
		close(release)
		if err := <-stopped; err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if lifecycle.launchCalls != 1 || repo.meta.Status != project.StatusStopped {
			t.Fatalf("canceled start ran after recovery: launches=%d status=%s", lifecycle.launchCalls, repo.meta.Status)
		}
	})
}

func TestApplicationWorkEndsWithServer(t *testing.T) {
	for _, state := range []service.ContainerState{project.ContainerStateMissing, project.ContainerStateStopped} {
		t.Run(string(state), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				server, shutdown := context.WithCancel(t.Context())
				defer shutdown()
				repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project"}}
				svc := service.New(repo, service.ContainerDependencies{Lifecycle: &startTestLifecycle{state: state}}, nil, nil, service.WithLifecycleContext(server))
				work := make(chan context.Context, 1)
				svc.SetContainerRestorer(func(ctx context.Context, _ string) error {
					work <- ctx
					<-ctx.Done()
					return ctx.Err()
				})
				svc.SetContainerUpgrader(func(ctx context.Context, _ string) { work <- ctx })
				run, cancel := context.WithCancel(t.Context())
				defer cancel()
				go svc.StartForHarness(run, "abcd")
				ctx := <-work
				cancel()
				synctest.Wait()
				if ctx.Err() != nil {
					t.Error("run cancellation reached project work")
				}
				shutdown()
				if !errors.Is(ctx.Err(), context.Canceled) {
					t.Fatal("server shutdown did not reach project work")
				}
			})
		})
	}
}
