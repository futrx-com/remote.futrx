package prompt

import (
	"context"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
	"github.com/tiktoken-go/tokenizer"
)

type contextWindows interface {
	ContextWindow(context.Context, string, string, harness.ProviderID, string) (int, error)
}

func WithContextWindows(w contextWindows) Option { return func(s *Service) { s.contextWindows = w } }

// Only make a preflight decision when the recipient tokenizer and model window
// are known. Other recipients get the direct input and can report native overflow.
func (s *Service) exceedsReceiverWindow(ctx context.Context, req harness.RunRequest, occupied int64, input string) bool {
	if s.contextWindows == nil || req.Provider != harness.ProviderCodex {
		return false
	}
	codec, err := tokenizer.ForModel(tokenizer.Model(strings.TrimPrefix(req.Model, "openai/")))
	if err != nil {
		return false
	}
	var container string
	if req.ProjectID != "" {
		if s.projects == nil {
			return false
		}
		p, err := s.projects.Get(ctx, serviceproject.ID(req.ProjectID))
		if err != nil {
			return false
		}
		container = p.ContainerName
	}
	window, err := s.contextWindows.ContextWindow(ctx, req.ProjectID, container, req.Provider, req.Model)
	if err != nil || window <= 0 {
		return false
	}
	available := int64(window) - occupied
	// A text token covers at least one UTF-8 byte; short requests fit without encoding.
	if int64(len(input)) <= available {
		return false
	}
	tokens, err := codec.Count(input)
	return err == nil && int64(tokens) > available
}
