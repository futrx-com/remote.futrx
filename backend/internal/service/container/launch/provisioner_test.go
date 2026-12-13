package launch

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type callRecorder struct{ calls []string }

type failingCredentials struct{ recorder *callRecorder }

func (f failingCredentials) EnsureRegistered(_ context.Context, containerName string) error {
	f.recorder.calls = append(f.recorder.calls, "credentials "+containerName)
	return errors.New("credentials failed")
}

type failingWorkspace struct{ recorder *callRecorder }

func (f failingWorkspace) EnsureSkillLinks(_ context.Context, containerName string) error {
	f.recorder.calls = append(f.recorder.calls, "workspace "+containerName)
	return errors.New("workspace failed")
}

func TestProvisionKeepsBestEffortCapabilityOrder(t *testing.T) {
	recorder := &callRecorder{}
	provisioner := NewProvisioner(
		failingCredentials{recorder: recorder},
		failingWorkspace{recorder: recorder},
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
