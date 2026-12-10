package antigravity

import (
	"testing"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestParseCapabilitiesFromCLIOutput(t *testing.T) {
	models := `Available models:
Gemini 3.5 Flash (High)
Gemini 3.5 Flash (Medium)
Gemini 3.1 Pro (High)
Claude Opus 4.6 (Thinking)
`
	help := `
  --effort Reasoning effort (low|medium|high)
  --mode Agent mode (accept-edits, plan)
`
	caps := parseCLIOutputCatalog(models, help)
	if len(caps.Models) != 5 || caps.Models[1].ID != "Gemini 3.5 Flash (High)" || caps.Models[4].ID != "Claude Opus 4.6 (Thinking)" {
		t.Fatalf("models = %+v", caps.Models)
	}
	if got := caps.Models[1].ReasoningEfforts; len(got) != 4 || got[3].Value != "high" {
		t.Fatalf("reasoning efforts = %+v", got)
	}
	if len(caps.Modes) != 2 || caps.Modes[0].Value != string(harness.RunModeDefault) || caps.Modes[1].Value != string(harness.RunModePlan) {
		t.Fatalf("modes = %+v", caps.Modes)
	}
}

func TestModelWindowFollowsStructuredDiscovery(t *testing.T) {
	caps := parseCLIOutputCatalog(`{"models":[{"id":"small","inputTokenLimit":32768},{"id":"large","contextWindow":128000}]}`, "")
	if len(caps.Models) != 3 || caps.Models[0].ContextWindowTokens != 32768 || caps.Models[2].ContextWindowTokens != 128000 {
		t.Fatalf("models: %+v", caps.Models)
	}
}
