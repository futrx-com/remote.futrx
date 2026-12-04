package harness

import "testing"

func TestProjectInstructions(t *testing.T) {
	for rules, want := range map[ProjectInstructions]string{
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
