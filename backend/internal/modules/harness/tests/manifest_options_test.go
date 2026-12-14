package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

func TestCatalogManifestOptions(t *testing.T) {
	catalog := buildCatalog(t, testHostEnvironment(t))
	for _, d := range catalog.Descriptors() {
		t.Run(string(d.ID), func(t *testing.T) {
			if d.Pairing != nil {
				switch d.Pairing.Family {
				case "withclaude":
					if len(d.Options) != 1 || d.Options[0].ID != string(d.ID)+".background_wait_ms" {
						t.Fatalf("paired Claude options = %v", d.Options)
					}
				case "withcodex":
					if len(d.Options) != 1 || d.Options[0].ID != adapter.StandardWebSearch {
						t.Fatalf("paired Codex options = %v", d.Options)
					}
				}
			}
			original, _ := catalog.Descriptor(string(d.ID))
			for i := range d.Options {
				o := &d.Options[i]
				o.ID = "changed"
				if len(o.Choices) > 0 {
					o.Choices[0].Label = "changed"
				}
				if len(o.Default) > 0 {
					o.Default[0] = '!'
				}
				if o.Min != nil {
					*o.Min = -1
				}
			}
			fresh, _ := catalog.Descriptor(string(d.ID))
			if !reflect.DeepEqual(original.Options, fresh.Options) {
				t.Fatal("catalog option metadata mutated")
			}
		})
	}
}

func TestManifestOptionsLaunch(t *testing.T) {
	catalog := buildCatalog(t, testHostEnvironment(t))
	for _, tc := range []struct {
		name      string
		cli       adapter.RemoteHarnessAdapter
		values    string
		operation service.ContextOperation
		want      []string
		absent    []string
	}{
		{"Claude defaults", claude.Adapter{}, "{}", "", nil, []string{"CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=", "--fallback-model", "--max-budget-usd"}},
		{"Claude configured", claude.Adapter{}, `{"claude.background_wait_ms":"1800000","claude.fallback_model":"haiku","limits.max_budget_usd":2.75}`, "", []string{"CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=1800000", "--fallback-model haiku", "--max-budget-usd 2.75"}, nil},
		{"Claude unlimited", claude.Adapter{}, `{"claude.background_wait_ms":"0"}`, "", []string{"CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0"}, nil},
		{"Codex inherit", codex.Adapter{}, "{}", "", nil, []string{"web_search="}},
		{"Codex cached", codex.Adapter{}, `{"tools.web_search":true}`, "", []string{`-c web_search="cached"`}, nil},
		{"Codex disabled", codex.Adapter{}, `{"tools.web_search":false}`, "", []string{`-c web_search="disabled"`}, nil},
		{"Codex compaction", codex.Adapter{}, `{"tools.web_search":true}`, service.CompactContext, []string{`-c web_search="disabled"`}, []string{"cached"}},
		{"Antigravity default", antigravity.Adapter{}, "{}", "", []string{"--print-timeout 240m"}, nil},
		{"Antigravity override", antigravity.Adapter{}, `{"antigravity.print_timeout":"60m"}`, "", []string{"--print-timeout 60m"}, []string{"240m"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := tc.cli.Manifest()
			d, ok := catalog.Descriptor(string(m.ID))
			if !ok || !reflect.DeepEqual(d.Options, m.Options) {
				t.Fatal("catalog missing manifest options")
			}
			var values adapter.OptionValues
			if err := json.Unmarshal([]byte(tc.values), &values); err != nil {
				t.Fatal(err)
			}
			opts, err := d.Options.Resolve(values)
			if err != nil {
				t.Fatal(err)
			}
			run := adapter.Run{Request: service.RunRequest{Provider: m.ID, ContextOperation: tc.operation}, Options: opts}
			spec, err := tc.cli.Launch(run, adapter.LaunchContext{Scope: adapter.ScopeProject})
			if err != nil {
				t.Fatal(err)
			}
			if err := spec.Validate(m, run); err != nil {
				t.Fatal(err)
			}
			result := strings.Join(slices.Concat(spec.Args, spec.Env), " ")
			for _, s := range tc.want {
				if !strings.Contains(result, s) {
					t.Errorf("missing %q in %s", s, result)
				}
			}
			for _, s := range tc.absent {
				if strings.Contains(result, s) {
					t.Errorf("unexpected %q in %s", s, result)
				}
			}
		})
	}
}

