// Package tiktoken counts tokens with the official tiktoken-format
// tokenizers of the harnesses' models that Remote ships: OpenAI's
// o200k_base, from github.com/tiktoken-go/tokenizer, and Moonshot's Kimi
// tokenizer, embedded from assets/ and run by github.com/pkoukk/tiktoken-go.
package tiktoken

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strconv"

	bpe "github.com/pkoukk/tiktoken-go"
	openai "github.com/tiktoken-go/tokenizer"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

// kimiRanks is Moonshot's tokenizer file: one base64 token and its rank per
// line. See assets/README.md.
//
//go:embed assets/kimi.tiktoken
var kimiRanks []byte

// kimiCounter counts tokens with Moonshot's tokenizer.
type kimiCounter struct{ encoding *bpe.Tiktoken }

// Load returns a counter for the tokenizer name, or ErrUnknownTokenizer. A
// counter is safe for concurrent use; loading one takes a moment, so a
// caller keeps it.
func Load(name compaction.Tokenizer) (compaction.TokenCounter, error) {
	switch name {
	case compaction.TokenizerO200kBase:
		return openai.Get(openai.O200kBase)
	case compaction.TokenizerKimi:
		return loadKimi()
	}
	return nil, fmt.Errorf("%w: %q", ErrUnknownTokenizer, name)
}

// Count returns the tokens Kimi's tokenizer splits text into, special-token
// text included as plain text, as a prompt carries it.
func (k kimiCounter) Count(text string) (int, error) {
	return len(k.encoding.EncodeOrdinary(text)), nil
}

// loadKimi parses the embedded tokenizer file.
func loadKimi() (compaction.TokenCounter, error) {
	ranks := make(map[string]int, bytes.Count(kimiRanks, []byte("\n"))+1)
	for line := range bytes.Lines(kimiRanks) {
		line = bytes.TrimRight(line, "\r\n")
		if len(line) == 0 {
			continue
		}
		token, rank, ok := bytes.Cut(line, []byte(" "))
		if !ok {
			return nil, fmt.Errorf("kimi tokenizer: malformed line %q", line)
		}
		decoded, err := base64.StdEncoding.DecodeString(string(token))
		if err != nil {
			return nil, fmt.Errorf("kimi tokenizer: %w", err)
		}
		n, err := strconv.Atoi(string(rank))
		if err != nil {
			return nil, fmt.Errorf("kimi tokenizer: %w", err)
		}
		ranks[string(decoded)] = n
	}
	core, err := bpe.NewCoreBPE(ranks, map[string]int{}, kimiPattern)
	if err != nil {
		return nil, fmt.Errorf("kimi tokenizer: %w", err)
	}
	return kimiCounter{encoding: bpe.NewTiktoken(core, &bpe.Encoding{Name: string(compaction.TokenizerKimi)}, map[string]any{})}, nil
}
