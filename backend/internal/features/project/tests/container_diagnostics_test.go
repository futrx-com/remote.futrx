package tests

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

type diagnostics struct {
	inspected, repaired, scanned string
	addresses                    []string
	inspectErr, repairErr        error
	listErr                      error
}

func (d *diagnostics) Inspect(_ context.Context, name string) (service.ContainerInspect, error) {
	d.inspected = name
	return service.ContainerInspect{Name: name, Network: []service.NetworkInterface{{Addresses: d.addresses}}}, d.inspectErr
}

func (d *diagnostics) Repair(_ context.Context, name string) error {
	d.repaired = name
	return d.repairErr
}

func (d *diagnostics) List(_ context.Context, name string) ([]service.ContainerApp, error) {
	d.scanned = name
	if d.listErr != nil {
		return nil, d.listErr
	}
	return []service.ContainerApp{{Port: 3000}}, nil
}

func TestContainerDiagnosticsUseProjectContainerAndLimits(t *testing.T) {
	ctx := context.Background()
	meta := project.Meta{ID: "abcd", ContainerName: "container"}
	repo := &startTestRepository{meta: meta}
	d := &diagnostics{addresses: []string{"::1", "10.0.0.1"}}
	svc := service.New(repo, service.ContainerDependencies{Inspector: d, Network: d, Listeners: d}, nil, nil, service.WithAuthorizer(allowAllAuthorizer{}))
	limits := project.ContainerLimits{CPU: "2"}
	snapshot, err := svc.SetContainerLimits(ctx, meta.ID, limits)
	if err != nil || snapshot.LimitOverrides == nil || *snapshot.LimitOverrides != limits || snapshot.Name != meta.ContainerName {
		t.Fatalf("set limits returned %+v, %v", snapshot, err)
	}
	snapshot, err = svc.RepairNetwork(ctx, meta.ID)
	if err != nil || d.repaired != meta.ContainerName || d.inspected != meta.ContainerName || snapshot.LimitOverrides == nil || *snapshot.LimitOverrides != limits || len(snapshot.Network) != 1 || !slices.Equal(snapshot.Network[0].Addresses, d.addresses) {
		t.Fatalf("repair returned %+v, %v, calls %+v", snapshot, err, d)
	}
	snapshot, err = svc.InspectContainer(ctx, meta.ID)
	if err != nil || snapshot.Name != meta.ContainerName || snapshot.LimitOverrides == nil || *snapshot.LimitOverrides != limits {
		t.Fatalf("inspect returned %+v, %v", snapshot, err)
	}
	apps, err := svc.ListContainerApps(ctx, meta.ID)
	if err != nil || len(apps) != 1 || apps[0].Port != 3000 || d.scanned != meta.ContainerName {
		t.Fatalf("apps in %q = %+v, %v", d.scanned, apps, err)
	}

	d.inspectErr = errors.New("inspector unavailable")
	limits.CPU = "4"
	snapshot, err = svc.SetContainerLimits(ctx, meta.ID, limits)
	if err != nil || snapshot.LimitOverrides == nil || *snapshot.LimitOverrides != limits || repo.meta.ResourceLimits == nil || *repo.meta.ResourceLimits != limits {
		t.Fatalf("committed limits lost after failed inspection: %+v, %+v, %v", snapshot, repo.meta, err)
	}
	if _, err := svc.InspectContainer(ctx, meta.ID); !errors.Is(err, d.inspectErr) {
		t.Fatalf("explicit inspection returned %v", err)
	}
	d.repairErr = errors.New("network unavailable")
	d.inspected = ""
	if _, err := svc.RepairNetwork(ctx, meta.ID); !errors.Is(err, d.repairErr) || d.inspected != "" {
		t.Fatalf("repair error = %v, inspected %q", err, d.inspected)
	}
}

func TestListContainerAppsReportsNoListenersWhileTheContainerIsDown(t *testing.T) {
	scanErr := errors.New("ss in container: Instance is not running")
	for _, tc := range []struct {
		state   service.ContainerState
		wantErr error
	}{
		{project.ContainerStateStopped, nil},
		{project.ContainerStateMissing, nil},
		{project.ContainerStateRunning, scanErr},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			meta := project.Meta{ID: "abcd", ContainerName: "container"}
			d := &diagnostics{listErr: scanErr}
			svc := service.New(
				&startTestRepository{meta: meta},
				service.ContainerDependencies{Lifecycle: &startTestLifecycle{state: tc.state}, Listeners: d},
				nil, nil,
				service.WithAuthorizer(allowAllAuthorizer{}),
			)
			apps, err := svc.ListContainerApps(context.Background(), meta.ID)
			if len(apps) != 0 || !errors.Is(err, tc.wantErr) || d.scanned != meta.ContainerName {
				t.Fatalf("apps = %+v, %v; want none and %v", apps, err, tc.wantErr)
			}
		})
	}
}

func TestReconcileRecordsObservedContainerState(t *testing.T) {
	for _, tc := range []struct {
		state service.ContainerState
		want  project.Status
	}{
		{project.ContainerStateStopped, project.StatusStopped},
		{project.ContainerStateMissing, project.StatusMissing},
		{project.ContainerStateFrozen, project.StatusUnknown},
	} {
		t.Run(string(tc.state), func(t *testing.T) {
			limits := &project.ContainerLimits{CPU: "2"}
			repo := &startTestRepository{meta: project.Meta{ID: "abcd", ContainerName: "container", Status: project.StatusRunning, ResourceLimits: limits}}
			svc := service.New(repo, service.ContainerDependencies{Lifecycle: &startTestLifecycle{state: tc.state}}, nil, nil)
			if err := svc.Reconcile(context.Background()); err != nil || repo.meta.Status != tc.want || repo.meta.ResourceLimits != limits {
				t.Fatalf("reconcile returned %+v, %v", repo.meta, err)
			}
		})
	}
}
