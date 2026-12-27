package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

func TestUpgradeAllBudgetsEachWorkspaceIncludingAppRestoration(t *testing.T) {
	for _, tc := range []struct {
		name                     string
		count                    int
		firstSetup, firstRestore time.Duration
		wantUpgraded, wantFailed int
	}{
		{"fleet exceeds thirty minutes", 23, 2 * time.Minute, time.Minute, 23, 0},
		{"setup timeout leaves next workspace usable", 2, 31 * time.Minute, time.Minute, 1, 1},
		{"restoration shares the workspace budget", 2, 20 * time.Minute, 11 * time.Minute, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				repo := newUpgradeTestRepository(tc.count)
				var contexts []context.Context
				lifecycle := &upgradeTestLifecycle{ensure: func(ctx context.Context, meta project.Meta) error {
					contexts = append(contexts, ctx)
					if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) != 30*time.Minute {
						t.Fatalf("workspace %s did not receive a fresh 30-minute budget", meta.ID)
					}
					duration := 2 * time.Minute
					if meta.ID == "0000" {
						duration = tc.firstSetup
					}
					return waitForUpgrade(ctx, duration)
				}}
				projects := projectservice.New(repo, projectservice.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)
				restore := func(ctx context.Context, id string) error {
					duration := time.Minute
					if id == "0000" {
						duration = tc.firstRestore
					}
					return waitForUpgrade(ctx, duration)
				}
				upgraded, _, skipped, setupFailed, failed, err := upgradeAll(context.Background(), projects, lifecycle, false, false, newProgressWriter(""), nil, nil, restore)
				if err != nil || upgraded != tc.wantUpgraded || skipped != 0 || setupFailed != 0 || failed != tc.wantFailed {
					t.Fatalf("upgradeAll = %d upgraded, %d skipped, %d failed, %v", upgraded, skipped, failed, err)
				}
				for _, ctx := range contexts {
					if ctx.Err() == nil {
						t.Fatal("completed workspace retained an active timeout")
					}
				}
			})
		})
	}
}

func TestUpgradeAllStopsAfterParentCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	lifecycle := &upgradeTestLifecycle{ensure: func(context.Context, project.Meta) error { return nil }}
	projects := projectservice.New(newUpgradeTestRepository(3), projectservice.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)
	restore := func(context.Context, string) error { cancel(); return nil }
	upgraded, _, skipped, setupFailed, failed, err := upgradeAll(ctx, projects, lifecycle, false, false, newProgressWriter(""), nil, nil, restore)
	if !errors.Is(err, context.Canceled) || upgraded != 1 || skipped != 0 || setupFailed != 0 || failed != 0 {
		t.Fatalf("upgradeAll = %d upgraded, %d skipped, %d failed, %v", upgraded, skipped, failed, err)
	}
}

