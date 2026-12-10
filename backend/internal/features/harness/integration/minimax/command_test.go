package minimax

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestMiniMaxConfigUsesSelectedModelResponsesAndEnvironmentKey(t *testing.T) {
	args := miniMaxConfigArgs("MiniMax-M2.7")
	for _, want := range []string{
		`model="MiniMax-M2.7"`,
		`model_provider="minimax"`,
		`model_context_window=204800`,
		`model_catalog_json="/root/.minimax/model-catalog.json"`,
		`model_providers.minimax.base_url="https://api.minimax.io/v1"`,
		`model_providers.minimax.env_key="MINIMAX_API_KEY"`,
		`model_providers.minimax.wire_api="responses"`,
	} {
		if !slices.Contains(args, want) {
			t.Fatalf("config args are missing %q: %#v", want, args)
		}
	}
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "MiniMax-M3") || strings.Contains(joined, "experimental_bearer_token") ||
		strings.Contains(joined, "sk-") {
		t.Fatalf("config contains a hardcoded model or credential: %s", joined)
	}
}

func TestSummaryLaunchKeepsMiniMaxProviderConfig(t *testing.T) {
	p := &Provider{}
	args := p.args(service.RunRequest{ContextOperation: service.CompactContext, Model: "MiniMax-M2.7"})
	prefix := append([]string{"app-server"}, miniMaxConfigArgs("MiniMax-M2.7")...)
	if len(args) <= len(prefix) || !slices.Equal(args[:len(prefix)], prefix) || !slices.Contains(args[len(prefix):], "features.shell_tool=false") {
		t.Fatalf("summary launch: %q", args)
	}
}

func TestMiniMaxContextWindowUsesDocumentedFamilyCapabilities(t *testing.T) {
	if got := miniMaxModelContextWindow("MiniMax-M3"); got != 1_000_000 {
		t.Fatalf("M3 context window = %d", got)
	}
	if got := miniMaxModelContextWindow("MiniMax-M2.7"); got != 204_800 {
		t.Fatalf("M2.7 context window = %d", got)
	}
}

func TestProviderRequiresConfiguredMiniMaxAPIKey(t *testing.T) {
	provider := newProvider(
		miniMaxTestPreparer{project: service.PreparedProject{ContainerName: "project-container"}},
		miniMaxTestAPIKeys{},
		miniMaxTestModels{},
		&miniMaxTestRuntimeAssets{},
		"codex",
		newAPIKeyValidator(),
	)
	if _, err := provider.apiKey(); !errors.Is(err, ErrMiniMaxAPIKeyMissing) {
		t.Fatalf("error = %v, want ErrMiniMaxAPIKeyMissing", err)
	}
}

func TestRunRefusesWithoutKeyOrWithAccountHome(t *testing.T) {
	for name, test := range map[string]struct {
		keys apiKeySource
		req  service.RunRequest
		want error
	}{
		"no key source": {nil, service.RunRequest{ProjectID: "project"}, ErrMiniMaxAPIKeyMissing},
		"no key":        {miniMaxTestAPIKeys{}, service.RunRequest{ProjectID: "project"}, ErrMiniMaxAPIKeyMissing},
		"account home":  {miniMaxTestAPIKeys{key: "managed-key"}, service.RunRequest{ProjectID: "project", RequireAccountHome: true}, service.ErrUnverifiedSession},
	} {
		provider := newProvider(
			miniMaxTestPreparer{project: service.PreparedProject{ContainerName: "project-container"}},
			test.keys,
			miniMaxTestModels{models: []string{"MiniMax-M2.7"}},
			&miniMaxTestRuntimeAssets{},
			"codex",
			nil,
		)
		if err := provider.Run(context.Background(), test.req, nil); !errors.Is(err, test.want) {
			t.Fatalf("%s: error = %v, want %v", name, err, test.want)
		}
	}
}

