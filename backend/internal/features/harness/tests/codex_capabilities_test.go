package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestCodexReadAppServerCapabilitiesPaginatesModelCatalog(t *testing.T) {
	requests := codexInstallFakeCatalog(t,
		[]string{
			`[{"id":"first","model":"first","displayName":"First"}]`,
			`[{"id":"second","model":"second","displayName":"Second"}]`,
		},
		`[{"name":"Default","mode":"default"},{"name":"Plan","mode":"plan","model":"gpt-plan","reasoning_effort":"high","futureField":true}]`,
	)
	provider := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{})
	caps, err := provider.Capabilities(context.Background(), service.CapabilityRequest{})
	if err != nil {
		t.Fatal(err)
	}
	// The catalog leads with the Auto choice, then the models of both pages.
	if len(caps.Models) != 3 || caps.Models[1].ID != "first" || caps.Models[2].ID != "second" {
		t.Fatalf("models = %+v", caps.Models)
	}
	if len(caps.Modes) != 2 || caps.Modes[1].Value != string(service.RunModePlan) || caps.Modes[1].Model != "gpt-plan" {
		t.Fatalf("modes = %+v", caps.Modes)
	}

	log, err := os.Open(requests)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	decoder := json.NewDecoder(log)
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

func TestCodexBuildCapabilitiesPreservesPerModelControls(t *testing.T) {
	codexInstallFakeCatalog(t,
		[]string{`[{"id":"gpt-next","model":"gpt-next","displayName":"GPT Next","isDefault":true,` +
			`"contextWindow":272000,"effectiveContextWindowPercent":95,"defaultReasoningEffort":"medium",` +
			`"supportedReasoningEfforts":[{"reasoningEffort":"medium","description":"balanced"}],` +
			`"serviceTiers":[{"id":"priority","name":"Fast","description":"faster"}],` +
			`"inputModalities":["text","image"],"supportsPersonality":true,"multiAgentVersion":"v2",` +
			`"upgrade":"gpt-next-2","futureField":true}]`},
		`[{"name":"Default","mode":"default"},`+
			`{"name":"Plan","mode":"plan","model":"gpt-next","reasoning_effort":"medium","futureField":true}]`,
	)
	provider := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{})

	caps, err := provider.Capabilities(context.Background(), service.CapabilityRequest{})
	if err != nil {
		t.Fatal(err)
	}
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
func TestCodexCapabilitiesWarnWhenContextWindowsAreMissing(t *testing.T) {
	codexInstallFakeCatalog(t, []string{`[{"id":"gpt-test","model":"gpt-test","displayName":"GPT Test"}]`}, `[]`)
	provider := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{})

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

// codexInstallFakeCatalog puts a codex command first on PATH whose app server
// answers model/list with pages, each page after the first requested with the
// cursor "page-N" the page before it returned, and collaborationMode/list
// with modes. `codex debug models` fails. It returns the file the app server
// appends every request line to.
func codexInstallFakeCatalog(t *testing.T, pages []string, modes string) string {
	t.Helper()
	requests := filepath.Join(t.TempDir(), "requests")
	var answers strings.Builder
	for i := len(pages) - 1; i >= 0; i-- {
		next := ""
		if i < len(pages)-1 {
			next = fmt.Sprintf(`,"nextCursor":"page-%d"`, i+2)
		}
		match := `*'"method":"model/list"'*`
		if i > 0 {
			match = fmt.Sprintf(`*'"cursor":"page-%d"'*`, i+1)
		}
		fmt.Fprintf(&answers, "      %s) printf '{\"id\":%%s,\"result\":{\"data\":%%s%%s}}\\n' \"$id\" '%s' '%s' ;;\n", match, pages[i], next)
	}
	script := `#!/bin/sh
case "$1" in
app-server)
  while IFS= read -r line; do
    printf '%s\n' "$line" >> '` + requests + `'
    id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
    [ -n "$id" ] || continue
    case "$line" in
      *'"method":"initialize"'*) printf '{"id":%s,"result":{}}\n' "$id" ;;
` + answers.String() + `      *'"method":"collaborationMode/list"'*) printf '{"id":%s,"result":{"data":%s}}\n' "$id" '` + modes + `' ;;
    esac
  done ;;
*) echo "$1 failed" >&2; exit 1 ;;
esac
`
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return requests
}
