package minimax

import (
	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// HistoryInput translates Remote's portable history into context accepted by
// this harness's existing prompt interface. It does not rewrite native state.
func (p *Provider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return codexharness.HistoryInput(history, prompt)
}

var _ harness.HistoryInputAdapter = (*Provider)(nil)
