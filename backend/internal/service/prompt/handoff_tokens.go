package prompt

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/tiktoken-go/tokenizer"
)

// The codec uses embedded vocabularies. A provider with an unpublished tokenizer
// still gets a content-sensitive estimate without a network or credential lookup.
func handoffCodec(model string) tokenizer.Codec {
	c, err := tokenizer.ForModel(tokenizer.Model(strings.TrimPrefix(model, "openai/")))
	if err != nil {
		c, _ = tokenizer.Get(tokenizer.O200kBase)
	}
	return c
}

const tokenBlockBytes = 4096

// Bound the BPE encoder's work on large uninterrupted strings (logs, base64,
// generated identifiers). Prefer a word boundary and always preserve UTF-8.
func tokenBlock(text string) string {
	if len(text) <= tokenBlockBytes {
		return text
	}
	end := tokenBlockBytes
	for !utf8.RuneStart(text[end]) {
		end--
	}
	if i := strings.LastIndexAny(text[tokenBlockBytes*3/4:end], " \t\r\n"); i >= 0 {
		end = tokenBlockBytes*3/4 + i
	}
	return text[:end]
}

func countTokens(c tokenizer.Codec, text string) (int, error) {
	total := 0
	for text != "" {
		block := tokenBlock(text)
		n, err := c.Count(block)
		if err != nil {
			return 0, err
		}
		total += n
		text = text[len(block):]
	}
	return total, nil
}

// nextExcerpt consumes consecutive whole code points within the sender's token
// budget. Its separate wire limit is only used for transports that require it.
func nextExcerpt(c tokenizer.Codec, instruction, history string, budget, wireLimit int) (string, error) {
	fixed, err := countTokens(c, instruction)
	if err != nil {
		return "", err
	}
	remaining := budget - fixed
	end := 0
	for end < len(history) && remaining > 0 {
		block := tokenBlock(history[end:])
		_, pieces, err := c.Encode(block)
		if err != nil {
			return "", err
		}
		for _, piece := range pieces {
			if remaining == 0 || (wireLimit > 0 && len(instruction)+end+len(piece) > wireLimit) {
				remaining = 0
				break
			}
			end += len(piece)
			remaining--
		}
	}
	for end > 0 {
		if end < len(history) && !utf8.RuneStart(history[end]) {
			end--
			continue
		}
		// The join can change BPE segmentation. Check the actual wire text.
		n, err := countTokens(c, instruction+history[:end])
		if err != nil {
			return "", err
		}
		if n <= budget {
			return history[:end], nil
		}
		// Avoid repeatedly recounting a large prompt to remove one rune.
		end -= max(1, end/64)
	}
	return "", fmt.Errorf("sender cannot fit the compaction instructions and an excerpt in its %d-token input budget or prompt transport", budget)
}
