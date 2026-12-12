package tests

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
)

// A manifest's compaction rules must be ones its CLI can follow: its own
// compaction turned off only when it can be, a threshold only when it takes
// one and within its range, a handoff budget of 1-100 percent, no negative
// estimate or message limit, handoff fallbacks that are known and listed
// once, and a tokenizer Remote ships. A manifest without rules follows the
// defaults.
func TestAdapterManifestValidateChecksCompactionRules(t *testing.T) {
	if err := adapterDeviceCodeManifest().Validate(); err != nil {
		t.Fatalf("a manifest without compaction rules: %v", err)
	}
	thresholds := compaction.AutoSupport{Threshold: true, MinPercent: 50, MaxPercent: 95}
	for _, c := range []struct {
		name    string
		section adapter.Compaction
		problem string
	}{
		{"auto off without support", adapter.Compaction{Rules: adapterRules(func(r *compaction.Rules) { r.Auto.Enabled = false })}, "cannot be turned off"},
		{"threshold without support", adapter.Compaction{Rules: adapterRules(func(r *compaction.Rules) { r.Auto.ThresholdPercent = 80 })}, "takes no compaction threshold"},
		{"threshold out of range", adapter.Compaction{Auto: thresholds, Rules: adapterRules(func(r *compaction.Rules) { r.Auto.ThresholdPercent = 40 })}, "between 50 and 95"},
		{"bad range", adapter.Compaction{Auto: compaction.AutoSupport{Threshold: true, MinPercent: 90, MaxPercent: 80}}, "within 1-100"},
		{"range without threshold", adapter.Compaction{Auto: compaction.AutoSupport{MaxPercent: 80}}, "need Threshold"},
		{"no budget", adapter.Compaction{Rules: adapterRules(func(r *compaction.Rules) { r.Handoff.BudgetPercent = 0 })}, "BudgetPercent 0"},
		{"negative estimate", adapter.Compaction{Rules: adapterRules(func(r *compaction.Rules) { r.Handoff.BytesPerToken = -1 })}, "BytesPerToken -1"},
		{"negative limit", adapter.Compaction{MaxMessageBytes: -1}, "MaxMessageBytes -1"},
		{"unknown tokenizer", adapter.Compaction{Tokenizer: "gemini"}, `Tokenizer "gemini" is not one Remote ships`},
		{"unknown fallback", adapter.Compaction{Rules: adapterRules(func(r *compaction.Rules) { r.Handoff.Fallbacks = []compaction.HandoffFallback{"summarize"} })}, `unknown Handoff.Fallbacks entry "summarize"`},
		{"repeated fallback", adapter.Compaction{Rules: adapterRules(func(r *compaction.Rules) {
			r.Handoff.Fallbacks = []compaction.HandoffFallback{compaction.FallbackTrim, compaction.FallbackCompactGiver, compaction.FallbackTrim}
		})}, `repeats "trim"`},
	} {
		manifest := adapterDeviceCodeManifest()
		manifest.Compaction = c.section
		err := manifest.Validate()
		if !errors.Is(err, adapter.ErrInvalidManifest) || !strings.Contains(err.Error(), c.problem) {
			t.Errorf("%s: Validate() = %v, want a problem naming %q", c.name, err, c.problem)
		}
	}
	allowed := adapterDeviceCodeManifest()
	allowed.Compaction = adapter.Compaction{
		MaxMessageBytes: 1000, Auto: compaction.AutoSupport{Disable: true, Threshold: true, MinPercent: 50, MaxPercent: 95}, Tokenizer: compaction.TokenizerKimi,
		Rules: adapterRules(func(r *compaction.Rules) { r.Auto = compaction.AutoRules{ThresholdPercent: 60} }),
	}
	if err := allowed.Validate(); err != nil {
		t.Fatalf("rules the CLI can follow: %v", err)
	}
}

// adapterRules returns the default rules changed by edit.
func adapterRules(edit func(*compaction.Rules)) compaction.Rules {
	rules := compaction.DefaultRules()
	edit(&rules)
	return rules
}

// runnerCompactionAdapter is the bridged fake CLI with its own compaction
// rules, a message limit of 16 bytes, and Kimi's tokenizer. Launch records
// the rules each run gets.
type runnerCompactionAdapter struct {
	runnerBridgeAdapter
	seen *compaction.Rules
}

// runnerCompactionRules are the fake CLI's rules: its own compaction off, and
// a handoff budget of 80 percent.
func runnerCompactionRules() compaction.Rules {
	return adapterRules(func(r *compaction.Rules) { r.Auto.Enabled, r.Handoff.BudgetPercent = false, 80 })
}

// Manifest adds the compaction section to the fake CLI's manifest.
func (a runnerCompactionAdapter) Manifest() adapter.Manifest {
	manifest := a.runnerBridgeAdapter.Manifest()
	manifest.Compaction = adapter.Compaction{MaxMessageBytes: 16, Auto: compaction.AutoSupport{Disable: true}, Rules: runnerCompactionRules(), Tokenizer: compaction.TokenizerKimi}
	return manifest
}

// Launch records the run's rules.
func (a runnerCompactionAdapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	*a.seen = run.Compaction
	return a.runnerBridgeAdapter.Launch(run, at)
}

// The bridge follows the manifest's compaction rules: each run gets them, the
// run service gets them, the message limit, and the declared tokenizer for
// every model through CompactionConfig, and a message larger than the CLI
// takes is refused before the CLI starts, rather than cut by the CLI, which
// would drop its end: the user's request.
func TestRunnerFollowsTheManifestsCompactionRules(t *testing.T) {
	started := runnerInstallFakeCLI(t, `read prompt; echo "text:$prompt"; echo done`)
	var seen compaction.Rules
	provider, _ := runnerBridgedProvider(t, runnerCompactionAdapter{seen: &seen}, true)
	config := compaction.ConfigFor(provider)
	if !reflect.DeepEqual(config.Rules, runnerCompactionRules()) || config.MaxMessageBytes != 16 || config.Tokenizer == nil {
		t.Fatalf("CompactionConfig() rules = %+v, limit %d", config.Rules, config.MaxMessageBytes)
	}
	// Korean is where Kimi's tokenizer and OpenAI's differ most.
	for _, model := range []string{"k3", "k3.1-pro"} {
		if n, err := config.Tokenizer(model).Count("안녕하세요, 오늘 날씨가 좋네요. 코드를 리뷰해 주세요."); err != nil || n != 30 {
			t.Fatalf("%s counts %d tokens (%v), want Kimi's 30", model, n, err)
		}
	}
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: strings.Repeat("x", 16)}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(seen, runnerCompactionRules()) {
		t.Fatalf("the run got rules %+v", seen)
	}
	if err := os.Remove(started); err != nil {
		t.Fatal(err)
	}
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: strings.Repeat("x", 17)}); !errors.Is(err, service.ErrPromptTransportLimit) || !strings.Contains(err.Error(), "at most 16 bytes") {
		t.Fatalf("Run(17 bytes) = %v, want ErrPromptTransportLimit", err)
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the CLI started with a message larger than it takes")
	}
	// Without a section of its own, a harness follows the default rules.
	plain, _ := runnerBridgedProvider(t, runnerBridgeAdapter{}, true)
	if config := compaction.ConfigFor(plain); !reflect.DeepEqual(config.Rules, compaction.DefaultRules()) || config.MaxMessageBytes != 0 || config.Tokenizer != nil {
		t.Fatalf("default CompactionConfig() = %+v", config)
	}
}
