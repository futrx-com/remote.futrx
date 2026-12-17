package tests

import (
	"bytes"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

func TestProvisioningDefaultSkillsIncludesRemoteApplicationPackage(t *testing.T) {
	skills := provisioning.DefaultSkills()
	var skill *provisioning.DefaultSkill
	for index := range skills {
		if skills[index].Command == "remote-application" {
			skill = &skills[index]
			break
		}
	}
	if skill == nil {
		t.Fatalf("remote-application missing from default skills: %#v", skills)
	}

	wantPaths := []string{
		"SKILL.md",
		"agents/openai.yaml",
		"references/capability-selection.md",
		"references/qa.md",
	}
	if len(skill.Assets) != len(wantPaths) {
		t.Fatalf("default skill assets = %#v, want %q", skill.Assets, wantPaths)
	}
	for index, want := range wantPaths {
		if got := skill.Assets[index].Path; got != want {
			t.Fatalf("default skill asset %d = %q, want %q", index, got, want)
		}
	}
	if !bytes.Contains(skill.Assets[0].Content, []byte("name: remote-application")) {
		t.Fatal("remote application SKILL.md is missing its metadata")
	}
}

func TestProvisioningDefaultSkillsReturnsIsolatedContent(t *testing.T) {
	first := provisioning.DefaultSkills()
	if len(first) == 0 || len(first[0].Assets) == 0 || len(first[0].Assets[0].Content) == 0 {
		t.Fatal("default skill fixture is empty")
	}
	wantCommand := first[0].Command
	wantFirstByte := first[0].Assets[0].Content[0]
	first[0].Command = "changed"
	first[0].Assets[0].Content[0] = 'x'

	second := provisioning.DefaultSkills()
	if second[0].Command != wantCommand {
		t.Fatalf("mutated command escaped copy: %q", second[0].Command)
	}
	if second[0].Assets[0].Content[0] != wantFirstByte {
		t.Fatal("mutated asset content escaped copy")
	}
}