func waitForUpgrade(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

type upgradeTestLifecycle struct {
	projectservice.ContainerLifecycle
	ensure func(context.Context, project.Meta) error
	states map[string]projectservice.ContainerState
	// busy marks every container as running an agent until it is stopped.
	busy, stopped bool
}

func (l *upgradeTestLifecycle) State(ctx context.Context, name string) (projectservice.ContainerState, error) {
	if state, ok := l.states[name]; ok {
		return state, ctx.Err()
	}
	return project.ContainerStateMissing, ctx.Err()
}

func (l *upgradeTestLifecycle) Busy(context.Context, string) (bool, error) {
	return l.busy, nil
}

func (l *upgradeTestLifecycle) Stop(context.Context, string) error {
	l.busy, l.stopped = false, true
	return nil
}

func (l *upgradeTestLifecycle) Delete(_ context.Context, name string) error {
	delete(l.states, name)
	return nil
}

func (l *upgradeTestLifecycle) Ensure(ctx context.Context, meta project.Meta) error {
	if err := l.ensure(ctx, meta); err != nil {
		return err
	}
	if l.states == nil {
		l.states = make(map[string]projectservice.ContainerState)
	}
	l.states[meta.ContainerName] = project.ContainerStateRunning
	return nil
}

type upgradeTestRepository struct {
	projectservice.Repository
	metas     []project.Meta
	statusErr error
}

func newUpgradeTestRepository(count int) *upgradeTestRepository {
	repo := &upgradeTestRepository{}
	for i := range count {
		id := fmt.Sprintf("%04x", i)
		repo.metas = append(repo.metas, project.Meta{ID: project.ID(id), Slug: id, ContainerName: id})
	}
	return repo
}

func (r *upgradeTestRepository) List(context.Context) ([]project.Meta, error) {
	return r.metas, nil
}

func (r *upgradeTestRepository) Get(_ context.Context, id project.ID) (project.Meta, error) {
	for _, meta := range r.metas {
		if meta.ID == id {
			return meta, nil
		}
	}
	return project.Meta{}, project.ErrNotFound
}

func (r *upgradeTestRepository) Update(ctx context.Context, id project.ID, update func(*project.Meta)) (project.Meta, error) {
	if r.statusErr != nil {
		return project.Meta{}, r.statusErr
	}
	meta, err := r.Get(ctx, id)
	if err != nil {
		return meta, err
	}
	update(&meta)
	for i := range r.metas {
		if r.metas[i].ID == id {
			r.metas[i] = meta
		}
	}
	return meta, nil
}

func (r *upgradeTestRepository) SetStatus(ctx context.Context, id project.ID, status project.Status, message string) (project.Meta, error) {
	if r.statusErr != nil {
		return project.Meta{}, r.statusErr
	}
	meta, err := r.Get(ctx, id)
	meta.Status, meta.ErrorMsg = status, message
	for i := range r.metas {
		if r.metas[i].ID == id {
			r.metas[i] = meta
		}
	}
	return meta, err
}

type upgradeTestSetup func(context.Context, string, map[string]string) error

func (f upgradeTestSetup) Ensure(ctx context.Context, name string, env map[string]string) error {
	return f(ctx, name, env)
}

func (f upgradeTestSetup) Verify(ctx context.Context, name string, env map[string]string) error {
	return f(ctx, name, env)
}

func TestUpgradeAllSeparatesSetupRepairFromInfrastructureFailure(t *testing.T) {
	for _, tc := range []struct {
		name                                      string
		setupErr                                  error
		stopped, restoreFails, persistFails       bool
		wantUpgraded, wantSetupFailed, wantFailed int
		wantRestored                              []string
	}{
		{"project script failed", project.ErrSetupFailed, false, false, false, 2, 1, 0, []string{"0001"}},
		{"setup transport failed", errors.New("LXD connection lost"), false, false, false, 1, 0, 1, []string{"0001"}},
		{"setup context expired", context.DeadlineExceeded, false, false, false, 1, 0, 1, []string{"0001"}},
		{"script stopped container", project.ErrSetupFailed, true, false, false, 1, 0, 1, []string{"0001"}},
		{"application restoration deferred until setup repair", project.ErrSetupFailed, false, true, false, 2, 1, 0, []string{"0001"}},
		{"application restoration failed after successful setup", nil, false, true, false, 1, 0, 1, []string{"0000", "0001"}},
		{"could not save project failure", project.ErrSetupFailed, false, false, true, 0, 0, 2, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newUpgradeTestRepository(2)
			if tc.persistFails {
				repo.statusErr = errors.New("project store unavailable")
			}
			lifecycle := &upgradeTestLifecycle{ensure: func(context.Context, project.Meta) error { return nil }}
			setup := upgradeTestSetup(func(_ context.Context, name string, _ map[string]string) error {
				if name != "0000" {
					return nil
				}
				if tc.stopped {
					lifecycle.states[name] = project.ContainerStateStopped
				}
				return tc.setupErr
			})
			projects := projectservice.New(repo, projectservice.ContainerDependencies{Lifecycle: lifecycle, Setup: setup}, nil, nil)
			var restored []string
			restore := func(_ context.Context, id string) error {
				restored = append(restored, id)
				if tc.restoreFails && id == "0000" {
					return errors.New("application install failed")
				}
				return nil
			}
			path := filepath.Join(t.TempDir(), "progress.json")
			upgraded, _, skipped, setupFailed, failed, err := upgradeAll(context.Background(), projects, lifecycle, false, false, newProgressWriter(path), nil, nil, restore)
			if err != nil || skipped != 0 || upgraded != tc.wantUpgraded || setupFailed != tc.wantSetupFailed || failed != tc.wantFailed {
				t.Fatalf("upgradeAll = upgraded=%d skipped=%d setup=%d failed=%d err=%v", upgraded, skipped, setupFailed, failed, err)
			}
			if !slices.Equal(restored, tc.wantRestored) {
				t.Fatalf("restored=%v, want=%v", restored, tc.wantRestored)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var progress workspaceProgress
			if err := json.Unmarshal(data, &progress); err != nil {
				t.Fatal(err)
			}
			if progress.Completed != 2 || len(progress.SetupFailures) != tc.wantSetupFailed {
				t.Fatalf("incomplete progress: %+v", progress)
			}
			if tc.wantSetupFailed > 0 {
				if progress.SetupFailures[0] != "0000" || repo.metas[0].Status != project.StatusError || repo.metas[0].ErrorMsg == "" {
					t.Fatalf("project repair details lost: progress=%+v project=%+v", progress, repo.metas[0])
				}
			}
		})
	}
}

type repairedApplications func(context.Context, string) error

func (f repairedApplications) ProjectReady(ctx context.Context, id string, _ bool) { _ = f(ctx, id) }
func (repairedApplications) ProjectStopping(string)                                {}

func TestUpgradeDefersApplicationsUntilSetupRepairIsVerified(t *testing.T) {
	ctx := context.Background()
	repo := newUpgradeTestRepository(2)
	lifecycle := &upgradeTestLifecycle{ensure: func(context.Context, project.Meta) error { return nil }}
	repaired := false
	setup := upgradeTestSetup(func(_ context.Context, name string, _ map[string]string) error {
		if name == "0000" && !repaired {
			return project.ErrSetupFailed
		}
		return nil
	})
	projects := projectservice.New(repo, projectservice.ContainerDependencies{Lifecycle: lifecycle, Setup: setup}, nil, nil)
	var restored []string
	restore := func(_ context.Context, id string) error {
		if id == "0000" && !repaired {
			t.Fatal("restored applications before their setup dependencies were repaired")
		}
		restored = append(restored, id)
		return nil
	}
	upgraded, _, skipped, setupFailed, failed, err := upgradeAll(ctx, projects, lifecycle, false, false, newProgressWriter(""), nil, nil, restore)
	if err != nil || upgraded != 2 || skipped != 0 || setupFailed != 1 || failed != 0 || !slices.Equal(restored, []string{"0001"}) {
		t.Fatalf("upgrade result: upgraded=%d skipped=%d setup=%d failed=%d restored=%v err=%v", upgraded, skipped, setupFailed, failed, restored, err)
	}
	// The offline command owns restoration until the server takes over.
	projects.SetApplicationRecovery(repairedApplications(restore))
	repaired = true
	meta, err := projects.VerifySetup(ctx, "0000")
	if err != nil || meta.Status != project.StatusRunning || meta.SetupFailed || !slices.Equal(restored, []string{"0001", "0000"}) {
		t.Fatalf("setup recovery did not restore deferred applications: project=%+v restored=%v err=%v", meta, restored, err)
	}
}

func TestWorkspaceMigrationRunsBeforeRestorationAndPropagatesFailure(t *testing.T) {
	repo := newUpgradeTestRepository(2)
	repo.metas[0].CreatedRelease = "0.39.0"
	lifecycle := &upgradeTestLifecycle{ensure: func(context.Context, project.Meta) error { return nil }}
	projects := projectservice.New(repo, projectservice.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)
	var calls []string
	migrate := func(_ context.Context, meta project.Meta) error {
		calls = append(calls, "migrate "+string(meta.ID))
		if meta.ID == "0000" {
			if meta.CreatedRelease != "0.39.0" {
				t.Fatalf("lost project release baseline: %+v", meta)
			}
			return errors.New("script failed")
		}
		return nil
	}
	restore := func(_ context.Context, id string) error {
		calls = append(calls, "restore "+id)
		return nil
	}
	for _, dryRun := range []bool{true, false} {
		upgraded, _, _, _, failed, err := upgradeAll(context.Background(), projects, lifecycle, dryRun, false, newProgressWriter(""), nil, migrate, restore)
		if err != nil {
			t.Fatal(err)
		}
		if dryRun {
			if len(calls) != 0 || failed != 0 || upgraded != 2 {
				t.Fatalf("dry run: calls=%v failed=%d upgraded=%d", calls, failed, upgraded)
			}
		} else if failed != 1 || upgraded != 1 || !slices.Equal(calls, []string{"migrate 0000", "migrate 0001", "restore 0001"}) {
			t.Fatalf("calls=%v failed=%d upgraded=%d", calls, failed, upgraded)
		}
	}
}

func TestWorkspaceHookPassesReleaseAndProjectToCommand(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "record")
	result := filepath.Join(dir, "arguments")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nout=$1\nshift\nprintf '%s\\n' \"$@\" > \"$out\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	hook := workspaceHook([]string{path, result, "--target-version=0.40.0"})
	if err := hook(context.Background(), project.Meta{ID: "abcd", ContainerName: "project-a", CreatedRelease: "0.39.0"}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(result)
	if err != nil || string(got) != "--target-version=0.40.0\n--project-id=abcd\n--container=project-a\n--created-release=0.39.0\n" {
		t.Fatalf("arguments=%q err=%v", got, err)
	}
}

func TestUpgradeKeepsAndMigratesContainersOnTheCurrentRecipe(t *testing.T) {
	repo := newUpgradeTestRepository(4)
	repo.metas[2].Status = project.StatusError
	lifecycle := &upgradeTestLifecycle{
		ensure: func(context.Context, project.Meta) error { return nil },
		// 0000 is current, 0001 outdated, 0002 failed, and 0003 has no container.
		states: map[string]projectservice.ContainerState{
			"0000": project.ContainerStateRunning, "0001": project.ContainerStateRunning, "0002": project.ContainerStateRunning,
		},
	}
	projects := projectservice.New(repo, projectservice.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)
	current := func(_ context.Context, meta project.Meta) bool { return meta.ID != "0001" }
	var migrated, restored []string
	migrate := func(_ context.Context, meta project.Meta) error {
		migrated = append(migrated, string(meta.ID))
		return nil
	}
	restore := func(_ context.Context, id string) error {
		restored = append(restored, id)
		return nil
	}
	for _, dryRun := range []bool{true, false} {
		upgraded, kept, skipped, _, failed, err := upgradeAll(context.Background(), projects, lifecycle, dryRun, false, newProgressWriter(""), current, migrate, restore)
		if err != nil || upgraded != 3 || kept != 1 || skipped != 0 || failed != 0 {
			t.Fatalf("dry run %v: %d upgraded, %d kept, %d skipped, %d failed, %v", dryRun, upgraded, kept, skipped, failed, err)
		}
		if dryRun && len(migrated)+len(restored) != 0 {
			t.Fatalf("dry run migrated %v and restored %v", migrated, restored)
		}
	}
	if !slices.Equal(migrated, []string{"0000", "0001", "0002", "0003"}) || !slices.Equal(restored, []string{"0001", "0002", "0003"}) {
		t.Fatalf("migrated %v, restored %v", migrated, restored)
	}
}

func TestUpgradeReportsAFailedMigrationOfAKeptContainer(t *testing.T) {
	lifecycle := &upgradeTestLifecycle{states: map[string]projectservice.ContainerState{"0000": project.ContainerStateRunning}}
	projects := projectservice.New(newUpgradeTestRepository(1), projectservice.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)
	current := func(context.Context, project.Meta) bool { return true }
	migrate := func(context.Context, project.Meta) error { return errors.New("script failed") }
	_, kept, _, _, failed, err := upgradeAll(context.Background(), projects, lifecycle, false, false, newProgressWriter(""), current, migrate, nil)
	if err != nil || kept != 0 || failed != 1 {
		t.Fatalf("%d kept, %d failed, %v", kept, failed, err)
	}
}

// labelRunner answers config get with a container's fingerprint label.
type labelRunner struct {
	corelxd.Runner
	label string
	err   error
}

func (r labelRunner) Run(_ context.Context, args ...string) (string, error) {
	if !slices.Equal(args, []string{"config", "get", "project-a", "image.recipe"}) {
		return "", fmt.Errorf("unexpected command %q", args)
	}
	return r.label, r.err
}

func TestLaunchedFromComparesTheContainerLabel(t *testing.T) {
	for _, tc := range []struct {
		runner labelRunner
		want   bool
	}{
		{labelRunner{label: "abc\n"}, true},
		{labelRunner{label: "old\n"}, false},
		{labelRunner{label: "\n"}, false},
		{labelRunner{label: "abc", err: errors.New("exit 1")}, false},
	} {
		if got := launchedFrom(tc.runner, "abc")(context.Background(), project.Meta{ContainerName: "project-a"}); got != tc.want {
			t.Errorf("label %q, error %v: current = %v", tc.runner.label, tc.runner.err, got)
		}
	}
}

func TestUpgradeStopsRunningAgentsOnlyWhenBusyIsIncluded(t *testing.T) {
	for _, includeBusy := range []bool{false, true} {
		lifecycle := &upgradeTestLifecycle{
			states: map[string]projectservice.ContainerState{"0000": project.ContainerStateRunning},
			busy:   true,
			ensure: func(context.Context, project.Meta) error { return nil },
		}
		projects := projectservice.New(newUpgradeTestRepository(1), projectservice.ContainerDependencies{Lifecycle: lifecycle}, nil, nil)
		restore := func(context.Context, string) error { return nil }
		upgraded, _, skipped, _, failed, err := upgradeAll(context.Background(), projects, lifecycle, false, includeBusy, newProgressWriter(""), nil, nil, restore)
		if err != nil || failed != 0 || (upgraded == 1) != includeBusy || (skipped == 1) == includeBusy || lifecycle.stopped != includeBusy {
			t.Fatalf("includeBusy=%v: %d upgraded, %d skipped, %d failed, stopped=%v, %v", includeBusy, upgraded, skipped, failed, lifecycle.stopped, err)
		}
	}
}
