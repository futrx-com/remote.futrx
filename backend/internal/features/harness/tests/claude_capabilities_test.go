package tests

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// claudeFakeCapabilities answers the capability probes of a fake Claude CLI
// from the files in $FAKE_CLAUDE_CAPABILITIES: help.txt for --help,
// effort.json for /effort, model.json for /model, and model-<selection>.json
// for /model with --model <selection>. A probe whose file is missing fails.
const claudeFakeCapabilities = `
dir=$FAKE_CLAUDE_CAPABILITIES
for arg in "$@"; do
  if [ "$arg" = "--help" ]; then exec cat "$dir/help.txt"; fi
done
model=
previous=
for arg in "$@"; do
  if [ "$previous" = "--model" ]; then model=$arg; fi
  previous=$arg
done
case "$previous" in
/effort) exec cat "$dir/effort.json" ;;
/model)
  if [ -n "$model" ]; then exec cat "$dir/model-$model.json"; fi
  exec cat "$dir/model.json" ;;
esac
exit 2
`

// claudeEffortUsage is the /effort usage Claude Code prints when Ultracode is
// available.
const claudeEffortUsage = "Usage: /effort <low|medium|high|xhigh|max|ultracode|auto>"

func TestClaudeParseModelCatalogResultReturnsEverySelection(t *testing.T) {
	result := "Current model: `Opus 4.8 (1M context) (default)`\n" +
		"Usage: /model <name>. Available: sonnet, opus, haiku, fable, best, " +
		"sonnet[1m], opus[1m], fable[1m], opusplan, default, or a full model ID."

	caps, err := claudeCapabilities(t, map[string]string{"model.json": claudeCommandResult(t, result)})
	if err != nil {
		t.Fatal(err)
	}
	if caps.Source != service.CapabilitySourceLive || caps.Models[0].Label != "Auto · Opus 4.8 (1M context)" {
		t.Fatalf("default model = %+v (source %q)", caps.Models[0], caps.Source)
	}
	want := []string{
		"sonnet", "opus", "haiku", "fable", "best",
		"sonnet[1m]", "opus[1m]", "fable[1m]", "opusplan",
	}
	var selections []string
	for _, model := range caps.Models[1:] {
		selections = append(selections, model.ID)
	}
	if !slices.Equal(selections, want) {
		t.Fatalf("selections = %#v, want %#v", selections, want)
	}
}

