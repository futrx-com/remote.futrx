package tests

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/integration/workspace"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/container/service/profiles"
)

// workspaceSkillProvisioningRunner records every LXD call and succeeds.
type workspaceSkillProvisioningRunner struct {
	calls [][]string
}

func (*workspaceSkillProvisioningRunner) Available() bool { return true }

func (r *workspaceSkillProvisioningRunner) Run(_ context.Context, args ...string) (string, error) {
	r.calls = append(r.calls, append([]string(nil), args...))
	return "", nil
}

func (r *workspaceSkillProvisioningRunner) RunStdin(_ context.Context, _ io.Reader, args ...string) (string, error) {
	r.calls = append(r.calls, append([]string(nil), args...))
	return "", nil
}

// joined returns each recorded call with its arguments joined by spaces.
func (r *workspaceSkillProvisioningRunner) joined() []string {
	calls := make([]string, 0, len(r.calls))
	for _, call := range r.calls {
		calls = append(calls, strings.Join(call, " "))
	}
	return calls
}

// topologyScripts returns the scripts of the recorded skill topology runs.
func (r *workspaceSkillProvisioningRunner) topologyScripts(containerName string) []string {
	prefix := []string{"exec", containerName, "--", "sh", "-c"}
	var scripts []string
	for _, call := range r.calls {
		if len(call) == len(prefix)+1 && slices.Equal(call[:len(prefix)], prefix) {
			scripts = append(scripts, call[len(prefix)])
		}
	}
	return scripts
}

func TestWorkspaceSkillLinksScriptUsesConfiguredProfiles(t *testing.T) {
	configured := []service.Profile{
		{WorkspaceSkills: &service.WorkspaceSkills{WorkspaceHome: "/workspace/.alpha"}},
		{WorkspaceSkills: &service.WorkspaceSkills{WorkspaceHome: "/workspace/.beta", HomeSkillsDir: "/root/.beta/skills"}},
	}
	runner := &workspaceSkillProvisioningRunner{}
	provisioner := workspace.NewProvisioner(runner, profiles.NewCatalog(configured), corelxd.NewPublisher(runner))

	if err := provisioner.EnsureSkillLinks(context.Background(), "project-container"); err != nil {
		t.Fatal(err)
	}

	scripts := runner.topologyScripts("project-container")
	if len(scripts) == 0 {
		t.Fatalf("no workspace skills script ran; calls = %#v", runner.joined())
	}
	for _, script := range scripts {
		for _, want := range []string{
			"migrate_skills_dir '/workspace/.alpha/skills'",
			"migrate_skills_dir '/workspace/.beta/skills'",
			"link_skills_dir '/workspace/.alpha' '../.agents/skills'",
			"link_skills_dir '/workspace/.beta' '../.agents/skills'",
			"mirror_home_skills '/root/.beta/skills'",
		} {
			if !strings.Contains(script, want) {
				t.Fatalf("workspace skills script is missing %q", want)
			}
		}
	}
}

func TestWorkspaceEnsureSkillLinksPublishesEmbeddedDefaultSkill(t *testing.T) {
	runner := &workspaceSkillProvisioningRunner{}
	provisioner := workspace.NewProvisioner(
		runner,
		profiles.NewCatalog(nil),
		corelxd.NewPublisher(runner),
	)

	if err := provisioner.EnsureSkillLinks(context.Background(), "project-container"); err != nil {
		t.Fatal(err)
	}

	calls := runner.joined()
	for _, destination := range []string{
		"project-container/workspace/.agents/skills/remote-application/SKILL.md",
		"project-container/workspace/.agents/skills/remote-application/agents/openai.yaml",
		"project-container/workspace/.agents/skills/remote-application/references/capability-selection.md",
	} {
		if !slices.ContainsFunc(calls, func(call string) bool {
			return strings.Contains(call, "file push --mode=644") && strings.Contains(call, destination)
		}) {
			t.Fatalf("default skill destination %q missing from calls %#v", destination, calls)
		}
	}

	topologyCalls := 0
	for _, call := range calls {
		if strings.Contains(call, "exec project-container -- sh -c") {
			topologyCalls++
		}
	}
	if topologyCalls != 2 {
		t.Fatalf("skill topology calls = %d, want 2 around default publication; calls = %#v", topologyCalls, calls)
	}
}
