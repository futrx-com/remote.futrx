package tests

import (
	"context"
	"slices"
	"testing"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// A host capability probe starts from the server's environment, and the
// adapter's overrides replace inherited values of the same name.
func TestRuntimeMergeEnvironmentReplacesInheritedValues(t *testing.T) {
	host := service.HostEnvironment{Environ: func() []string {
		return []string{"HOME=/old", "PATH=/bin", "OPENAI_API_KEY=secret"}
	}}
	cmd := harnessruntime.NewCapabilityCommand(
		context.Background(),
		service.CapabilityRequest{},
		host,
		[]string{"HOME=/provider", "OPENAI_API_KEY="},
		"provider-cli",
	)

	want := []string{"PATH=/bin", "HOME=/provider", "OPENAI_API_KEY="}
	if !slices.Equal(cmd.Env, want) {
		t.Fatalf("capability command env = %v, want %v", cmd.Env, want)
	}
}
