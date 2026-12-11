package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestReadAppServerCapabilitiesPaginatesModelCatalog(t *testing.T) {
	responses := bytes.NewBufferString(
		`{"id":1,"result":{}}` + "\n" +
			`{"id":2,"result":{"data":[{"id":"first","model":"first","displayName":"First"}],"nextCursor":"page-2"}}` + "\n" +
			`{"id":3,"result":{"data":[{"name":"Default","mode":"default"},{"name":"Plan","mode":"plan","model":"gpt-plan","reasoning_effort":"high","futureField":true}]}}` + "\n" +
			`{"id":4,"result":{"data":[{"id":"second","model":"second","displayName":"Second"}]}}` + "\n",
	)
	var requests bytes.Buffer
	models, modes, err := readAppServerCapabilities(&requests, responses)
	if err != nil {
		t.Fatal(err)
	}
	if len(models.Data) != 2 || models.Data[0].ID != "first" || models.Data[1].ID != "second" {
		t.Fatalf("models = %+v", models.Data)
	}
	if len(modes.Data) != 2 || modes.Data[1].Mode != string(service.RunModePlan) || modes.Data[1].Model != "gpt-plan" {
		t.Fatalf("modes = %+v", modes.Data)
	}

	decoder := json.NewDecoder(&requests)
	var sent []struct {
		ID     int            `json:"id"`
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	for {
		var request struct {
			ID     int            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if err := decoder.Decode(&request); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatal(err)
		}
		sent = append(sent, request)
	}
	if len(sent) != 5 || sent[1].Method != "initialized" || sent[2].Method != "model/list" || sent[4].Method != "model/list" {
		t.Fatalf("requests = %+v", sent)
	}
	if _, exists := sent[2].Params["cursor"]; exists {
		t.Fatalf("first model request has cursor: %+v", sent[2])
	}
	if sent[4].ID != 4 || sent[4].Params["cursor"] != "page-2" {
		t.Fatalf("second model request = %+v", sent[4])
	}
}

func TestBuildCapabilitiesPreservesPerModelControls(t *testing.T) {
	var models modelListResponse
	models.Data = append(models.Data, modelListItem{
		ID: "gpt-next", Model: "gpt-next", DisplayName: "GPT Next", IsDefault: true, ContextWindow: 272000, EffectiveWindowPct: 95,
		DefaultReasoningEffort: "medium",
		SupportedReasoningEfforts: []reasoningEffortItem{{
			ReasoningEffort: "medium", Description: "balanced",
		}},
		ServiceTiers:    []serviceTierItem{{ID: "priority", Name: "Fast", Description: "faster"}},
		InputModalities: []string{"text", "image"}, SupportsPersonality: true,
		MultiAgentVersion: "v2", Upgrade: "gpt-next-2", Raw: json.RawMessage(`{"futureField":true}`),
	})
	modes := collaborationModeListResponse{}
	modes.Data = append(modes.Data,
		collaborationModeItem{Name: "Default", Mode: string(service.RunModeDefault)},
		collaborationModeItem{
			Name: "Plan", Mode: string(service.RunModePlan), Model: "gpt-next",
			ReasoningEffort: "medium", Raw: json.RawMessage(`{"futureField":true}`),
		},
	)

	caps := buildCapabilities(models, modes)
	if len(caps.Models) != 2 || caps.Models[0].ID != "" || caps.Models[1].ID != "gpt-next" {
		t.Fatalf("models = %+v", caps.Models)
	}
	if caps.Models[0].ContextWindowTokens != 258400 || caps.Models[1].ContextWindowTokens != 258400 {
		t.Fatal("context window missing")
	}
	if got := caps.Models[1].ReasoningEfforts; len(got) != 2 || got[1].Value != "medium" {
		t.Fatalf("reasoning efforts = %+v", got)
	}
	if got := caps.Models[1].ServiceTiers; len(got) != 2 || got[1].Value != "priority" || got[1].Label != "Fast" {
		t.Fatalf("service tiers = %+v", got)
	}
	if got := caps.Models[1]; !got.SupportsPersonality || got.MultiAgentVersion != "v2" || len(got.InputModalities) != 2 || !json.Valid(got.Raw) {
		t.Fatalf("model metadata = %+v", got)
	}
	if len(caps.Modes) != 2 || caps.Modes[0].Value != string(service.RunModeDefault) || caps.Modes[1].Value != string(service.RunModePlan) {
		t.Fatalf("modes = %+v", caps.Modes)
	}
	if caps.Modes[1].Model != "gpt-next" || caps.Modes[1].ReasoningEffort != "medium" || !json.Valid(caps.Modes[1].Raw) {
		t.Fatalf("plan mode metadata = %+v", caps.Modes[1])
	}
}

// When model/list omits context windows and `codex debug models` fails, the
// catalog is still live but warns, so it counts as degraded and is read again
// sooner instead of hiding the missing windows for a day.
func TestCapabilitiesWarnWhenContextWindowsAreMissing(t *testing.T) {
	bin := t.TempDir()
	script := `#!/bin/sh
case "$1" in
app-server)
  while IFS= read -r line; do
    id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
    [ -n "$id" ] || continue
    case "$line" in
      *'"method":"model/list"'*) printf '{"id":%s,"result":{"data":[{"id":"gpt-test","model":"gpt-test","displayName":"GPT Test"}]}}\n' "$id" ;;
      *'"method":"initialize"'*) printf '{"id":%s,"result":{}}\n' "$id" ;;
      *) printf '{"id":%s,"result":{"data":[]}}\n' "$id" ;;
    esac
  done ;;
debug) echo "debug models failed" >&2; exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})

	caps, err := provider.Capabilities(context.Background(), service.CapabilityRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if caps.Source != service.CapabilitySourceLive || len(caps.Models) == 0 ||
		!strings.Contains(caps.Warning, "context windows could not be read") {
		t.Fatalf("capabilities = source %q, %d models, warning %q; want the live catalog with a context-window warning",
			caps.Source, len(caps.Models), caps.Warning)
	}
}