func TestClaudeCurrentModelLabelStripsInlineCodeFormatting(t *testing.T) {
	tests := []struct {
		name   string
		result string
		want   string
	}{
		{
			name:   "default marker inside backticks",
			result: "Current model: `Opus 5 (1M context) (default)`",
			want:   "Opus 5 (1M context)",
		},
		{
			name:   "explicit selection",
			result: "Current model: `Sonnet 5`",
			want:   "Sonnet 5",
		},
		{
			name:   "default marker outside backticks",
			result: "Current model: `Haiku 4.5` (default)",
			want:   "Haiku 4.5",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			caps, err := claudeCapabilities(t, map[string]string{
				"model.json": claudeCommandResult(t, test.result+"\nAvailable: opus."),
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := caps.Models[0].Label; got != "Auto · "+test.want {
				t.Fatalf("default model label = %q, want the label %q", got, test.want)
			}
		})
	}
}

func TestClaudeParseEffortCommandOptionsIncludesUltracode(t *testing.T) {
	// Opus 5 takes every effort level, so its choices are exactly the ones
	// /effort lists.
	caps, err := claudeCapabilities(t, map[string]string{
		"model.json":  claudeCommandResult(t, "Current model: Opus 5\nAvailable: opus."),
		"effort.json": claudeCommandResult(t, claudeEffortUsage),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"", "low", "medium", "high", "xhigh", "max", "ultracode"}
	values := make([]string, 0, len(caps.Models[0].ReasoningEfforts))
	for _, option := range caps.Models[0].ReasoningEfforts {
		values = append(values, option.Value)
	}
	if !slices.Equal(values, want) {
		t.Fatalf("effort values = %v, want %v", values, want)
	}
}

func TestClaudeBuildCapabilitiesUsesResolvedVersionedLabels(t *testing.T) {
	caps, err := claudeCapabilities(t, map[string]string{
		"model.json":          claudeCommandResult(t, "Current model: Opus 4.8 (1M context) (default)\nAvailable: fable, opus, opus[1m]."),
		"model-fable.json":    claudeCommandResult(t, "Current model: Fable 5"),
		"model-opus.json":     claudeCommandResult(t, "Current model: Opus 4.8"),
		"model-opus[1m].json": claudeCommandResult(t, "Current model: Opus 4.8 (1M context)"),
		"effort.json":         claudeCommandResult(t, claudeEffortUsage),
	})
	if err != nil {
		t.Fatal(err)
	}
	if caps.Warning != "" {
		t.Fatalf("warning = %q", caps.Warning)
	}

	if len(caps.Models) != 4 || caps.Models[0].Label != "Auto · Opus 4.8 (1M context)" {
		t.Fatalf("models = %+v", caps.Models)
	}
	if caps.Models[0].ContextWindowTokens != 1_000_000 || caps.Models[3].ContextWindowTokens != 1_000_000 || caps.Models[1].ContextWindowTokens != 1_000_000 {
		t.Fatal("incorrect model windows")
	}
	if caps.Models[1].ID != "fable" || caps.Models[1].Label != "Fable 5" {
		t.Fatalf("fable = %+v", caps.Models[1])
	}
	if got := caps.Models[1].ServiceTiers; len(got) != 0 {
		t.Fatalf("fable speed tiers = %+v", got)
	}
	for _, index := range []int{0, 2, 3} {
		if got := caps.Models[index].ServiceTiers; len(got) != 2 || got[1].Value != "fast" {
			t.Fatalf("model %d speed tiers = %+v", index, got)
		}
	}
	if got := caps.Models[2].ReasoningEfforts; len(got) != 7 || got[5].Value != "max" || got[6].Value != "ultracode" {
		t.Fatalf("reasoning efforts = %+v", got)
	}
	if len(caps.Modes) != 2 || caps.Modes[0].Value != string(service.RunModeDefault) || caps.Modes[1].Value != string(service.RunModePlan) {
		t.Fatalf("modes = %+v", caps.Modes)
	}
}

func TestClaudeBuildCapabilitiesScopesEffortAndUltracodeByModel(t *testing.T) {
	answers := map[string]string{
		"model.json":          claudeCommandResult(t, "Current model: Opus 4.6\nAvailable: opus, sonnet, haiku, opusplan."),
		"model-opus.json":     claudeCommandResult(t, "Current model: Opus 4.8"),
		"model-sonnet.json":   claudeCommandResult(t, "Current model: Sonnet 4.6"),
		"model-haiku.json":    claudeCommandResult(t, "Current model: Haiku 4.5"),
		"model-opusplan.json": claudeCommandResult(t, "Current model: Opus 4.8"),
		"effort.json":         claudeCommandResult(t, claudeEffortUsage),
	}
	caps, err := claudeCapabilities(t, answers)
	if err != nil {
		t.Fatal(err)
	}

	claudeAssertEffortValues(t, caps.Models[0], []string{"", "low", "medium", "high", "max"})
	claudeAssertEffortValues(t, caps.Models[1], []string{"", "low", "medium", "high", "xhigh", "max", "ultracode"})
	claudeAssertEffortValues(t, caps.Models[2], []string{"", "low", "medium", "high", "max"})
	claudeAssertEffortValues(t, caps.Models[3], []string{})
	// opusplan offers only what both of its models accept.
	if caps.Models[4].Label != "Opus 4.8 (Plan) · Sonnet 4.6 (Default)" {
		t.Fatalf("opusplan = %+v", caps.Models[4])
	}
	claudeAssertEffortValues(t, caps.Models[4], []string{"", "low", "medium", "high", "max"})

	// With both models on version 5, opusplan takes every level.
	answers["model-opus.json"] = claudeCommandResult(t, "Current model: Opus 5")
	answers["model-sonnet.json"] = claudeCommandResult(t, "Current model: Sonnet 5")
	caps, err = claudeCapabilities(t, answers)
	if err != nil {
		t.Fatal(err)
	}
	if caps.Models[4].Label != "Opus 5 (Plan) · Sonnet 5 (Default)" {
		t.Fatalf("opusplan = %+v", caps.Models[4])
	}
	claudeAssertEffortValues(t, caps.Models[4], []string{"", "low", "medium", "high", "xhigh", "max", "ultracode"})
}

// When /effort fails, the levels come from `claude --help`. Ultracode listed
// there is offered for a model known to take xhigh, never for one Claude
// cannot identify.
func TestClaudeReasoningOptionsDoNotTrustProviderWideUltracodeForUnknownModel(t *testing.T) {
	caps, err := claudeCapabilities(t, map[string]string{
		"model.json":      claudeCommandResult(t, "Current model: Custom gateway model\nAvailable: opus."),
		"model-opus.json": claudeCommandResult(t, "Current model: Opus 5"),
		"help.txt":        "--effort <level> (low, medium, high, xhigh, max, ultracode)",
	})
	if err != nil {
		t.Fatal(err)
	}
	if caps.Warning != "Claude effort levels could not be read from the CLI" {
		t.Fatalf("warning = %q", caps.Warning)
	}
	values := make([]string, 0, len(caps.Models[0].ReasoningEfforts))
	for _, option := range caps.Models[0].ReasoningEfforts {
		values = append(values, option.Value)
	}
	if slices.Contains(values, "ultracode") {
		t.Fatalf("unknown model efforts = %v, want ultracode omitted", values)
	}
	claudeAssertEffortValues(t, caps.Models[1], []string{"", "low", "medium", "high", "xhigh", "max", "ultracode"})
}

func claudeAssertEffortValues(t *testing.T, model service.ModelCapability, want []string) {
	t.Helper()
	got := make([]string, 0, len(model.ReasoningEfforts))
	for _, option := range model.ReasoningEfforts {
		got = append(got, option.Value)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("model %q reasoning efforts = %v, want %v", model.Label, got, want)
	}
}

// Without the CLI, Claude offers its built-in catalog and effort levels.
func TestClaudeFallbackCapabilitiesKeepCompleteVersionedCatalog(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	caps, err := provider.Capabilities(context.Background(), service.CapabilityRequest{})
	if err == nil {
		t.Fatal("capabilities without the CLI reported no error")
	}
	if caps.Source != service.CapabilitySourceFallback || len(caps.Models) != 10 {
		t.Fatalf("capabilities = %+v", caps)
	}
	want := map[string]string{
		"fable":    "Fable 5",
		"opus":     "Opus 5",
		"sonnet":   "Sonnet 5",
		"haiku":    "Haiku 4.5",
		"opus[1m]": "Opus 5 (1M context)",
		"opusplan": "Opus 5 (Plan) · Sonnet 5 (Default)",
	}
	for _, model := range caps.Models {
		if label, ok := want[model.ID]; ok && model.Label != label {
			t.Fatalf("model %q label = %q, want %q", model.ID, model.Label, label)
		}
	}
	claudeAssertEffortValues(t, caps.Models[0], []string{"", "low", "medium", "high", "xhigh", "max"})
}

// claudeCapabilities asks the Claude provider for the host's capabilities,
// with claudeFakeCapabilities as the CLI answering from files, keyed by name
// in answers.
func claudeCapabilities(t *testing.T, answers map[string]string) (service.Capabilities, error) {
	t.Helper()
	dir := t.TempDir()
	for name, answer := range answers {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(answer), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	claudeInstallFakeClaude(t, claudeFakeCapabilities)
	t.Setenv("FAKE_CLAUDE_CAPABILITIES", dir)
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	return provider.Capabilities(context.Background(), service.CapabilityRequest{})
}

// claudeCommandResult returns the JSON a headless slash command such as
// /model prints when it succeeds with result.
func claudeCommandResult(t *testing.T, result string) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{"type": "result", "is_error": false, "result": result})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Claude Code's labels no longer name a model's window, so each model gets
// the window Anthropic publishes for it: 1M from version 5 on and for Opus
// and Sonnet 4.6 and later, 200k before; a label that names its window keeps
// it, and a model Anthropic has not published is unknown.
func TestClaudeModelsGetTheirPublishedContextWindows(t *testing.T) {
	caps, err := claudeCapabilities(t, map[string]string{
		"model.json":         claudeCommandResult(t, "Current model: Sonnet 5.5 (default)\nAvailable: haiku, opus, sonnet, fable, legacy, mystery."),
		"model-haiku.json":   claudeCommandResult(t, "Current model: Haiku 5.5"),
		"model-opus.json":    claudeCommandResult(t, "Current model: Opus 4.5"),
		"model-sonnet.json":  claudeCommandResult(t, "Current model: Sonnet 4.6 (200k context)"),
		"model-fable.json":   claudeCommandResult(t, "Current model: Fable 5.2"),
		"model-legacy.json":  claudeCommandResult(t, "Current model: Haiku 4.5"),
		"model-mystery.json": claudeCommandResult(t, "Current model: Mystery 9"),
		"effort.json":        claudeCommandResult(t, claudeEffortUsage),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"": 1_000_000, "haiku": 1_000_000, "opus": 200_000, "sonnet": 200_000, "fable": 1_000_000, "legacy": 200_000, "mystery": 0}
	for _, model := range caps.Models {
		if model.ContextWindowTokens != want[model.ID] {
			t.Errorf("%q (%s) window = %d, want %d", model.ID, model.Label, model.ContextWindowTokens, want[model.ID])
		}
	}
	if len(caps.Models) != len(want) {
		t.Fatalf("models = %+v", caps.Models)
	}
}
