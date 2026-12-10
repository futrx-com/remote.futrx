package codex

import (
	"strings"

	"github.com/tiktoken-go/tokenizer"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

// modelTokenizer returns the tiktoken codec for model, ignoring an "openai/"
// prefix, or nil when tiktoken does not know the model.
func modelTokenizer(model string) compaction.TokenCounter {
	codec, err := tokenizer.ForModel(tokenizer.Model(strings.TrimPrefix(model, "openai/")))
	if err != nil {
		return nil
	}
	return codec
}