func TestPrepareTargetPublishesLiveCatalogAndPreservesManagedSecret(t *testing.T) {
	runtimeAssets := &miniMaxTestRuntimeAssets{}
	provider := newProvider(
		miniMaxTestPreparer{
			project: service.PreparedProject{
				ContainerName: "project-container",
				Secrets: []service.ProjectSecret{
					{Key: MiniMaxAPIKeyEnvironment, Value: "project-key-must-not-pass"},
					{Key: "OPENAI_API_KEY", Value: "must-not-pass"},
					{Key: "HOME", Value: "/workspace/attacker-home"},
					{Key: "CODEX_HOME", Value: "/workspace/attacker-codex-home"},
				},
			},
		},
		miniMaxTestAPIKeys{key: "managed-key"},
		miniMaxTestModels{},
		runtimeAssets,
		"codex",
		newAPIKeyValidator(),
	)
	modelCatalog := []byte(`{"models":[{"slug":"MiniMax-M2.7"}]}`)
	req := service.RunRequest{
		ProjectID: "project",
		Model:     "MiniMax-M2.7",
		RuntimeEnv: map[string]string{
			MiniMaxAPIKeyEnvironment: "request-key-must-not-pass",
		},
	}
	target, binary, err := provider.prepareTarget(
		context.Background(),
		req,
		"managed-key",
		modelCatalog,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if target.ContainerName() != "project-container" || binary != "codex" {
		t.Fatalf("target = (%q, %q)", target.ContainerName(), binary)
	}
	cmd := provider.command(context.Background(), target, binary, req)
	if runtimeAssets.container != "project-container" || len(runtimeAssets.assets) != 1 ||
		string(runtimeAssets.assets[0].Content) != string(modelCatalog) {
		t.Fatalf("published catalog = (%q, %#v)", runtimeAssets.container, runtimeAssets.assets)
	}
	joined := strings.Join(cmd.Args, " ")
	for _, want := range []string{
		"HOME=/root",
		"CODEX_HOME=/root/.minimax",
		"OPENAI_API_KEY=",
		"MINIMAX_API_KEY=managed-key",
		`model="MiniMax-M2.7"`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("command is missing %q: %#v", want, cmd.Args)
		}
	}
	if strings.Contains(joined, "OPENAI_API_KEY=must-not-pass") ||
		strings.Contains(joined, "MINIMAX_API_KEY=project-key-must-not-pass") ||
		strings.Contains(joined, "MINIMAX_API_KEY=request-key-must-not-pass") ||
		strings.Contains(joined, "/workspace/attacker-home") ||
		strings.Contains(joined, "/workspace/attacker-codex-home") {
		t.Fatalf("untrusted environment escaped into MiniMax command: %#v", cmd.Args)
	}
}

func TestCommandProcessOutlivesRequestCancellation(t *testing.T) {
	binDir := t.TempDir()
	lxcPath := filepath.Join(binDir, "lxc")
	if err := os.WriteFile(lxcPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	provider := newProvider(
		miniMaxTestPreparer{project: service.PreparedProject{ContainerName: "project-container"}},
		miniMaxTestAPIKeys{key: "managed-key"},
		miniMaxTestModels{},
		&miniMaxTestRuntimeAssets{},
		"codex",
		newAPIKeyValidator(),
	)
	ctx, cancel := context.WithCancel(context.Background())
	req := service.RunRequest{ProjectID: "project", Model: "MiniMax-M3"}
	target, binary, err := provider.prepareTarget(
		ctx,
		req,
		"managed-key",
		[]byte(`{"models":[]}`),
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	cmd := provider.command(ctx, target, binary, req)
	cancel()

	if err := cmd.Run(); err != nil {
		t.Fatalf("app-server command did not outlive request cancellation: %v", err)
	}
}

func TestPrepareTargetRequiresRuntimeCatalogProvisioner(t *testing.T) {
	provider := newProvider(
		miniMaxTestPreparer{project: service.PreparedProject{ContainerName: "project-container"}},
		miniMaxTestAPIKeys{key: "managed-key"},
		miniMaxTestModels{},
		nil,
		"codex",
		newAPIKeyValidator(),
	)
	_, _, err := provider.prepareTarget(
		context.Background(),
		service.RunRequest{ProjectID: "project", Model: "MiniMax-M3"},
		"managed-key",
		[]byte(`{"models":[]}`),
		nil,
	)
	if !errors.Is(err, ErrMiniMaxRuntimeUnavailable) {
		t.Fatalf("error = %v, want ErrMiniMaxRuntimeUnavailable", err)
	}
}

type miniMaxTestAPIKeys struct {
	key string
}

func (s miniMaxTestAPIKeys) APIKey() (string, bool) {
	return s.key, s.key != ""
}

func (s miniMaxTestAPIKeys) APIKeyForRun(_ context.Context, id string) (auth.RunAPIKey, bool, error) {
	return auth.RunAPIKey{AccountID: id, Key: s.key}, s.key != "", nil
}

type miniMaxTestPreparer struct {
	project service.PreparedProject
	err     error
}

func (p miniMaxTestPreparer) Prepare(
	context.Context,
	service.ProjectPreparationRequest,
	func(service.Event),
) (service.PreparedProject, error) {
	return p.project, p.err
}

type miniMaxTestRuntimeAssets struct {
	container string
	assets    []provisioning.RuntimeAsset
	err       error
}

func (p *miniMaxTestRuntimeAssets) Ensure(
	_ context.Context,
	container string,
	assets []provisioning.RuntimeAsset,
) error {
	p.container = container
	p.assets = append([]provisioning.RuntimeAsset(nil), assets...)
	return p.err
}

func (miniMaxTestAPIKeys) RequireRunAccess(context.Context, string) error { return nil }
