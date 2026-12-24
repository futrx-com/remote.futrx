package tests

import (
	"encoding/json"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

func TestServiceParseUsageAcceptsProviderSpellings(t *testing.T) {
	cost := 0.4213
	tests := []struct {
		name string
		raw  string
		want service.Usage
		ok   bool
	}{
		{
			name: "claude result usage",
			raw:  `{"input_tokens":12,"output_tokens":34,"cache_read_input_tokens":56,"cache_creation_input_tokens":78}`,
			want: service.Usage{TokensReported: true, InputTokens: 12, OutputTokens: 34, CacheReadTokens: 56, CacheWriteTokens: 78},
			ok:   true,
		},
		{
			name: "codex native usage",
			raw:  `{"input_tokens":10,"cached_input_tokens":3,"cache_write_input_tokens":2,"output_tokens":4,"reasoning_output_tokens":2}`,
			// Parsing accepts native aliases, but the owning provider adapter
			// decides whether input is inclusive and applies normalization.
			want: service.Usage{TokensReported: true, InputTokens: 10, CacheReadTokens: 3, CacheWriteTokens: 2, OutputTokens: 4, ReasoningTokens: 2},
			ok:   true,
		},
		{
			name: "openai chat spelling",
			raw:  `{"prompt_tokens":5,"completion_tokens":7}`,
			want: service.Usage{TokensReported: true, InputTokens: 5, OutputTokens: 7},
			ok:   true,
		},
		{
			name: "normalized payload round trip",
			raw:  `{"input_tokens":1,"total_cost_usd":0.4213,"duration_ms":900,"num_turns":3,"model":"claude-sonnet-4-5"}`,
			want: service.Usage{TokensReported: true, InputTokens: 1, CostUSD: &cost, DurationMs: 900, Turns: 3, Model: "claude-sonnet-4-5"},
			ok:   true,
		},
		{name: "model only", raw: `{"model":"kimi-k2"}`, want: service.Usage{Model: "kimi-k2"}, ok: true},
		{name: "explicit zero", raw: `{"input_tokens":0,"output_tokens":0}`, want: service.Usage{TokensReported: true}, ok: true},
		{name: "null counts", raw: `{"input_tokens":null}`, ok: false},
		{name: "empty object", raw: `{}`, ok: false},
		{name: "absent", raw: ``, ok: false},
		{name: "not an object", raw: `"nope"`, ok: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := service.ParseUsage(json.RawMessage(test.raw))
			if ok != test.ok {
				t.Fatalf("ok = %t, want %t", ok, test.ok)
			}
			if !ok {
				return
			}
			if (got.CostUSD == nil) != (test.want.CostUSD == nil) {
				t.Fatalf("cost presence mismatch: got %v want %v", got.CostUSD, test.want.CostUSD)
			}
			if got.CostUSD != nil && *got.CostUSD != *test.want.CostUSD {
				t.Fatalf("cost = %v, want %v", *got.CostUSD, *test.want.CostUSD)
			}
			got.CostUSD, test.want.CostUSD = nil, nil
			if got != test.want {
				t.Fatalf("usage = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestServiceUsageRawOmitsEmptyPayload(t *testing.T) {
	if raw := (service.Usage{}).Raw(); raw != nil {
		t.Fatalf("empty usage rendered %s, want nil", raw)
	}
	raw := service.Usage{InputTokens: 2, OutputTokens: 3, Model: "gpt-5-codex"}.Raw()
	if string(raw) != `{"schema_version":1,"input_tokens":2,"output_tokens":3,"model":"gpt-5-codex"}` {
		t.Fatalf("usage rendered %s", raw)
	}
}

func TestServiceUsageTotalTokensSumsEveryBucket(t *testing.T) {
	usage := service.Usage{InputTokens: 1, OutputTokens: 2, CacheReadTokens: 4, CacheWriteTokens: 8, ReasoningTokens: 16}
	// The four billable buckets are disjoint. Reasoning tokens are a subset of
	// output tokens upstream, so they must not be double counted.
	if got := usage.TotalTokens(); got != 15 {
		t.Fatalf("total = %d, want 15", got)
	}
}

func TestServiceNormalizeInclusiveInputSplitsCacheSubsets(t *testing.T) {
	usage := service.NormalizeInclusiveInput(service.Usage{
		InputTokens:      10,
		OutputTokens:     4,
		CacheReadTokens:  3,
		CacheWriteTokens: 2,
	})
	if usage.InputTokens != 5 || usage.TotalTokens() != 14 {
		t.Fatalf("usage = %#v, want 5 uncached and 14 total tokens", usage)
	}
}

func TestServiceNormalizeInclusiveInputNeverProducesNegativeTokens(t *testing.T) {
	usage := service.NormalizeInclusiveInput(service.Usage{InputTokens: 2, CacheReadTokens: 3})
	if usage.InputTokens != 0 || usage.CacheReadTokens != 2 || usage.TotalTokens() != 2 {
		t.Fatalf("usage = %#v, want the cache subset clamped to 2", usage)
	}
}

// A zero the provider reported must survive being stored, and must not look
// like a provider that reported nothing.
func TestServiceUsageKeepsAReportedZeroApartFromNoReport(t *testing.T) {
	for _, reported := range []bool{true, false} {
		stored := service.Usage{TokensReported: reported, Model: "m"}.Raw()
		got, ok := service.ParseUsage(stored)
		if !ok || got.TokensReported != reported || got.TotalTokens() != 0 {
			t.Fatalf("reported=%t: stored %s, read %+v", reported, stored, got)
		}
	}
}
