package codex

import (
	"strings"

	"github.com/tiktoken-go/tokenizer"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{
		NativeHistoryImport: true,
		ProbeIncoming:       p.Run,
		IsContextLimit:      compaction.NativeLimit,
		NewCompactor:        compaction.NativeSession(p.Run),
		Tokenizer:           modelTokenizer,
	}
}

func modelTokenizer(model string) compaction.TokenCounter {
	codec, err := tokenizer.ForModel(tokenizer.Model(strings.TrimPrefix(model, "openai/")))
	if err != nil {
		return nil
	}
	return codec
}
