package codex

import (
	"strings"

	"github.com/tiktoken-go/tokenizer"

	runservice "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
)

func (p *Provider) CompactionConfig() runservice.CompactionConfig {
	return runservice.CompactionConfig{
		NativeHistoryImport: true,
		ProbeIncoming:       p.Run,
		IsContextLimit:      runservice.NativeLimit,
		NewCompactor:        runservice.NativeSession(p.Run),
		Tokenizer:           modelTokenizer,
	}
}

func modelTokenizer(model string) runservice.TokenCounter {
	codec, err := tokenizer.ForModel(tokenizer.Model(strings.TrimPrefix(model, "openai/")))
	if err != nil {
		return nil
	}
	return codec
}
