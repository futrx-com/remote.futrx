package tests

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

func TestAgentStartBypassesOnlyConfirmedSetupFailure(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError, SetupFailed: !legacy, ErrorMsg: "project setup failed: missing dependency"}}
		lifecycle := &startTestLifecycle{state: project.ContainerStateRunning}
		setup := setupFunc(func(context.Context, string, map[string]string) error {
			t.Fatal("agent launch reran broken setup")
			return nil
		})
		svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle, Setup: setup}, nil, nil)
		got, err := svc.StartForHarness(context.Background(), "abcd")
		if err != nil || !got.NeedsSetupRepair() {
			t.Fatalf("agent was blocked or error hidden: %+v %v", got, err)
		}
		lifecycle.launchErr = errors.New("mount validation failed")
		if _, err := svc.StartForHarness(context.Background(), "abcd"); !errors.Is(err, lifecycle.launchErr) {
			t.Fatalf("infrastructure failure bypassed: %v", err)
		}
	}
}

func TestAgentStartAllowsFirstSetupFailureButNotStoppedContainer(t *testing.T) {
	for _, stop := range []bool{false, true} {
		repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusRunning}}
		lifecycle := &startTestLifecycle{state: project.ContainerStateRunning}
		svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle, Setup: setupFunc(func(context.Context, string, map[string]string) error {
			if stop {
				lifecycle.state = project.ContainerStateStopped
			}
			return project.ErrSetupFailed
		})}, nil, nil)
		got, err := svc.StartForHarness(context.Background(), "abcd")
		if (err != nil) != stop || !got.SetupFailed {
			t.Fatalf("stop=%v got=%+v err=%v", stop, got, err)
		}
	}
}

type verifyingSetup struct{ verify func() error }

func (v verifyingSetup) Ensure(context.Context, string, map[string]string) error {
	panic("verification used cached Ensure")
}

func (v verifyingSetup) Verify(context.Context, string, map[string]string) error { return v.verify() }

func TestSetupRepairIsClaimedOnceAndVerifiedBeforeClearingError(t *testing.T) {
	repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError, SetupFailed: true, ErrorMsg: "broken"}}
	lifecycle := &startTestLifecycle{state: project.ContainerStateRunning}
	verified := false
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle, Setup: verifyingSetup{func() error { verified = true; return nil }}}, nil, nil)
	restored := false
	svc.SetApplicationRecovery(readyFunc(func(context.Context, string, bool) {
		if !verified {
			t.Fatal("restored before verification")
		}
		restored = true
	}))
	for i := 0; i < 2; i++ {
		claimed, err := svc.ClaimSetupRepair(context.Background(), "abcd", "cafe")
		if err != nil || claimed != (i == 0) {
			t.Fatalf("claim %d=%v,%v", i, claimed, err)
		}
	}
	got, err := svc.VerifySetup(context.Background(), "abcd")
	if err != nil || got.Status != project.StatusRunning || got.SetupFailed || !restored || got.SetupRepair.State != "succeeded" {
		t.Fatalf("verified=%+v, %v", got, err)
	}
	if lifecycle.launchCalls != 0 || lifecycle.restartCalls != 0 {
		t.Fatal("repair restarted or recreated container")
	}
}

func TestRepairDoesNotClaimBusyOrStoppedProjects(t *testing.T) {
	for _, state := range []service.ContainerState{project.ContainerStateRunning, project.ContainerStateStopped} {
		repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError, SetupFailed: true}}
		svc := service.New(repo, service.ContainerDependencies{Lifecycle: &startTestLifecycle{state: state, busy: true}}, nil, nil)
		claimed, err := svc.ClaimSetupRepair(context.Background(), "abcd", "cafe")
		if err != nil || claimed || repo.meta.SetupRepair != nil {
			t.Fatalf("claimed busy/stopped project: %v %v", claimed, err)
		}
	}
}

func TestFailedVerificationRetainsError(t *testing.T) {
	repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError, SetupFailed: true}}
	svc := service.New(repo, service.ContainerDependencies{Lifecycle: &startTestLifecycle{state: project.ContainerStateRunning}, Setup: verifyingSetup{func() error { return project.ErrSetupFailed }}}, nil, nil)
	svc.SetApplicationRecovery(readyFunc(func(context.Context, string, bool) { t.Fatal("restored despite failed verification") }))
	got, err := svc.VerifySetup(context.Background(), "abcd")
	if !errors.Is(err, project.ErrSetupFailed) || !got.NeedsSetupRepair() {
		t.Fatalf("failure hidden: %+v %v", got, err)
	}
}

