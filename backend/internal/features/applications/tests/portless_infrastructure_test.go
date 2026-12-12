package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

func svcPortlessApplication() service.Application {
	return service.Application{
		ID:      "mount-tool",
		Name:    "Mount Tool",
		Install: "infra/install.sh",
		Scopes:  []applications.Scope{applications.ScopeProject},
		Service: &service.ApplicationService{Name: "mount-tool", Command: []string{"/usr/local/bin/mount-tool"}},
	}
}

func svcPortlessService(application service.Application) (*service.Service, *svcRecordingInstaller, *svcCountingAllocator, *svcFakeStore) {
	installer := &svcRecordingInstaller{}
	allocator := &svcCountingAllocator{}
	store := &svcFakeStore{}
	s := service.New(
		&svcSingleRegistry{application: application},
		store,
		installer,
		&svcStaticProjects{container: "my-project"},
		allocator,
	)
	return s, installer, allocator, store
}

// Installing portless infrastructure reaches the project's container and runs
// its script, but claims no host port and names no proxy device.
func TestInstallPortlessInfrastructureProvisionsWithoutAPort(t *testing.T) {
	s, installer, allocator, _ := svcPortlessService(svcPortlessApplication())

	view, err := s.Install(context.Background(), service.InstallRequest{
		ApplicationID: "mount-tool",
		Scope:         applications.ScopeProject,
		ProjectID:     "proj-1",
		Env:           map[string]string{"MOUNT_TOOL_BUCKET": "s3://bucket"},
	})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if allocator.calls != 0 {
		t.Errorf("allocated %d host ports for portless infrastructure; want none", allocator.calls)
	}
	if len(installer.installed) != 1 {
		t.Fatalf("installer calls = %d, want 1", len(installer.installed))
	}
	spec := installer.installed[0]
	if spec.Instance.ContainerName != "my-project" {
		t.Errorf("container = %q, want the project's own", spec.Instance.ContainerName)
	}
	if spec.Instance.DeviceName != "" {
		t.Errorf("device = %q, want none: the application exposes nothing", spec.Instance.DeviceName)
	}
	if spec.Instance.InternalPort != 0 || spec.Instance.ExternalPort != 0 {
		t.Errorf("ports = %d/%d, want 0/0",
			spec.Instance.InternalPort, spec.Instance.ExternalPort)
	}
	if view.Status != applications.StatusRunning {
		t.Errorf("status = %q, want running", view.Status)
	}
}

// An application without a port rejects a port change rather than silently
// accepting a no-op.
func TestSetPortOnPortlessInfrastructureIsRefused(t *testing.T) {
	s, _, _, store := svcPortlessService(svcPortlessApplication())
	store.global = []applications.Instance{{
		ID: "abc123", ApplicationID: "mount-tool", Scope: applications.ScopeProject,
		ProjectID: "proj-1", Status: applications.StatusRunning,
	}}

	if _, err := s.SetPort(context.Background(), "abc123", 8080); !errors.Is(err, applications.ErrNotSupported) {
		t.Errorf("SetPort on portless infrastructure = %v, want ErrNotSupported", err)
	}
}

// Capability inference does not override the scopes declared by an application.
func TestInstallPortlessInfrastructureRespectsDeclaredScopes(t *testing.T) {
	s, _, _, _ := svcPortlessService(svcPortlessApplication())

	if _, err := s.Install(context.Background(), service.InstallRequest{
		ApplicationID: "mount-tool",
		Scope:         applications.ScopeGlobal,
	}); !errors.Is(err, applications.ErrScope) {
		t.Errorf("global install outside the declared scopes = %v, want ErrScope", err)
	}
}
