package codexharness

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

type catalogSkill struct {
	Name     string
	Path     string
	Scope    string
	Enabled  bool
	PluginID string
}

// Use the running account's catalog. Picker entries can live in nested
// directories, and a host path is not a usable path inside a project container.
func (run *appServerRun) startTurnWithSkills(raw json.RawMessage) error {
	var result struct {
		Data []struct{ Skills []catalogSkill }
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("decode skills/list: %w", err)
	}
	if len(result.Data) != 1 {
		return fmt.Errorf("expected a skill catalog for %q", run.req.Cwd)
	}
	items, err := selectedSkillItems(run.req.RequestedSkills, result.Data[0].Skills)
	if err != nil {
		return err
	}
	return run.sendTurn(items)
}

func selectedSkillItems(requested []harness.SkillRef, catalog []catalogSkill) ([]appServerUserInput, error) {
	items := make([]appServerUserInput, 0, len(requested))
	for _, ref := range requested {
		var match catalogSkill
		for _, skill := range catalog {
			if !skill.Enabled || skill.PluginID != "" || skill.Path == "" {
				continue
			}
			if ref.Source == "user" && skill.Scope != "user" {
				continue
			}
			if (ref.Source == "project" || ref.Source == "remote") && skill.Scope != "repo" {
				continue
			}
			// Remote records the directory basename as Command and the
			// frontmatter name as Name. Use the spelling from the live catalog.
			if !strings.EqualFold(filepath.Base(filepath.Dir(skill.Path)), ref.Command) && !strings.EqualFold(skill.Name, ref.Command) {
				continue
			}
			if match.Path != "" && match.Path != skill.Path {
				return nil, fmt.Errorf("skill %q matches multiple catalog entries", ref.Name)
			}
			match = skill
		}
		if match.Path == "" {
			return nil, fmt.Errorf("requested skill %q is unavailable in this harness", ref.Name)
		}
		items = append(items, appServerUserInput{Type: "skill", Name: match.Name, Path: match.Path})
	}
	return items, nil
}