func TestCanceledVerificationPreservesFailure(t *testing.T) {
	for _, phase := range []string{"before", "setup error", "setup success"} {
		t.Run(phase, func(t *testing.T) {
			original := project.Meta{ID: "abcd", ContainerName: "project", Status: project.StatusError, SetupFailed: true, ErrorMsg: "missing dependency", SetupRepair: &project.SetupRepair{ChatID: "cafe", State: "running"}}
			repo := &startTestRepository{meta: original}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			svc := service.New(repo, service.ContainerDependencies{Lifecycle: &startTestLifecycle{state: project.ContainerStateRunning}, Setup: verifyingSetup{func() error {
				if phase == "before" {
					t.Fatal("verification started after cancellation")
				}
				if phase == "setup error" || phase == "setup success" {
					cancel()
				}
				if phase == "setup error" {
					return project.ErrSetupFailed
				}
				return nil
			}}}, nil, nil)
			svc.SetApplicationRecovery(readyFunc(func(context.Context, string, bool) {
				t.Fatal("restoration started after cancellation")
			}))
			if phase == "before" {
				cancel()
			}
			if _, err := svc.VerifySetup(ctx, "abcd"); err == nil {
				t.Fatal("canceled verification succeeded")
			}
			if !reflect.DeepEqual(repo.meta, original) {
				t.Fatalf("cancellation replaced the setup failure: %+v", repo.meta)
			}
		})
	}
}

func TestStaleRepairProgressPreservesCurrentState(t *testing.T) {
	for _, tc := range []struct {
		name    string
		current project.Meta
		next    *project.SetupRepair
	}{
		{"blocked after recovery", project.Meta{Status: project.StatusRunning}, &project.SetupRepair{State: "blocked"}},
		{"blocked after claim", project.Meta{Status: project.StatusError, SetupFailed: true, SetupRepair: &project.SetupRepair{ChatID: "cafe", State: "running"}}, &project.SetupRepair{State: "blocked"}},
		{"old claim completed", project.Meta{Status: project.StatusError, SetupFailed: true, SetupRepair: &project.SetupRepair{ChatID: "beef", State: "running"}}, &project.SetupRepair{ChatID: "cafe", State: "failed"}},
		{"failure after recovery", project.Meta{Status: project.StatusRunning, SetupRepair: &project.SetupRepair{ChatID: "cafe", State: "succeeded"}}, &project.SetupRepair{ChatID: "cafe", State: "failed"}},
		{"released after recovery", project.Meta{Status: project.StatusRunning, SetupRepair: &project.SetupRepair{ChatID: "cafe", State: "succeeded"}}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &startTestRepository{meta: tc.current}
			svc := service.New(repo, service.ContainerDependencies{}, nil, nil)
			if err := svc.SetSetupRepair(context.Background(), "abcd", tc.next); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(repo.meta, tc.current) {
				t.Fatalf("stale progress replaced current state: %+v", repo.meta)
			}
		})
	}
}

func TestApplicationUpgradeChecksReadinessWithoutRunningSetup(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  project.Status
		state   service.ContainerState
		failed  bool
		message string
		ready   bool
		want    error
	}{
		{"ready", project.StatusRunning, project.ContainerStateRunning, false, "", true, nil},
		{"stopped", project.StatusStopped, project.ContainerStateStopped, false, "", false, nil},
		{"missing", project.StatusRunning, project.ContainerStateMissing, false, "", false, nil},
		{"failed", project.StatusError, project.ContainerStateRunning, true, "private output", false, project.ErrSetupFailed},
		{"legacy", project.StatusError, project.ContainerStateRunning, false, "project setup failed: private output", false, project.ErrSetupFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "project", Status: tc.status, SetupFailed: tc.failed, ErrorMsg: tc.message}}
			lifecycle := &startTestLifecycle{state: tc.state}
			svc := service.New(repo, service.ContainerDependencies{Lifecycle: lifecycle, Setup: setupFunc(func(context.Context, string, map[string]string) error {
				t.Fatal("upgrade ran workspace setup")
				return nil
			})}, nil, nil)
			ready, err := svc.ReadyForApplicationUpgrade(t.Context(), "abcd")
			if ready != tc.ready || err != tc.want || lifecycle.launchCalls != 0 || lifecycle.startCalls != 0 || lifecycle.restartCalls != 0 {
				t.Fatalf("ready = %v, err = %v, lifecycle = %+v", ready, err, lifecycle)
			}
		})
	}
}
