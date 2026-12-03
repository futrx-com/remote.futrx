package compaction

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
)

// Only make a preflight decision when the recipient tokenizer and model window
// are known. Other recipients get the direct input and can report native overflow.
type receiverCapacity struct {
	window int64
	codec  TokenCounter
}

func (s *Service) capacity(ctx context.Context, req harness.RunRequest, cfg Config) receiverCapacity {
	var capacity receiverCapacity
	if cfg.Tokenizer != nil {
		capacity.codec = cfg.Tokenizer(req.Model)
	}
	if s.deps.Windows == nil {
		return capacity
	}
	var container string
	if req.ProjectID != "" {
		if s.deps.Projects == nil {
			return capacity
		}
		p, err := s.deps.Projects.Get(ctx, serviceproject.ID(req.ProjectID))
		if err != nil {
			return capacity
		}
		container = p.ContainerName
	}
	window, err := s.deps.Windows.ContextWindow(ctx, req.ProjectID, container, req.Provider, req.Model)
	if err == nil && window > 0 {
		capacity.window = int64(window)
	}
	return capacity
}

func (c receiverCapacity) exceeds(occupied int64, input string) bool {
	if c.window == 0 || c.codec == nil || int64(len(input)) <= c.window-occupied {
		return false
	}
	tokens, err := c.codec.Count(input)
	return err == nil && int64(tokens) > c.window-occupied
}
