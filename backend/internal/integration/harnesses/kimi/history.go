package kimi

import (
	"fmt"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// HistoryInput translates Remote's portable history into context accepted by
// this harness's existing prompt interface. It does not rewrite native state.
func (p *Provider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	input, method, err := harness.PromptWithHistory(history, prompt)
	if err != nil {
		return "", "", err
	}
	// Kimi's installed prompt interface has no stdin/file-input equivalent.
	// Keep a conservative margin below Linux's single-argument limit rather
	// than silently truncating history or failing later with opaque E2BIG.
	if len(input) > maxPromptArgumentBytes {
		return "", "", fmt.Errorf("%w: Kimi prompt requires %d bytes, limit %d bytes; no conversation history was truncated or delivered", harness.ErrPromptTransportLimit, len(input), maxPromptArgumentBytes)
	}
	return input, method, nil
}

var _ harness.HistoryInputAdapter = (*Provider)(nil)

// Keep the full prompt below the single process argument limit.
const maxPromptArgumentBytes = 120 * 1024

func (*Provider) PromptByteLimit() int { return maxPromptArgumentBytes }
