package kimi

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestRunRejectsHeadlessPlanMode(t *testing.T) {
	authorizer := &runAccountAuthorizer{allowChecks: 1}
	provider := &Provider{host: testHost(), accountAuthorizer: authorizer}
	err := provider.Run(context.Background(), service.RunRequest{Prompt: "inspect", Mode: service.RunModePlan}, nil)
	if !errors.Is(err, errHeadlessPlanMode) {
		t.Fatalf("plan request returned %v", err)
	}
}

func TestArgsUsePrintMode(t *testing.T) {
	provider := &Provider{host: testHost()}
	args := provider.args(service.RunRequest{Prompt: "implement", Mode: service.RunModeDefault})
	if want := []string{"-p", "implement", "--output-format", "stream-json"}; !slices.Equal(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestArgsPreserveExactConfiguredModelAlias(t *testing.T) {
	provider := &Provider{host: testHost()}
	args := provider.args(service.RunRequest{Prompt: "inspect", Model: "moonshot/kimi-k2[1m]"})
	for index := 0; index+1 < len(args); index++ {
		if args[index] == "--model" && args[index+1] == "moonshot/kimi-k2[1m]" {
			return
		}
	}
	t.Fatalf("exact model alias missing: %#v", args)
}

func TestProjectAgentIsSelectedOnlyWhenCreatingANativeSession(t *testing.T) {
	p := &Provider{host: testHost()}
	rules := service.ProjectInstructions{Platform: "Remote defaults", Workspace: "literal ${now}"}
	asset := projectAgent(rules.Platform)
	if err := asset.Validate(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(asset.Content), "---\nname: remote-project\n") || !strings.Contains(string(asset.Content), "${base_prompt}") || !strings.HasSuffix(string(asset.Content), "${agents_md}\n") || !strings.Contains(string(asset.Content), rules.Platform) || strings.Contains(string(asset.Content), rules.Workspace) {
		t.Fatalf("agent template: %s", asset.Content)
	}
	req := service.RunRequest{ProjectID: "project", Instructions: rules}
	args := p.args(req)
	if i := slices.Index(args, "--agent-file"); i < 0 || args[i+1] != asset.Path {
		t.Fatalf("fresh args: %q", args)
	}
	req.ResumeID = "existing"
	args = p.args(req)
	if slices.Contains(args, "--agent-file") || !slices.Contains(args, "--session") {
		t.Fatalf("resume args: %q", args)
	}
}
