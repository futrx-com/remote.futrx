package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestServiceProjectInstructions(t *testing.T) {
	for rules, want := range map[service.ProjectInstructions]string{
		{}:                       "",
		{Platform: "platform"}:   "platform",
		{Workspace: "workspace"}: "workspace",
		{Platform: "platform", Workspace: "workspace"}: "platform\n\n# /workspace/AGENTS.md\n\nworkspace",
	} {
		if got := rules.Text(); got != want {
			t.Errorf("Text() = %q, want %q", got, want)
		}
	}
}
