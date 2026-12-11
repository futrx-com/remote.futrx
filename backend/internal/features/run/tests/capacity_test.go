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

// countedRules measure a receiver exactly: the whole window is the budget,
// the receiver's own context counts, as for a CLI that does not compact
// itself, and nothing is estimated.
var countedRules = harnesscompaction.Rules{Handoff: harnesscompaction.HandoffRules{BudgetPercent: 100}}

// checkCapacity prepares a recovery whose current request renders as input
// alone, for a receiver following countedRules with the window and counter,
// and returns the error for a request that does not fit. occupied is what
// the session already holds; instructions count only for a session that
// holds nothing.
func checkCapacity(t *testing.T, window int, counter harnesscompaction.TokenCounter, model string, occupied int64, instructions, input string) error {
	t.Helper()
	_, err := prepareCapacity(t, harnesscompaction.Config{Rules: countedRules}, window, counter, model, occupied, instructions, input)
	return err
}

// prepareCapacity is checkCapacity for a receiver with cfg, which also
// returns the prepared handoff.
func prepareCapacity(t *testing.T, cfg harnesscompaction.Config, window int, counter harnesscompaction.TokenCounter, model string, occupied int64, instructions, input string) (*service.Handoff, error) {
	t.Helper()
	var windows service.ModelWindows
	if window > 0 {
		windows = testModelWindow(window)
	}
	compaction := service.NewCompaction(service.CompactionDependencies{Providers: harnessservice.NewRegistry(), Windows: windows})
	cfg.Tokenizer = func(m string) harnesscompaction.TokenCounter {
		if m == model {
			return counter
		}
		return nil
	}
	receiver := &receiverAgent{
		cfg:    cfg,
		render: func(conversation.History, string) (string, string, error) { return input, "", nil },
	}
	prepared := servicechat.PreparedRun{ContextTokens: occupied, History: conversation.History{Records: []conversation.Record{{Kind: "user", Text: "earlier"}}}}
	dst := harnessservice.RunRequest{Provider: harnessservice.ProviderCodex, Model: "gpt-4o", Instructions: harnessservice.ProjectInstructions{Platform: instructions}}
	handoff := compaction.NewHandoff(nil)
	_, _, err := handoff.Prepare(context.Background(), prepared, &dst, receiver)
	return handoff, err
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

// A handoff follows the receiver's compaction rules: a receiver that compacts
// its own context is measured only on what is handed over; only the rules'
// share of the window may be filled; a receiver without a tokenizer is
// measured by the rules' estimate; and the input never exceeds what its CLI
// takes in one message, even when nothing else can be measured.
func TestReceiverCapacityFollowsTheReceiversRules(t *testing.T) {
	rules := func(edit func(*harnesscompaction.Rules)) harnesscompaction.Config {
		r := harnesscompaction.DefaultRules()
		edit(&r)
		return harnesscompaction.Config{Rules: r}
	}
	words := func(n int) string { return strings.TrimSpace(strings.Repeat("w ", n)) }
	for _, c := range []struct {
		name   string
		cfg    harnesscompaction.Config
		window int
		// tokenized is the model the receiver has a tokenizer for; the
		// handoff's model is gpt-4o.
		tokenized string
		occupied  int64
		input     string
		// want is the error for an input that does not fit, or nil.
		want error
	}{
		{"self-compacting receiver ignores its own context", harnesscompaction.Config{}, 100, "gpt-4o", 1000, "word", nil},
		{"counted context fills the window", rules(func(r *harnesscompaction.Rules) { r.Auto.Enabled = false }), 100, "gpt-4o", 100, "word", harnessservice.ErrContextLimit},
		{"within the budget", rules(func(r *harnesscompaction.Rules) { r.Handoff.BudgetPercent = 50 }), 100, "gpt-4o", 0, words(50), nil},
		{"over the budget", rules(func(r *harnesscompaction.Rules) { r.Handoff.BudgetPercent = 50 }), 100, "gpt-4o", 0, words(51), harnessservice.ErrContextLimit},
		{"estimated within the window", rules(func(r *harnesscompaction.Rules) { r.Handoff.BytesPerToken = 4 }), 10, "other-model", 0, strings.Repeat("x", 40), nil},
		{"estimated over the window", rules(func(r *harnesscompaction.Rules) { r.Handoff.BytesPerToken = 4 }), 10, "other-model", 0, strings.Repeat("x", 41), harnessservice.ErrContextLimit},
		{"default estimate", harnesscompaction.Config{}, 10, "other-model", 0, strings.Repeat("x", 31), harnessservice.ErrContextLimit},
		{"message limit with no window", harnesscompaction.Config{MaxMessageBytes: 10}, 0, "gpt-4o", 0, strings.Repeat("x", 11), harnessservice.ErrPromptTransportLimit},
		{"within the message limit", harnesscompaction.Config{MaxMessageBytes: 10}, 0, "gpt-4o", 0, strings.Repeat("x", 10), nil},
	} {
		_, err := prepareCapacity(t, c.cfg, c.window, wordCounter{}, c.tokenized, c.occupied, "", c.input)
		if c.want != nil && !errors.Is(err, c.want) || c.want == nil && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// A receiver whose rules allow no retry is not sent a handoff again after
// rejecting it as too long; by default it is.
func TestHandoffRetriesAnOverflowOnlyWhenTheRulesAllow(t *testing.T) {
	noRetry := harnesscompaction.DefaultRules()
	noRetry.Handoff.RetryOnOverflow = false
	for _, c := range []struct {
		cfg   harnesscompaction.Config
		retry bool
	}{{harnesscompaction.Config{}, true}, {harnesscompaction.Config{Rules: noRetry}, false}} {
		handoff, err := prepareCapacity(t, c.cfg, 0, wordCounter{}, "gpt-4o", 0, "", "request")
		if err != nil {
			t.Fatal(err)
		}
		if got := handoff.RetryAfterOverflow(harnessservice.ErrContextLimit); got != c.retry {
			t.Errorf("rules %+v: RetryAfterOverflow = %v, want %v", c.cfg.Rules, got, c.retry)
		}
	}
}
