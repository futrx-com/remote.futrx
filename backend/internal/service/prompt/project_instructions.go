package prompt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/service/project"
)

func WithProjectInstructions(platform string, readWorkspace func(string) (string, error)) Option {
	return func(s *Service) {
		s.platformInstructions = platform
		s.readWorkspaceInstructions = readWorkspace
	}
}

func (s *Service) projectInstructions(ctx context.Context, id project.ID) (harness.ProjectInstructions, error) {
	rules := harness.ProjectInstructions{Platform: s.platformInstructions}
	if s.projects == nil || s.readWorkspaceInstructions == nil {
		return rules, nil
	}
	meta, err := s.projects.Get(ctx, id)
	if err != nil {
		return rules, fmt.Errorf("resolve project instructions: %w", err)
	}
	if rules.Platform != "" && project.ValidSlug(meta.Slug) {
		rules.Platform += "\nProject slug: " + meta.Slug
	}
	rules.Workspace, err = s.readWorkspaceInstructions(meta.Cwd)
	if err != nil {
		return rules, fmt.Errorf("read /workspace/AGENTS.md: %w", err)
	}
	return rules, nil
}

func boundInstructionsKey(descriptor module.Descriptor, rules harness.ProjectInstructions) string {
	if !descriptor.Features.Sessions.BindsInstructions || rules == (harness.ProjectInstructions{}) {
		return ""
	}
	sum := sha256.Sum256([]byte(rules.Text()))
	return hex.EncodeToString(sum[:])
}
