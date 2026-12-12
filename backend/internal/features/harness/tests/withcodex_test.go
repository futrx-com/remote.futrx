package tests

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/withcodex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// withCodexEnv is one vendor's Codex harness wired to fakes: saved keys, a
// project with a running container and secrets, recorded runtime assets,
// the vendor's key check pointed at a test server that takes every key but
// "bad-key", and the fake app server of minimaxFakeLXC on PATH.
type withCodexEnv struct {
	t        *testing.T
	vendor   vendors.Vendor
	accounts *minimaxAccountStore
	projects *minimaxProjects
	assets   *minimaxRuntimeAssets
	lxc      string
}

// withCodexNewEnv returns the environment of a vendor like DeepSeek's, with
// its key check at a test server.
func withCodexNewEnv(t *testing.T) *withCodexEnv {
	t.Helper()
	env := &withCodexEnv{
		t: t, accounts: &minimaxAccountStore{}, projects: &minimaxProjects{}, assets: &minimaxRuntimeAssets{}, lxc: t.TempDir(),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer bad-key" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(server.Close)
	for _, vendor := range withcodex.Vendors() {
		if vendor.ID == "deepseek" {
			env.vendor = vendor
		}
	}
	env.vendor.CheckKey = vendors.Bearer(server.URL + "/models")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "lxc"), []byte(strings.ReplaceAll(minimaxFakeLXC, "@DIR@", env.lxc)), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return env
}

// id returns the vendor harness's ID.
func (env *withCodexEnv) id() service.ProviderID {
	return service.ProviderID("withcodex-" + env.vendor.ID)
}

// runtime builds the vendor's module around the environment's fakes.
func (env *withCodexEnv) runtime() *module.Runtime {
	env.t.Helper()
	factory, err := withcodex.NewFactoryWithClient(env.vendor, nil)(minimaxTestHost())
	if err != nil {
		env.t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		env.t.Fatal(err)
	}
	authorizer := &minimaxAuthorizer{}
	runtime, err := catalog.Build(module.BuildDependencies{
		Projects: env.projects, AccountAuthorizer: authorizer, APIKeys: &minimaxKeyStore{},
		Accounts: auth.NewAccountVault(env.accounts, authorizer),
		Containers: provisioning.ContainerDependencies{
			CLI: minimaxCLIPort{}, Credentials: minimaxCredentialPort{}, Workspace: minimaxContainerPorts{},
			RuntimeAssets: env.assets, Lifecycle: minimaxContainerPorts{},
		},
	})
	if err != nil {
		env.t.Fatal(err)
	}
	return runtime
}

// launch returns the environment entries and the arguments of the app
// server the fake lxc last started.
func (env *withCodexEnv) launch() (map[string]string, []string) {
	env.t.Helper()
	data, err := os.ReadFile(filepath.Join(env.lxc, "args"))
	if err != nil {
		env.t.Fatal(err)
	}
	all := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	separator := slices.Index(all, "--")
	if separator < 0 || separator+1 >= len(all) || all[separator+1] != "codex" {
		env.t.Fatalf("lxc ran with %q", all)
	}
	variables := map[string]string{}
	for index := 0; index < separator; index++ {
		if all[index] == "--env" && index+1 < separator {
			name, value, _ := strings.Cut(all[index+1], "=")
			variables[name] = value
		}
	}
	return variables, all[separator+2:]
}

// TestWithCodexVendorsArePairedHarnesses checks every vendor's module: a
// project-only harness named after the vendor and Codex, paired under
// Codex, signing in with the vendor's key in its own variable, installing
// Codex as the Codex harness does, and sharing the family's persistent
// folder.
func TestWithCodexVendorsArePairedHarnesses(t *testing.T) {
	for _, vendor := range withcodex.Vendors() {
		factory, err := withcodex.NewFactory(vendor)(minimaxTestHost())
		if err != nil {
			t.Fatalf("%s: %v", vendor.ID, err)
		}
		descriptor := factory.Descriptor()
		if descriptor.ID != service.ProviderID("withcodex-"+vendor.ID) || descriptor.Label != vendor.Label+" (Codex)" ||
			!slices.Equal(descriptor.ExecutionScopes, []module.ExecutionScope{module.ScopeProject}) || !descriptor.Features.ExecutionPolicies {
			t.Fatalf("%s: descriptor = %+v", vendor.ID, descriptor)
		}
		if descriptor.Pairing == nil || *descriptor.Pairing != (module.Pairing{Family: "withcodex", FamilyLabel: "Codex", Vendor: vendor.Label}) {
			t.Fatalf("%s: pairing = %+v", vendor.ID, descriptor.Pairing)
		}
		if descriptor.Auth != module.AuthManagedAPIKey || descriptor.APIKeyAuth == nil || !strings.HasPrefix(descriptor.APIKeyAuth.CreateURL, "https://") ||
			descriptor.APIKeyAuth.CredentialLabel != vendor.KeyLabel {
			t.Fatalf("%s: sign-in = %+v %+v", vendor.ID, descriptor, descriptor.APIKeyAuth)
		}
		catalog, err := module.NewCatalog(factory)
		if err != nil {
			t.Fatal(err)
		}
		profile := catalog.Profiles()[0]
		if profile.CLI.Binary != "codex" || profile.CLI.ImageLabel != "codex" || profile.CLI.Name != vendor.Label+" (Codex)" ||
			!slices.Equal(profile.PersistentState, []provisioning.PersistentDirectory{{Device: "withcodex-home", HostDirectory: "withcodex", ContainerPath: "/root/.withcodex"}}) {
			t.Fatalf("%s: profile = %+v", vendor.ID, profile)
		}
		if vendor.KeyVariable == "" || !strings.HasPrefix(vendor.Responses.BaseURL, "https://") || len(vendor.ResponsesModels()) == 0 || vendor.CheckKey == nil {
			t.Fatalf("%s: vendor = %+v", vendor.ID, vendor)
		}
	}
}

