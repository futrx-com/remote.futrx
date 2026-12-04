package compaction

import (
	"context"
	"errors"
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
)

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

var errUnmeasured = errors.New("exact handoff token budget unavailable")

// Each field is tokenized separately because model tokens cannot span messages.
func (c receiverCapacity) check(occupied int64, fields ...string) error {
	if c.window <= 0 {
		return fmt.Errorf("%w: receiver did not report a context window", errUnmeasured)
	}
	if c.codec == nil {
		return fmt.Errorf("%w: no tokenizer for the selected model", errUnmeasured)
	}
	available := c.window - occupied
	for _, field := range fields {
		if field == "" {
			continue
		}
		count, err := c.codec.Count(field)
		if err != nil {
			return fmt.Errorf("%w: %v", errUnmeasured, err)
		}
		available -= int64(count)
	}
	if available < 0 {
		return harness.ErrContextLimit
	}
	return nil
}
