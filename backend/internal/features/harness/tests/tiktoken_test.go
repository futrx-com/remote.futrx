package tests

import (
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/tiktoken"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

// tokenizerSamples are texts whose token counts were computed with each
// model maker's own tokenizer: Python tiktoken 0.14.0 loading Moonshot's
// tiktoken.model with the pat_str of its tokenization_kimi.py, and
// tiktoken's o200k_base.
var tokenizerSamples = []struct {
	name, text  string
	kimi, o200k int
}{
	{"english", "The quick brown fox jumps over the lazy dog. It's 2026, and we'll see what they've done — I'D say it's FINE.", 29, 29},
	{"code", "func (h *Handoff) Prepare(ctx context.Context, dst *RunRequest) (string, error) {\n\tif err := h.check(); err != nil {\n\t\treturn \"\", fmt.Errorf(\"prepare: %w\", err)\n\t}\n\treturn dst.Prompt, nil\n}\n", 56, 56},
	{"json", `{"role":"user","content":[{"type":"text","text":"QA compaction check 5. What is the codeword?"}],"seq":12345,"ok":true}`, 37, 38},
	{"chinese", "今天天气很好，我们去公园散步吧。Kimi 是月之暗面开发的大模型，支持超长上下文。", 25, 29},
	{"latin against han", "调用HandoffPrepare函数时Kimi会返回OK结果吗？使用GPT模型和Claude代码", 21, 20},
	{"japanese", "日本語のテキストです。ひらがなとカタカナ、そして漢字が混ざっています。", 31, 26},
	{"korean", "안녕하세요, 오늘 날씨가 좋네요. 코드를 리뷰해 주세요.", 30, 16},
	{"emoji", "Ship it 🚀🔥 — done ✅ (thanks 🙏🏽) 👨‍👩‍👧‍👦", 28, 26},
	{"whitespace", "line one\n\n\n   indented\t\ttabs   \r\n  trailing   \n\n", 12, 13},
	{"numbers", "1234567890 3.14159 1,000,000 0x1F 2026-12-12T00:00:00Z", 34, 34},
	{"accents", "Café naïve façade résumé — Ångström Øresund Straße ΑΒΓ δέλτα Привет мир", 32, 24},
	{"mixed case", "HTTPServer XMLHttpRequest camelCaseWord SCREAMING_SNAKE_CASE PascalCase", 16, 16},
	{"filler", strings.Repeat("S4 filler line about nothing in particular. ", 400), 3601, 3601},
}

// The tokenizers Remote ships count exactly what their model makers' own
// do, across scripts, code, and whitespace; one Remote does not ship is
// refused.
func TestShippedTokenizersCountAsTheirMakersDo(t *testing.T) {
	kimi, err := tiktoken.Load(compaction.TokenizerKimi)
	if err != nil {
		t.Fatal(err)
	}
	o200k, err := tiktoken.Load(compaction.TokenizerO200kBase)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range tokenizerSamples {
		for _, c := range []struct {
			tokenizer string
			counter   compaction.TokenCounter
			want      int
		}{{"kimi", kimi, sample.kimi}, {"o200k_base", o200k, sample.o200k}} {
			if got, err := c.counter.Count(sample.text); err != nil || got != c.want {
				t.Errorf("%s counts %s as %d tokens (%v), want %d", c.tokenizer, sample.name, got, err, c.want)
			}
		}
	}
	if _, err := tiktoken.Load("gemini"); !errors.Is(err, tiktoken.ErrUnknownTokenizer) {
		t.Fatalf("Load(gemini) = %v", err)
	}
	if compaction.Tokenizer("gemini").Known() || !compaction.TokenizerKimi.Known() {
		t.Fatal("Known() is wrong")
	}
}
