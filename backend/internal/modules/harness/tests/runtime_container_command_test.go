package tests

import (
	"context"
	"slices"
	"testing"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

func TestRuntimeBuildContainerCommandPreservesEnvironmentOrderAndPrecedence(t *testing.T) {
	command := harnessruntime.BuildContainerCommand(context.Background(), harnessruntime.ContainerCommandSpec{
		ContainerName:     "project-container",
		PrefixEnvironment: []string{"HOME=/root", "PROVIDER_HOME=/root/.provider"},
		Secrets: []service.ProjectSecret{
			{Key: "FIRST_SECRET", Value: "first"},
			{Key: "EXCLUDED_SECRET", Value: "excluded"},
			{Key: "RUNTIME_VALUE", Value: "attacker"},
			{Key: "invalid-name", Value: "masked"},
		},
		ExcludedSecrets:   []string{"EXCLUDED_SECRET"},
		SuffixEnvironment: []string{"EXCLUDED_SECRET="},
		RuntimeEnvironment: map[string]string{
			"RUNTIME_VALUE": "trusted",
			"ALPHA_VALUE":   "sorted-first",
			"invalid-name":  "discarded",
		},
		Binary:    "provider-cli",
		Arguments: []string{"run", "--json"},
	})

	want := []string{
		"lxc", "exec", "--cwd", "/workspace",
		"--env", "HOME=/root",
		"--env", "PROVIDER_HOME=/root/.provider",
		"--env", "FIRST_SECRET=first",
		"--env", "EXCLUDED_SECRET=",
		"--env", "ALPHA_VALUE=sorted-first",
		"--env", "RUNTIME_VALUE=trusted",
		"project-container", "--", "provider-cli", "run", "--json",
	}
	if !slices.Equal(command.Args, want) {
		t.Fatalf("container command\n got: %#v\nwant: %#v", command.Args, want)
	}
}

// The container has the placeholders of protected secrets in its environment.
// One the CLI would sign in with is removed, but not what the command sets.
func TestRuntimeBuildContainerCommandRemovesOnlyPlaceholdersItDoesNotReplace(t *testing.T) {
	command := harnessruntime.BuildContainerCommand(context.Background(), harnessruntime.ContainerCommandSpec{
		ContainerName:     "project-container",
		PrefixEnvironment: []string{"PROVIDER_HOME=/root/.provider"},
		Secrets: []service.ProjectSecret{
			{Key: "PROVIDER_HOME", Value: "placeholder", Protected: true},
			{Key: "PROVIDER_TOKEN", Value: "placeholder", Protected: true},
			{Key: "PROVIDER_KEY", Value: "placeholder", Protected: true},
			{Key: "PROVIDER_SECRET", Value: "placeholder", Protected: true},
			{Key: "PLAIN_LOGIN", Value: "readable"},
			{Key: "OTHER", Value: "placeholder", Protected: true},
		},
		ExcludedSecrets:    []string{"PROVIDER_HOME", "PROVIDER_TOKEN", "PROVIDER_KEY", "PROVIDER_SECRET", "PLAIN_LOGIN"},
		SuffixEnvironment:  []string{"PROVIDER_TOKEN=issued"},
		RuntimeEnvironment: map[string]string{"PROVIDER_KEY": "issued"},
		Binary:             "provider-cli",
		Arguments:          []string{"run"},
	})
	want := []string{
		"lxc", "exec", "--cwd", "/workspace",
		"--env", "PROVIDER_HOME=/root/.provider",
		"--env", "OTHER=placeholder",
		"--env", "PROVIDER_TOKEN=issued",
		"--env", "PROVIDER_KEY=issued",
		"project-container", "--", "env", "-u", "PROVIDER_SECRET", "provider-cli", "run",
	}
	if !slices.Equal(command.Args, want) {
		t.Fatalf("container command\n got: %#v\nwant: %#v", command.Args, want)
	}
}
