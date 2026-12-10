package antigravity

import (
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Parser translates line-oriented Antigravity output for focused parser tests.
// agy print mode emits unstructured text, so every line is an assistant delta.
// The provider's run loop streams raw chunks instead, preserving blank lines
// that line scanners drop.
type Parser struct {
	req service.RunRequest
}

// NewParser returns a plain-text Parser for one run, setting the request's
// provider to Antigravity when empty.
func NewParser(req service.RunRequest) *Parser {
	if req.Provider == "" {
		req.Provider = service.ProviderAntigravity
	}
	return &Parser{req: req}
}

// ParseLine returns one assistant text delta holding line plus the newline the
// line reader removed, or no events for an empty line. It never fails.
func (p *Parser) ParseLine(line []byte) ([]service.Event, error) {
	if len(line) == 0 {
		return nil, nil
	}
	return []service.Event{{
		T:              time.Now().UnixMilli(),
		Type:           service.EventAssistantTextDelta,
		Provider:       service.ProviderAntigravity,
		ConversationID: p.req.ConversationID,
		ItemKind:       service.ItemMessage,
		Text:           string(line) + "\n",
	}}, nil
}
