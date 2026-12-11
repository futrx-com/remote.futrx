package tests

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// Kimi refuses --plan with --prompt, so a Plan mode run is refused before
// anything starts.
func TestKimiRunRejectsHeadlessPlanMode(t *testing.T) {
	cli := kimiInstallRecordingCLI(t)
	authorizer := &kimiRunAccountAuthorizer{allowChecks: 1}
	provider := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: authorizer})
	err := provider.Run(context.Background(), service.RunRequest{Prompt: "inspect", Mode: service.RunModePlan, Cwd: t.TempDir()}, nil)
	if !errors.Is(err, runner.ErrPlanModeUnsupported) {
		t.Fatalf("plan request returned %v", err)
	}
	if _, ran := cli.args(t, "kimi"); ran {
		t.Fatal("plan request started kimi")
	}
}

// kimiHostRunArgs runs req on the host against a recording kimi and returns
// the arguments kimi ran with.
func kimiHostRunArgs(t *testing.T, req service.RunRequest) []string {
	t.Helper()
	cli := kimiInstallRecordingCLI(t)
	provider := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 2}})
	req.Cwd = t.TempDir()
	if err := provider.Run(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	args, ran := cli.args(t, "kimi")
	if !ran {
		t.Fatal("kimi did not run")
	}
	return args
}

func TestKimiArgsUsePrintMode(t *testing.T) {
	args := kimiHostRunArgs(t, service.RunRequest{Prompt: "implement", Mode: service.RunModeDefault})
	if want := []string{"-p", "implement", "--output-format", "stream-json"}; !slices.Equal(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestKimiArgsPreserveExactConfiguredModelAlias(t *testing.T) {
	args := kimiHostRunArgs(t, service.RunRequest{Prompt: "inspect", Model: "moonshot/kimi-k2[1m]"})
	for index := 0; index+1 < len(args); index++ {
		if args[index] == "--model" && args[index+1] == "moonshot/kimi-k2[1m]" {
			return
		}
	}
	t.Fatalf("exact model alias missing: %#v", args)
}

// A project run installs Remote's project agent in the container, and a new
// native session selects it with --agent-file. A resumed session keeps the
// agent it was created with.
func TestKimiProjectAgentIsSelectedOnlyWhenCreatingANativeSession(t *testing.T) {
	cli := kimiInstallRecordingCLI(t)
	containers := &kimiFakeContainers{}
	p := kimiNewProvider(t, module.BuildDependencies{
		Projects: kimiFakeProjects{project: service.Project{
			ID:            "project",
			ContainerName: "agent-project",
			Status:        service.ProjectStatusRunning,
		}},
		Containers:        containers.dependencies(),
		AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 4},
	})
	rules := service.ProjectInstructions{Platform: "Remote defaults", Workspace: "literal ${now}"}
	req := service.RunRequest{ProjectID: "project", Instructions: rules}
	if err := p.Run(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	if len(containers.assets.pushed) != 1 {
		t.Fatalf("runtime assets = %+v, want the project agent", containers.assets.pushed)
	}
	asset := containers.assets.pushed[0]
	if err := asset.Validate(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(asset.Content), "---\nname: remote-project\n") || !strings.Contains(string(asset.Content), "${base_prompt}") || !strings.HasSuffix(string(asset.Content), "${agents_md}\n") || !strings.Contains(string(asset.Content), rules.Platform) || strings.Contains(string(asset.Content), rules.Workspace) {
		t.Fatalf("agent template: %s", asset.Content)
	}
	args, ran := cli.args(t, "lxc")
	if !ran {
		t.Fatal("the project run did not reach its container")
	}
	if i := slices.Index(args, "--agent-file"); i < 0 || i+1 >= len(args) || args[i+1] != asset.Path {
		t.Fatalf("fresh args: %q", args)
	}
	req.ResumeID = "existing"
	if err := p.Run(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	args, _ = cli.args(t, "lxc")
	if slices.Contains(args, "--agent-file") || !slices.Contains(args, "--session") {
		t.Fatalf("resume args: %q", args)
	}
}
