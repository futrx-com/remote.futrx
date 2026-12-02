package compaction

import (
	"context"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

type testModelWindow int

func (w testModelWindow) ContextWindow(context.Context, string, string, harness.ProviderID, string) (int, error) {
	return int(w), nil
}

type wordCounter struct{}

func (wordCounter) Count(s string) (int, error) { return len(strings.Fields(s)), nil }

func TestReceiverCapacityUsesSelectedWindowAndOccupancy(t *testing.T) {
	s := Service{deps: Dependencies{Windows: testModelWindow(100)}}
	cfg := Config{Tokenizer: func(model string) TokenCounter {
		if model == "gpt-4o" {
			return wordCounter{}
		}
		return nil
	}}
	req := harness.RunRequest{Provider: harness.ProviderCodex, Model: "gpt-4o"}
	for _, c := range []struct {
		name     string
		occupied int64
		full     bool
	}{{"empty", 0, false}, {"exact fit", 99, false}, {"full", 100, true}} {
		if got := s.exceedsReceiverWindow(context.Background(), req, c.occupied, "word", cfg); got != c.full {
			t.Errorf("%s: overflow=%v", c.name, got)
		}
	}
	req.Model = "unreported"
	if s.exceedsReceiverWindow(context.Background(), req, 100, "word", cfg) {
		t.Fatal("unknown tokenizer triggered compaction")
	}
}
