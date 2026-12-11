package tests

import (
	"context"
	"errors"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"strings"
	"testing"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type testModelWindow int

func (w testModelWindow) ContextWindow(context.Context, string, string, harnessservice.ProviderID, string) (int, error) {
	return int(w), nil
}

type wordCounter struct{}

func (wordCounter) Count(s string) (int, error) { return len(strings.Fields(s)), nil }

type brokenCounter struct{}

func (brokenCounter) Count(string) (int, error) { return 0, errors.New("encoder failed") }

// checkCapacity prepares a recovery whose current request renders as input
// alone, for a receiver with the window and counter, and returns the error
// for a request that does not fit. occupied is what the session already
// holds; instructions count only for a session that holds nothing.
func checkCapacity(t *testing.T, window int, counter harnesscompaction.TokenCounter, model string, occupied int64, instructions, input string) error {
	t.Helper()
	var windows service.ModelWindows
	if window > 0 {
		windows = testModelWindow(window)
	}
	compaction := service.NewCompaction(service.CompactionDependencies{Providers: harnessservice.NewRegistry(), Windows: windows})
	receiver := &receiverAgent{
		cfg: harnesscompaction.Config{Tokenizer: func(m string) harnesscompaction.TokenCounter {
			if m == model {
				return counter
			}
			return nil
		}},
		render: func(conversation.History, string) (string, string, error) { return input, "", nil },
	}
	prepared := servicechat.PreparedRun{ContextTokens: occupied, History: conversation.History{Records: []conversation.Record{{Kind: "user", Text: "earlier"}}}}
	dst := harnessservice.RunRequest{Provider: harnessservice.ProviderCodex, Model: "gpt-4o", Instructions: harnessservice.ProjectInstructions{Platform: instructions}}
	_, _, err := compaction.NewHandoff(nil).Prepare(context.Background(), prepared, &dst, receiver)
	return err
}

func TestReceiverCapacityUsesSelectedWindowAndOccupancy(t *testing.T) {
	for _, c := range []struct {
		name     string
		occupied int64
		full     bool
	}{{"empty", 0, false}, {"exact fit", 99, false}, {"full", 100, true}} {
		err := checkCapacity(t, 100, wordCounter{}, "gpt-4o", c.occupied, "", "word")
		if c.full && !errors.Is(err, harnessservice.ErrContextLimit) || !c.full && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	// An unmeasured budget is left to the receiver: no window, no tokenizer
	// for the model, or a tokenizer that fails.
	for name, err := range map[string]error{
		"unreported window": checkCapacity(t, 0, wordCounter{}, "gpt-4o", 1000, "", "a"),
		"no tokenizer":      checkCapacity(t, 100, wordCounter{}, "other-model", 1000, "", "a"),
		"broken tokenizer":  checkCapacity(t, 100, brokenCounter{}, "gpt-4o", 1000, "", "a"),
	} {
		if err != nil {
			t.Fatalf("%s: unmeasured input was refused: %v", name, err)
		}
	}
	if err := checkCapacity(t, 1, wordCounter{}, "gpt-4o", 0, "", strings.Repeat("🙂", 100)); err != nil {
		t.Fatalf("one multibyte token: %v", err)
	}
	if err := checkCapacity(t, 1, wordCounter{}, "gpt-4o", 0, "foo", "bar"); !errors.Is(err, harnessservice.ErrContextLimit) {
		t.Fatalf("two separate fields: %v", err)
	}
	if err := checkCapacity(t, 1, wordCounter{}, "gpt-4o", 1, "foo", ""); err != nil {
		t.Fatalf("instructions count only for an empty session: %v", err)
	}
}
