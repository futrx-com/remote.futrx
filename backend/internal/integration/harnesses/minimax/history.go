package minimax

import (
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// HistoryInput translates Remote's portable history into context accepted by
// this harness's existing prompt interface. It does not rewrite native state.
func (p *Provider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return codexharness.HistoryInput(history, prompt)
}

var _ harness.HistoryInputAdapter = (*Provider)(nil)
