package tests

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/launch"
)

type launchCallRecorder struct{ calls []string }

type launchFailingCredentials struct{ recorder *launchCallRecorder }

type launchFailingWorkspace struct{ recorder *launchCallRecorder }

func (f launchFailingCredentials) EnsureRegistered(_ context.Context, containerName string) error {
	f.recorder.calls = append(f.recorder.calls, "credentials "+containerName)
	return errors.New("credentials failed")
}

func (f launchFailingWorkspace) EnsureSkillLinks(_ context.Context, containerName string) error {
	f.recorder.calls = append(f.recorder.calls, "workspace "+containerName)
	return errors.New("workspace failed")
}

func TestLaunchProvisionKeepsBestEffortCapabilityOrder(t *testing.T) {
	recorder := &launchCallRecorder{}
	provisioner := launch.NewProvisioner(
		launchFailingCredentials{recorder: recorder},
		launchFailingWorkspace{recorder: recorder},
	)

	provisioner.Provision(context.Background(), "project-1", "My Project")

	want := []string{
		"credentials project-1",
		"workspace project-1",
	}
	if !slices.Equal(recorder.calls, want) {
		t.Fatalf("calls: got %q, want %q", recorder.calls, want)
	}
}
