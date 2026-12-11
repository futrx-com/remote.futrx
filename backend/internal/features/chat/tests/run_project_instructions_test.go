package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

type rulesProject struct {
	runservice.ProjectResolver
	workspace string
}

func (p rulesProject) Get(context.Context, projectservice.ID) (projectservice.Meta, error) {
	return projectservice.Meta{Cwd: p.workspace, Slug: "my-project"}, nil
}

func TestKimiProjectRulesRefreshOldConversationsAndResumeUnchangedOnes(t *testing.T) {
	f := newHandoffFixture(t)
	provider := &switchingProvider{id: harness.ProviderKimi}
	if err := f.harnesses.Register(provider); err != nil {
		t.Fatal(err)
	}
	f.policy = testHarnessPolicy{"kimi": compiledHarness(t, harness.ProviderKimi)}
	workspace := t.TempDir()
	f.projects = rulesProject{workspace: workspace}
	_, err := f.store.Update(context.Background(), f.id, func(m *service.Meta) { m.ProjectID = "project-id" })
	if err != nil {
		t.Fatal(err)
	}
	// Start with a completed native session from before instruction delivery.
	if err := f.run(t, provider.id, "", "previous user message"); err != nil {
		t.Fatal(err)
	}
	f.options = append(f.options, runservice.WithProjectInstructions("platform", readWorkspaceInstructions))
	for i, want := range []string{"rule one", "rule one", "rule two", ""} {
		if err := os.WriteFile(filepath.Join(workspace, "AGENTS.md"), []byte(want), 0600); err != nil {
			t.Fatal(err)
		}
		if err := f.run(t, provider.id, "", "continue"); err != nil {
			t.Fatal(err)
		}
		req := provider.requests[len(provider.requests)-1]
		if req.Cwd != "/workspace" || req.Instructions.Platform != "platform\nProject slug: my-project" || req.Instructions.Workspace != want {
			t.Fatalf("turn %d instructions = %#v, cwd = %q", i, req.Instructions, req.Cwd)
		}
		if (req.ResumeID != "") != (i == 1) {
			t.Fatalf("turn %d resume = %q", i, req.ResumeID)
		}
		if i != 1 && !strings.Contains(req.Prompt, "previous user message") {
			t.Fatalf("turn %d lost prior history", i)
		}
		if want != "" && strings.Contains(req.Prompt, want) {
			t.Fatalf("turn %d sent workspace rules as user input", i)
		}
	}
}

// readWorkspaceInstructions reads the workspace's AGENTS.md, or nothing when
// there is none, as the host file system integration does.
func readWorkspaceInstructions(path string) (string, error) {
	contents, err := os.ReadFile(filepath.Join(path, "AGENTS.md"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(contents), err
}