func TestManifestOptionsRejectInvalidValues(t *testing.T) {
	catalog := buildCatalog(t, testHostEnvironment(t))
	for _, tc := range []struct{ provider, id, value string }{
		{"claude", "claude.background_wait_ms", `"-1"`},
		{"claude", "claude.fallback_model", `"--settings"`},
		{"claude", adapter.StandardMaxBudgetUSD, "0"},
		{"codex", adapter.StandardWebSearch, `"true"`},
		{"antigravity", "antigravity.print_timeout", `"bad"`},
		{"kimi", "kimi.plan", "true"},
	} {
		d, ok := catalog.Descriptor(tc.provider)
		if !ok {
			t.Fatal(tc.provider)
		}
		if _, err := d.Options.Resolve(adapter.OptionValues{tc.id: json.RawMessage(tc.value)}); !errors.Is(err, adapter.ErrInvalidOption) {
			t.Errorf("%s accepted %s: %v", tc.id, tc.value, err)
		}
	}
}

// globalOptionAdapter turns a validated choice into a fake CLI argument.
type globalOptionAdapter struct{ runnerBridgeAdapter }

func (globalOptionAdapter) Manifest() adapter.Manifest {
	m := runnerBridgeAdapter{}.Manifest()
	m.Options = adapter.OptionSet{{ID: adapter.StandardWebSearch, Label: "Web search", Type: adapter.OptionBool}}
	return m
}

func (globalOptionAdapter) Launch(run adapter.Run, _ adapter.LaunchContext) (adapter.LaunchSpec, error) {
	if enabled, _ := run.Options.Bool(adapter.StandardWebSearch); enabled {
		return adapter.LaunchSpec{Args: []string{"search"}}, nil
	}
	return adapter.LaunchSpec{Args: []string{"default"}}, nil
}

func TestGlobalOptionsReadAtLaunch(t *testing.T) {
	started := runnerInstallFakeCLI(t, `read prompt; echo "text:$1"; echo done`)
	factory, err := runner.NewFactory(globalOptionAdapter{}, service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	var values adapter.OptionValues
	var readErr error
	runtime, err := catalog.Build(module.BuildDependencies{
		AccountAuthorizer: runnerPolicy{allow: true}, CredentialSyncTimeout: time.Second,
		GlobalOptions: func(_ context.Context, id service.ProviderID) (adapter.OptionValues, error) {
			if id != "acme" {
				return nil, errors.New("unexpected harness")
			}
			return values, readErr
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := runtime.Lookup("acme")
	for _, tc := range []struct{ raw, expected string }{{"true", "search"}, {"null", "default"}} {
		values = adapter.OptionValues{adapter.StandardWebSearch: json.RawMessage(tc.raw)}
		events, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"})
		if err != nil || !slices.ContainsFunc(events, func(e service.Event) bool { return e.Text == tc.expected }) {
			t.Fatalf("launch %s: %v %v", tc.raw, events, err)
		}
	}
	if err := os.Remove(started); err != nil {
		t.Fatal(err)
	}
	values = adapter.OptionValues{"unknown": json.RawMessage("true")}
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"}); !errors.Is(err, adapter.ErrInvalidOption) {
		t.Fatalf("invalid settings: %v", err)
	}
	readErr = errors.New("read failed")
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"}); !errors.Is(err, readErr) {
		t.Fatalf("read error: %v", err)
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("CLI launched after settings failure")
	}
}
