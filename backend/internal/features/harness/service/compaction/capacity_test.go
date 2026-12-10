package compaction

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

type testModelWindow int

func (w testModelWindow) ContextWindow(context.Context, string, string, service.ProviderID, string) (int, error) {
	return int(w), nil
}

type wordCounter struct{}

func (wordCounter) Count(s string) (int, error) { return len(strings.Fields(s)), nil }

type brokenCounter struct{}

func (brokenCounter) Count(string) (int, error) { return 0, errors.New("encoder failed") }

func TestReceiverCapacityUsesSelectedWindowAndOccupancy(t *testing.T) {
	s := Service{deps: Dependencies{Windows: testModelWindow(100)}}
	cfg := Config{Tokenizer: func(model string) TokenCounter {
		if model == "gpt-4o" {
			return wordCounter{}
		}
		return nil
	}}
	req := service.RunRequest{Provider: service.ProviderCodex, Model: "gpt-4o"}
	for _, c := range []struct {
		name     string
		occupied int64
		full     bool
	}{{"empty", 0, false}, {"exact fit", 99, false}, {"full", 100, true}} {
		err := s.capacity(context.Background(), req, cfg).check(c.occupied, "word")
		if c.full && !errors.Is(err, service.ErrContextLimit) || !c.full && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	req.Model = "unreported"
	for _, capacity := range []receiverCapacity{s.capacity(context.Background(), req, cfg), {window: 100, codec: brokenCounter{}}, {codec: wordCounter{}}} {
		if err := capacity.check(0, "a"); !errors.Is(err, errUnmeasured) {
			t.Fatalf("unmeasured input: %v", err)
		}
	}
	oneToken := receiverCapacity{window: 1, codec: wordCounter{}}
	if err := oneToken.check(0, strings.Repeat("🙂", 100)); err != nil {
		t.Fatalf("one multibyte token: %v", err)
	}
	if err := oneToken.check(0, "foo", "bar"); !errors.Is(err, service.ErrContextLimit) {
		t.Fatalf("two separate fields: %v", err)
	}
}
