package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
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

// kimiConfigAsset runs one project turn on a server whose home is home and
// returns the config.toml the run published into the container, and
// whether it published one.
func kimiConfigAsset(t *testing.T, home string) (provisioning.RuntimeAsset, *kimiFakeContainers, bool) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("KIMI_CODE_HOME", "")
	kimiInstallRecordingCLI(t)
	containers := &kimiFakeContainers{}
	p := kimiNewProvider(t, module.BuildDependencies{
		Projects:          kimiFakeProjects{project: service.Project{ID: "project", ContainerName: "kimi-project", Status: service.ProjectStatusRunning}},
		Containers:        containers.dependencies(),
		AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 4},
	})
	if err := p.Run(context.Background(), service.RunRequest{ProjectID: "project", Prompt: "hi"}, nil); err != nil {
		t.Fatal(err)
	}
	for _, asset := range containers.assets.pushed {
		if strings.HasSuffix(asset.Path, "/config.toml") {
			return asset, containers, true
		}
	}
	return provisioning.RuntimeAsset{}, containers, false
}

// Kimi needs the config.toml `kimi login` writes, where it records the
// provider and models it signed in to: without it a project run stops with
// "No model configured". While the host holds the login, a project run
// publishes the host's config.toml into the container's Kimi home, and never
// copies it back, so a project cannot change it for the host or other
// projects. Without a host login nothing is published, so a login made in
// the project's terminal keeps its own.
func TestKimiProjectRunPublishesTheHostConfig(t *testing.T) {
	signedOut := t.TempDir()
	if err := os.MkdirAll(filepath.Join(signedOut, ".kimi-code"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(signedOut, ".kimi-code", "config.toml"), []byte("# empty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, published := kimiConfigAsset(t, signedOut); published {
		t.Fatal("published config.toml without a host login")
	}

	home := t.TempDir()
	config := "default_model = \"kimi-code/kimi-for-coding\"\n[providers.\"managed:kimi-code\"]\nbase_url = \"https://api.kimi.ai/coding/v1\"\n"
	for name, content := range map[string]string{"credentials/kimi-code.json": `{"refresh_token":"r"}`, "config.toml": config} {
		file := filepath.Join(home, ".kimi-code", name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	asset, containers, published := kimiConfigAsset(t, home)
	if !published || string(asset.Content) != config || asset.Path != "/root/.kimi-code/config.toml" || asset.Mode != "600" || asset.Validate() != nil {
		t.Fatalf("published config = %+v (%v)", asset, published)
	}
	for _, spec := range append(containers.synced.seeded, containers.synced.specs...) {
		for _, file := range spec.Files {
			if strings.HasSuffix(file.ContainerPath, "config.toml") {
				t.Fatalf("config.toml is copied as a login file, and so back: %+v", spec)
			}
		}
	}
}
