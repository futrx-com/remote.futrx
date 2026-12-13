package compaction

import (
	"fmt"
	"reflect"
	"slices"
)

// Rules are when a chat's context is compacted for one harness: by the
// harness's CLI during a session (Auto), and by Remote when a chat moves to
// the harness (Handoff). Every harness declares its rules in its manifest,
// starting from DefaultRules; the JSON form is what users will change. The
// run service applies the handoff rules to every receiver, and each adapter
// passes the auto rules to its CLI.
type Rules struct {
	Auto    AutoRules    `json:"auto"`
	Handoff HandoffRules `json:"handoff"`
}

// AutoRules are the CLI's own compaction while a session runs.
type AutoRules struct {
	// Enabled leaves the CLI's own compaction on, so it makes room in its
	// context window itself when the window fills. Turning it off needs a
	// CLI that can (AutoSupport.Disable).
	Enabled bool `json:"enabled"`
	// ThresholdPercent is the share of the context window at which the CLI
	// compacts; 0 keeps the CLI's own threshold. Setting it needs a CLI that
	// takes one (AutoSupport.Threshold), within its range.
	ThresholdPercent int `json:"thresholdPercent,omitempty"`
}

// HandoffRules are how Remote hands a chat's history to the harness when the
// chat moves to it: how much may be handed over, and what is done, in order
// (Fallbacks), with history that does not fit. The user's request is always
// sent whole; a request that does not fit on its own is refused.
type HandoffRules struct {
	// BudgetPercent is the share of the receiver's context window that a
	// handoff may fill: the history, the request, and, for a new session,
	// the instructions.
	BudgetPercent int `json:"budgetPercent"`
	// BytesPerToken estimates the tokens of a handoff for a receiver whose
	// tokenizer Remote does not have; 0 leaves such a handoff unmeasured, and
	// it is sent as it is.
	BytesPerToken int `json:"bytesPerToken"`
	// RetryOnOverflow sends a handoff again, with less history, when the
	// receiver rejects it as too long before doing any work.
	RetryOnOverflow bool `json:"retryOnOverflow"`
	// Fallbacks are tried in order when the history does not fit, each only
	// where the CLIs can: FallbackCompactGiver, FallbackCompactReceiver, and
	// FallbackTrim. History still too large after them is not handed over,
	// and the run fails with run.ErrNoHistoryFits.
	Fallbacks []HandoffFallback `json:"fallbacks"`
	// OmitToolOutput drops tool results from trimmed history, keeping each
	// call, so a trim keeps more turns.
	OmitToolOutput bool `json:"omitToolOutput"`
	// ExcerptNewest hands over the end of the newest message when not even
	// the newest turn fits whole.
	ExcerptNewest bool `json:"excerptNewest"`
}

// HandoffFallback names what a handoff does with history that does not fit,
// such as FallbackTrim.
type HandoffFallback string

// AutoSupport is what a CLI lets Remote set about its own compaction.
type AutoSupport struct {
	// Disable is whether its own compaction can be turned off.
	Disable bool
	// Threshold is whether the share of the window at which it compacts can
	// be set, between MinPercent and MaxPercent.
	Threshold              bool
	MinPercent, MaxPercent int
}

// DefaultRules returns the rules every harness starts from: the CLI keeps
// its own compaction and threshold; a handoff may fill the receiver's whole
// window, a receiver without a known tokenizer is measured at
// defaultBytesPerToken, and a rejected handoff is retried with less history;
// history that does not fit is compacted by the giver, then on the receiver,
// then trimmed without tool output, down to the end of the newest message.
func DefaultRules() Rules {
	return Rules{
		Auto: AutoRules{Enabled: true},
		Handoff: HandoffRules{
			BudgetPercent: 100, BytesPerToken: defaultBytesPerToken, RetryOnOverflow: true,
			Fallbacks:      []HandoffFallback{FallbackCompactGiver, FallbackCompactReceiver, FallbackTrim},
			OmitToolOutput: true, ExcerptNewest: true,
		},
	}
}

// OrDefault returns r, or DefaultRules when r is the zero Rules, which no
// harness can follow (a handoff budget of 0).
func (r Rules) OrDefault() Rules {
	if reflect.DeepEqual(r, Rules{}) {
		return DefaultRules()
	}
	return r
}

// Problems returns what r breaks for a CLI that supports support: a handoff
// budget outside 1-100 percent, a negative estimate, and auto rules the CLI
// cannot follow.
func (r Rules) Problems(support AutoSupport) []string {
	var problems []string
	if r.Handoff.BudgetPercent < 1 || r.Handoff.BudgetPercent > 100 {
		problems = append(problems, fmt.Sprintf("Handoff.BudgetPercent %d must be between 1 and 100", r.Handoff.BudgetPercent))
	}
	if r.Handoff.BytesPerToken < 0 {
		problems = append(problems, fmt.Sprintf("Handoff.BytesPerToken %d must not be negative", r.Handoff.BytesPerToken))
	}
	for index, fallback := range r.Handoff.Fallbacks {
		switch {
		case fallback != FallbackCompactGiver && fallback != FallbackCompactReceiver && fallback != FallbackTrim:
			problems = append(problems, fmt.Sprintf("unknown Handoff.Fallbacks entry %q", fallback))
		case slices.Contains(r.Handoff.Fallbacks[:index], fallback):
			problems = append(problems, fmt.Sprintf("Handoff.Fallbacks repeats %q", fallback))
		}
	}
	if !r.Auto.Enabled && !support.Disable {
		problems = append(problems, "Auto.Enabled cannot be turned off: the CLI's own compaction cannot be disabled")
	}
	if percent := r.Auto.ThresholdPercent; percent != 0 {
		switch {
		case !support.Threshold:
			problems = append(problems, "Auto.ThresholdPercent cannot be set: the CLI takes no compaction threshold")
		case percent < support.MinPercent || percent > support.MaxPercent:
			problems = append(problems, fmt.Sprintf("Auto.ThresholdPercent %d must be between %d and %d", percent, support.MinPercent, support.MaxPercent))
		}
	}
	return problems
}

// Problems returns what s breaks: a threshold range outside 1-100 percent,
// or a range without Threshold.
func (s AutoSupport) Problems() []string {
	switch {
	case !s.Threshold && (s.MinPercent != 0 || s.MaxPercent != 0):
		return []string{"AutoSupport.MinPercent and MaxPercent need Threshold"}
	case s.Threshold && (s.MinPercent < 1 || s.MinPercent > s.MaxPercent || s.MaxPercent > 100):
		return []string{fmt.Sprintf("AutoSupport threshold range %d-%d must lie within 1-100", s.MinPercent, s.MaxPercent)}
	}
	return nil
}

// Budget returns the tokens of window a handoff may fill.
func (h HandoffRules) Budget(window int64) int64 {
	return window * int64(h.BudgetPercent) / 100
}

// Estimate returns the tokens text is estimated to take at BytesPerToken,
// rounded up, and false when the rules do not estimate.
func (h HandoffRules) Estimate(text string) (int, bool) {
	if h.BytesPerToken <= 0 {
		return 0, false
	}
	return (len(text) + h.BytesPerToken - 1) / h.BytesPerToken, true
}
