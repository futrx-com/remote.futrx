package tests

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

type runtimeNoOpParser struct{}

func (runtimeNoOpParser) ParseLine([]byte) ([]service.Event, error) { return nil, nil }

func TestRuntimeRunProcessReturnsCapturedStderr(t *testing.T) {
	cmd := exec.Command("sh", "-c", "echo no rollout found for thread >&2; exit 1")
	err := harnessruntime.RunProcess(context.Background(), cmd, runtimeNoOpParser{}, nil, harnessruntime.ProcessOptions{Name: "test"})
	if err == nil || !strings.Contains(harnessruntime.ErrorStderr(err), "no rollout found") {
		t.Fatalf("error = %v, stderr = %q", err, harnessruntime.ErrorStderr(err))
	}
	var processErr *harnessruntime.ProcessError
	if !errors.As(err, &processErr) {
		t.Fatalf("error type = %T, want ProcessError", err)
	}
}
