package codex

import (
	"strings"

	"github.com/tiktoken-go/tokenizer"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/tiktoken"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

// modelTokenizer returns the tiktoken codec for model, ignoring an "openai/"
// prefix: the one tiktoken lists for it, o200k_base for a newer GPT model
// tiktoken does not list yet, or nil for any other model.
func modelTokenizer(model string) compaction.TokenCounter {
	model = strings.TrimPrefix(model, "openai/")
	if codec, err := tokenizer.ForModel(tokenizer.Model(model)); err == nil {
		return codec
	}
	if !strings.HasPrefix(model, "gpt-") {
		return nil
	}
	counter, err := tiktoken.Load(compaction.TokenizerO200kBase)
	if err != nil {
		return nil
	}
	return counter
}