// TestWithCodexRunsCodexAgainstTheVendor checks a run: the app server starts
// in the project with the vendor's model provider, endpoint, and the key in
// the vendor's variable; the vendor's first model when the chat names none
// of its models, with its context window; a model catalog in its own home
// that leaves reasoning to the vendor; no effort; and without the project's
// OpenAI key. A handoff's compaction keeps the vendor's provider.
func TestWithCodexRunsCodexAgainstTheVendor(t *testing.T) {
	env := withCodexNewEnv(t)
	env.projects.secrets = []service.ProjectSecret{{Key: "OPENAI_API_KEY", Value: "sk-openai-project"}, {Key: "OTHER", Value: "kept"}}
	runtime := env.runtime()
	ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com"))
	binding, _ := runtime.AuthBinding(env.id())
	if err := binding.SetAPIKeyAccount(ctx, "Work", "", "bad-key"); !errors.Is(err, auth.ErrAPIKeyRejected) {
		t.Fatalf("SetAPIKeyAccount(rejected key) = %v", err)
	}
	if err := binding.SetAPIKeyAccount(ctx, "Work", "", "vendor-key"); err != nil {
		t.Fatal(err)
	}

	provider := runtime.Lookup(env.id())
	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err := provider.Run(runCtx, service.RunRequest{
		Provider: env.id(), ProjectID: "project", ConversationID: "chat", Prompt: "hi", Model: "gpt-5",
		Preferences: service.RunPreferences{ReasoningEffort: "high"},
	}, func(service.Event) {})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	model := env.vendor.ResponsesModels()[0]
	variables, args := env.launch()
	if variables[env.vendor.KeyVariable] != "vendor-key" || variables["CODEX_HOME"] != "/root/.withcodex/"+env.vendor.ID || variables["OTHER"] != "kept" {
		t.Fatalf("variables = %v", variables)
	}
	if _, ok := variables["OPENAI_API_KEY"]; ok {
		t.Fatal("the project's OpenAI key reached the vendor's Codex")
	}
	providerName := "withcodex-" + env.vendor.ID
	for _, want := range []string{
		`model="` + model.ID + `"`,
		`model_provider="` + providerName + `"`,
		`model_context_window=1000000`,
		`model_catalog_json="/root/.withcodex/` + env.vendor.ID + `/model-catalog.json"`,
		`model_providers.` + providerName + `.base_url="` + env.vendor.Responses.BaseURL + `"`,
		`model_providers.` + providerName + `.env_key="` + env.vendor.KeyVariable + `"`,
		`model_providers.` + providerName + `.wire_api="responses"`,
	} {
		if !slices.Contains(args, want) {
			t.Fatalf("arguments are missing %q: %q", want, args)
		}
	}
	if strings.Contains(strings.Join(args, " "), "vendor-key") {
		t.Fatal("the key is on the command line")
	}

	env.assets.mu.Lock()
	published := slices.Clone(env.assets.published)
	env.assets.mu.Unlock()
	var catalog []byte
	for _, set := range published {
		for _, asset := range set.assets {
			if asset.Path == "/root/.withcodex/"+env.vendor.ID+"/model-catalog.json" {
				catalog = asset.Content
			}
		}
	}
	var decoded struct {
		Models []struct {
			Slug             string          `json:"slug"`
			DefaultReasoning *string         `json:"default_reasoning_level"`
			Levels           json.RawMessage `json:"supported_reasoning_levels"`
		} `json:"models"`
	}
	if err := json.Unmarshal(catalog, &decoded); err != nil || len(decoded.Models) != len(env.vendor.ResponsesModels()) ||
		decoded.Models[0].Slug != model.ID || decoded.Models[0].DefaultReasoning != nil || string(decoded.Models[0].Levels) != "[]" {
		t.Fatalf("published catalog = %s (%v)", catalog, err)
	}
	for _, params := range env.sentParams("turn/start") {
		if strings.Contains(string(params), `"effort"`) && !strings.Contains(string(params), `"effort":null`) {
			t.Fatalf("turn/start sent an effort: %s", params)
		}
	}

	// A handoff's compaction runs the vendor's provider, not OpenAI's.
	_ = provider.Run(runCtx, service.RunRequest{
		Provider: env.id(), ProjectID: "project", ConversationID: "chat", ContextOperation: service.CompactContext, ResumeID: "source", Fork: true,
	}, func(service.Event) {})
	if _, args := env.launch(); !slices.Contains(args, "model_providers."+providerName+`.capabilities.remote_compaction="unsupported"`) ||
		slices.Contains(args, "model_providers.openai_local_compact.requires_openai_auth=true") {
		t.Fatalf("compaction arguments = %q", args)
	}
}

// sentParams returns the params of every request of method the fake app
// server received in the last run.
func (env *withCodexEnv) sentParams(method string) []json.RawMessage {
	env.t.Helper()
	data, err := os.ReadFile(filepath.Join(env.lxc, "requests.jsonl"))
	if err != nil {
		env.t.Fatal(err)
	}
	var params []json.RawMessage
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var message struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal([]byte(line), &message) == nil && message.Method == method {
			params = append(params, message.Params)
		}
	}
	return params
}
