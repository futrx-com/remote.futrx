package codexharness

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

func TestSelectedSkillItemsUseEnabledCatalogPathInSelectedScope(t *testing.T) {
	const projectPath = "/workspace/.agents/skills/team/review/SKILL.md"
	ref := []harness.SkillRef{{Name: "Review", Command: "review", Source: "project"}}
	catalog := []catalogSkill{
		{Name: "review", Path: "/root/.codex/skills/review/SKILL.md", Scope: "user", Enabled: true},
		{Name: "review", Path: "/workspace/plugin/skills/review/SKILL.md", Scope: "repo", Enabled: true, PluginID: "external"},
		{Name: "team-review", Path: projectPath, Scope: "repo", Enabled: true},
	}
	items, err := selectedSkillItems(ref, catalog)
	want := appServerUserInput{Type: "skill", Name: "team-review", Path: projectPath}
	if err != nil || len(items) != 1 || items[0] != want {
		t.Fatalf("items = %#v, error = %v", items, err)
	}
	catalog[2].Enabled = false
	if _, err := selectedSkillItems(ref, catalog); err == nil {
		t.Fatal("expected unavailable skill error")
	}
}
