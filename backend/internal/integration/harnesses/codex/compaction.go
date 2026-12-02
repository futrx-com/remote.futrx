package codex

import (
	"github.com/futrx-com/remote.futrx.com/internal/service/compaction"
	"github.com/tiktoken-go/tokenizer"
	"strings"
)

func (p *Provider) CompactionConfig() compaction.Config {
	return compaction.Config{
		IsContextLimit: compaction.NativeLimit,
		NewCompactor:   compaction.NativeSession(p.Run),
		Tokenizer:      modelTokenizer,
	}
}

func modelTokenizer(model string) compaction.TokenCounter {
	codec, err := tokenizer.ForModel(tokenizer.Model(strings.TrimPrefix(model, "openai/")))
	if err != nil {
		return nil
	}
	return codec
}
