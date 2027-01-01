package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
)

// instructions are the rules every project run is given: the platform's, with
// the project's secrets, and the project's own from its workspace's AGENTS.md.
type instructions struct {
	platform      string
	readWorkspace func(string) (string, error)
	secretGuide   func(context.Context, project.ID) string
}

// forProject returns the rules for a run in the project. Without projects
// or a workspace reader, only the platform rules apply.
func (i instructions) forProject(ctx context.Context, projects ProjectResolver, id project.ID) (harnessservice.ProjectInstructions, error) {
	rules := harnessservice.ProjectInstructions{Platform: i.platform}
	if projects == nil || i.readWorkspace == nil {
		return rules, nil
	}
	meta, err := projects.Get(ctx, id)
	if err != nil {
		return rules, fmt.Errorf("resolve project instructions: %w", err)
	}
	if rules.Platform != "" && project.ValidSlug(meta.Slug) {
		rules.Platform += "\nProject slug: " + meta.Slug
	}
	if rules.Platform != "" && i.secretGuide != nil {
		if guide := i.secretGuide(ctx, id); guide != "" {
			rules.Platform += "\n\n" + guide
		}
	}
	rules.Workspace, err = i.readWorkspace(meta.Cwd)
	if err != nil {
		return rules, fmt.Errorf("read /workspace/AGENTS.md: %w", err)
	}
	return rules, nil
}

// boundInstructionsKey identifies the rules a session was started with, for
// providers whose sessions keep their first instructions. It is empty when
// the provider does not bind them or there are none.
func boundInstructionsKey(descriptor harnessmodule.Descriptor, rules harnessservice.ProjectInstructions) string {
	if !descriptor.Features.Sessions.BindsInstructions || rules == (harnessservice.ProjectInstructions{}) {
		return ""
	}
	sum := sha256.Sum256([]byte(rules.Text()))
	return hex.EncodeToString(sum[:])
}
