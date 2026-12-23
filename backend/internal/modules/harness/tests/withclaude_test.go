package tests

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/withclaude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// withClaudeFakeLXC records its arguments and answers as Claude Code does
// in print mode: the session's start, then a successful result.
const withClaudeFakeLXC = `#!/bin/sh
dir='@DIR@'
printf '%s\n' "$@" > "$dir/args"
cat > /dev/null
printf '%s\n' '{"type":"system","subtype":"init","session_id":"55f11a31-a788-4c71-8d01-bf9253be7137","model":"m"}'
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"num_turns":1,"session_id":"55f11a31-a788-4c71-8d01-bf9253be7137","result":"hi"}'
`

// withClaudeEnv is one vendor's harness wired to fakes: saved keys, a
// project with a running container and secrets, the vendor's key check
// pointed at a test server that takes every key but "bad-key", and the
// withClaudeFakeLXC on PATH.
type withClaudeEnv struct {
	t        *testing.T
	vendor   vendors.Vendor
	accounts *pairedAccountStore
	projects *pairedProjects
	lxc      string
	checks   []string
}

// withClaudeNewEnv returns the environment of the catalog's first vendor,
// with its key check at a test server and without its model list, which
// would be read from the vendor.
func withClaudeNewEnv(t *testing.T) *withClaudeEnv {
	t.Helper()
	env := &withClaudeEnv{t: t, accounts: &pairedAccountStore{}, projects: &pairedProjects{}, lxc: t.TempDir()}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env.checks = append(env.checks, r.Header.Get("Authorization"))
		if r.Header.Get("Authorization") == "Bearer bad-key" {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	t.Cleanup(server.Close)
	env.vendor = withclaude.Vendors()[0]
	env.vendor.CheckKey = vendors.Bearer(server.URL + "/v1/models")
	env.vendor.Quota = nil
	env.useModelList(nil)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "lxc"), []byte(strings.ReplaceAll(withClaudeFakeLXC, "@DIR@", env.lxc)), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return env
}

// useModelList gives the environment's vendor list as its model list.
func (env *withClaudeEnv) useModelList(list vendors.ModelList) {
	anthropic := *env.vendor.Anthropic
	anthropic.List = list
	env.vendor.Anthropic = &anthropic
}

// runtime builds the vendor's module around the environment's fakes.
func (env *withClaudeEnv) runtime() *module.Runtime {
	env.t.Helper()
	factory, err := withclaude.NewFactoryWithClient(env.vendor, nil)(pairedTestHost())
	if err != nil {
		env.t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		env.t.Fatal(err)
	}
	authorizer := &pairedAuthorizer{}
	runtime, err := catalog.Build(module.BuildDependencies{
		Projects: env.projects, AccountAuthorizer: authorizer, APIKeys: &pairedKeyStore{},
		Accounts: auth.NewAccountVault(env.accounts, authorizer),
		Containers: provisioning.ContainerDependencies{
			CLI: pairedCLIPort{}, Credentials: pairedCredentialPort{}, Workspace: pairedContainerPorts{},
			RuntimeAssets: &pairedRuntimeAssets{}, Lifecycle: pairedContainerPorts{},
		},
	})
	if err != nil {
		env.t.Fatal(err)
	}
	return runtime
}

// launch returns the environment entries and the arguments of the CLI the
// fake lxc last started.
func (env *withClaudeEnv) launch() (map[string]string, []string) {
	env.t.Helper()
	data, err := os.ReadFile(filepath.Join(env.lxc, "args"))
	if err != nil {
		env.t.Fatal(err)
	}
	all := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	separator := slices.Index(all, "--")
	if separator < 0 || separator+1 >= len(all) || all[separator+1] != "claude" {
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

// TestWithClaudeVendorsArePairedHarnesses checks every vendor's module: a
// project-only harness named after the vendor and Claude, paired under
// Claude Code, signing in with the vendor's key, installing Claude Code as
// the Claude harness does, and sharing the family's persistent folder.
func TestWithClaudeVendorsArePairedHarnesses(t *testing.T) {
	homes := map[string]bool{}
	for _, vendor := range withclaude.Vendors() {
		factory, err := withclaude.NewFactory(vendor)(pairedTestHost())
		if err != nil {
			t.Fatalf("%s: %v", vendor.ID, err)
		}
		descriptor := factory.Descriptor()
		if descriptor.ID != service.ProviderID("withclaude-"+vendor.ID) || descriptor.Label != vendor.Label+" (Claude)" ||
			!slices.Equal(descriptor.ExecutionScopes, []module.ExecutionScope{module.ScopeProject}) {
			t.Fatalf("%s: descriptor = %+v", vendor.ID, descriptor)
		}
		if descriptor.Pairing == nil || *descriptor.Pairing != (module.Pairing{Family: "withclaude", FamilyLabel: "Claude Code", Vendor: vendor.Label}) {
			t.Fatalf("%s: pairing = %+v", vendor.ID, descriptor.Pairing)
		}
		if descriptor.Auth != module.AuthManagedAPIKey || descriptor.APIKeyAuth == nil || !strings.HasPrefix(descriptor.APIKeyAuth.CreateURL, "https://") ||
			descriptor.APIKeyAuth.CredentialLabel != vendor.KeyLabel || descriptor.SatisfiesAccessGate {
			t.Fatalf("%s: sign-in = %+v %+v", vendor.ID, descriptor, descriptor.APIKeyAuth)
		}
		catalog, err := module.NewCatalog(factory)
		if err != nil {
			t.Fatal(err)
		}
		profile := catalog.Profiles()[0]
		if profile.CLI.Binary != "claude" || profile.CLI.PackageName != "@anthropic-ai/claude-code" || profile.CLI.ImageLabel != "claude-code" ||
			profile.CLI.Name != vendor.Label+" (Claude)" {
			t.Fatalf("%s: CLI = %+v", vendor.ID, profile.CLI)
		}
		// Every vendor shares one folder, so adding one adds no mount.
		if !slices.Equal(profile.PersistentState, []provisioning.PersistentDirectory{{Device: "withclaude-home", HostDirectory: "withclaude", ContainerPath: "/root/.withclaude"}}) {
			t.Fatalf("%s: persistent state = %+v", vendor.ID, profile.PersistentState)
		}
		if homes[vendor.ID] {
			t.Fatalf("%s: two vendors share an ID", vendor.ID)
		}
		homes[vendor.ID] = true
		if len(vendor.AnthropicModels()) == 0 || !strings.HasPrefix(vendor.Anthropic.BaseURL, "https://") || vendor.CheckKey == nil {
			t.Fatalf("%s: vendor = %+v", vendor.ID, vendor)
		}
	}
}

// TestWithClaudeRunsClaudeCodeAgainstTheVendor checks a run: Claude Code
// starts in the project with the vendor's endpoint, the saved key as a
// bearer token, the vendor's first model when the chat names none of its
// models, that model's context window, and its own home in the family's
// folder; without an effort; with every event naming the vendor's harness;
// and without the project's Anthropic login variables.
func TestWithClaudeRunsClaudeCodeAgainstTheVendor(t *testing.T) {
	env := withClaudeNewEnv(t)
	env.projects.secrets = []service.ProjectSecret{
		{Key: "ANTHROPIC_API_KEY", Value: "sk-ant-project"}, {Key: "CLAUDE_CODE_OAUTH_TOKEN", Value: "oauth-project"}, {Key: "OTHER", Value: "kept"},
	}
	runtime := env.runtime()
	ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com"))
	binding, _ := runtime.AuthBinding(service.ProviderID("withclaude-" + env.vendor.ID))
	if err := binding.SetAPIKeyAccount(ctx, "Work", "", "bad-key"); !errors.Is(err, auth.ErrAPIKeyRejected) {
		t.Fatalf("SetAPIKeyAccount(rejected key) = %v", err)
	}
	if err := binding.SetAPIKeyAccount(ctx, "Work", "", "has space"); !errors.Is(err, auth.ErrAPIKeyRejected) {
		t.Fatalf("SetAPIKeyAccount(malformed key) = %v", err)
	}
	if err := binding.SetAPIKeyAccount(ctx, "Work", "", "vendor-key"); err != nil {
		t.Fatal(err)
	}
	if len(env.checks) != 2 || env.checks[1] != "Bearer vendor-key" {
		t.Fatalf("key checks = %q; want the rejected key, then the saved one, and never the malformed one", env.checks)
	}

	provider := runtime.Lookup(service.ProviderID("withclaude-" + env.vendor.ID))
	for _, requested := range []string{"", "claude-opus-4", env.vendor.AnthropicModels()[1].ID} {
		runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		var events []service.Event
		err := provider.Run(runCtx, service.RunRequest{
			Provider: service.ProviderID("withclaude-" + env.vendor.ID), ProjectID: "project", ConversationID: "chat", Prompt: "hi", Model: requested,
			Preferences: service.RunPreferences{ReasoningEffort: "high"},
		}, func(event service.Event) { events = append(events, event) })
		cancel()
		if err != nil {
			t.Fatalf("Run(%q) = %v", requested, err)
		}
		// A handoff attributes the chat's history to the provider its events
		// name, so none may name Claude's.
		if len(events) == 0 {
			t.Fatalf("Run(%q) emitted no events", requested)
		}
		for _, event := range events {
			if event.Provider != service.ProviderID("withclaude-"+env.vendor.ID) {
				t.Fatalf("Run(%q): event %s names provider %q", requested, event.Type, event.Provider)
			}
		}
		model := env.vendor.AnthropicModels()[0]
		if requested == env.vendor.AnthropicModels()[1].ID {
			model = env.vendor.AnthropicModels()[1]
		}
		variables, args := env.launch()
		want := map[string]string{
			"ANTHROPIC_BASE_URL": env.vendor.Anthropic.BaseURL, "ANTHROPIC_AUTH_TOKEN": "vendor-key",
			"ANTHROPIC_MODEL": model.ID, "ANTHROPIC_DEFAULT_SONNET_MODEL": model.ID, "ANTHROPIC_DEFAULT_OPUS_MODEL": model.ID,
			"CLAUDE_CODE_SUBAGENT_MODEL": model.ID, "ANTHROPIC_DEFAULT_HAIKU_MODEL": env.vendor.Anthropic.FastModel,
			"CLAUDE_CODE_MAX_CONTEXT_TOKENS": "1000000", "CLAUDE_CONFIG_DIR": "/root/.withclaude/" + env.vendor.ID,
			"DISABLE_AUTOUPDATER": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "OTHER": "kept",
		}
		for name, value := range want {
			if variables[name] != value {
				t.Fatalf("Run(%q): %s = %q, want %q", requested, name, variables[name], value)
			}
		}
		for _, name := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN"} {
			if _, ok := variables[name]; ok {
				t.Fatalf("Run(%q) passed %s to the vendor's Claude Code", requested, name)
			}
		}
		if index := slices.Index(args, "--model"); index < 0 || args[index+1] != model.ID || slices.Contains(args, "--effort") {
			t.Fatalf("Run(%q): arguments = %q", requested, args)
		}
	}
}

// TestWithClaudeRunsTheVendorsListedModels checks a vendor with a model
// list: the models offered are the list's, with the catalog's first still
// first, the default, when the list names it; a run may ask for a model
// only the list names, and gets that model's context window; a run that
// names none gets the default; the list is read once, with the saved key,
// for the catalog and both runs; and when it cannot be read, the catalog's
// models are offered and run.
func TestWithClaudeRunsTheVendorsListedModels(t *testing.T) {
	listed := vendors.Model{ID: "anthropic/claude-sonnet-9.1", Label: "Claude Sonnet 9.1", ContextWindow: 500_000, Images: true}
	for _, test := range []struct {
		name    string
		fails   bool
		windows map[string]string
	}{
		{"listed", false, map[string]string{"": "1000000", listed.ID: "500000"}},
		{"unreadable", true, map[string]string{"": "1000000", listed.ID: "1000000"}},
	} {
		env := withClaudeNewEnv(t)
		catalogFirst := env.vendor.AnthropicModels()[0]
		var reads []string
		env.useModelList(func(_ context.Context, _ *http.Client, key string) ([]vendors.Model, error) {
			reads = append(reads, key)
			if test.fails {
				return nil, vendors.ErrUnavailable
			}
			return []vendors.Model{listed, catalogFirst}, nil
		})
		runtime := env.runtime()
		ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com"))
		id := service.ProviderID("withclaude-" + env.vendor.ID)
		binding, _ := runtime.AuthBinding(id)
		if err := binding.SetAPIKeyAccount(ctx, "Work", "", "vendor-key"); err != nil {
			t.Fatal(err)
		}
		caps, err := runtime.Lookup(id).(service.CapabilityProvider).Capabilities(ctx, service.CapabilityRequest{ContainerName: "project"})
		var offered []string
		for _, model := range caps.Models {
			offered = append(offered, model.ID)
		}
		wantOffered := []string{catalogFirst.ID, listed.ID}
		if test.fails {
			wantOffered = nil
			for _, model := range env.vendor.AnthropicModels() {
				wantOffered = append(wantOffered, model.ID)
			}
		}
		if err != nil || !slices.Equal(offered, wantOffered) {
			t.Fatalf("%s: models = %q, %v; want %q", test.name, offered, err, wantOffered)
		}
		for _, requested := range []string{listed.ID, ""} {
			runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := runtime.Lookup(id).Run(runCtx, service.RunRequest{
				Provider: id, ProjectID: "project", ConversationID: "chat", Prompt: "hi", Model: requested,
			}, func(service.Event) {})
			cancel()
			if err != nil {
				t.Fatalf("%s: Run(%q) = %v", test.name, requested, err)
			}
			want := catalogFirst.ID
			if requested != "" && !test.fails {
				want = requested
			}
			variables, _ := env.launch()
			if variables["ANTHROPIC_MODEL"] != want || variables["CLAUDE_CODE_MAX_CONTEXT_TOKENS"] != test.windows[requested] {
				t.Fatalf("%s: Run(%q) ran %q with window %q", test.name, requested, variables["ANTHROPIC_MODEL"], variables["CLAUDE_CODE_MAX_CONTEXT_TOKENS"])
			}
		}
		if !slices.Equal(reads, []string{"vendor-key"}) {
			t.Fatalf("%s: list read with %q, want once with the saved key", test.name, reads)
		}
	}
}

// TestWithClaudeRefusesHostChats checks that a vendor harness runs in
// projects only.
func TestWithClaudeRefusesHostChats(t *testing.T) {
	env := withClaudeNewEnv(t)
	runtime := env.runtime()
	ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com"))
	binding, _ := runtime.AuthBinding(service.ProviderID("withclaude-" + env.vendor.ID))
	if err := binding.SetAPIKeyAccount(ctx, "Work", "", "vendor-key"); err != nil {
		t.Fatal(err)
	}
	err := runtime.Lookup(service.ProviderID("withclaude-"+env.vendor.ID)).Run(ctx, service.RunRequest{
		Provider: service.ProviderID("withclaude-" + env.vendor.ID), ConversationID: "chat", Prompt: "hi", Cwd: t.TempDir(),
	}, func(service.Event) {})
	if !errors.Is(err, withclaude.ErrProjectRequired) {
		t.Fatalf("Run(host) = %v, want ErrProjectRequired", err)
	}
}

// TestWithClaudeKeyChecks checks how a vendor's answer to a key reads: a
// model list read takes 2xx, a message probe also 400, and both reject 401
// and 403; anything else, a redirect included, cannot say.
func TestVendorKeyChecks(t *testing.T) {
	var status int
	var request *http.Request
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		request, body = r, string(data)
		if status == http.StatusFound {
			w.Header().Set("Location", "https://elsewhere.example/")
		}
		w.WriteHeader(status)
	}))
	defer server.Close()
	bearer := vendors.Bearer(server.URL + "/models")
	probe := vendors.Messages(server.URL+"/anthropic/", "fast-model")
	for _, test := range []struct {
		name   string
		check  vendors.Check
		status int
		want   error
	}{
		{"read taken", bearer, http.StatusOK, nil},
		{"read rejected", bearer, http.StatusUnauthorized, auth.ErrAPIKeyRejected},
		{"read forbidden", bearer, http.StatusForbidden, auth.ErrAPIKeyRejected},
		{"read failed", bearer, http.StatusBadRequest, vendors.ErrUnavailable},
		{"read redirected", bearer, http.StatusFound, vendors.ErrUnavailable},
		{"probe refused", probe, http.StatusBadRequest, nil},
		{"probe rejected", probe, http.StatusUnauthorized, auth.ErrAPIKeyRejected},
		{"probe failed", probe, http.StatusInternalServerError, vendors.ErrUnavailable},
	} {
		status = test.status
		err := test.check(context.Background(), nil, "the-key")
		if test.want == nil && err != nil || test.want != nil && !errors.Is(err, test.want) {
			t.Fatalf("%s: check = %v, want %v", test.name, err, test.want)
		}
		if request.Header.Get("Authorization") != "Bearer the-key" {
			t.Fatalf("%s: Authorization = %q", test.name, request.Header.Get("Authorization"))
		}
	}
	if request.Method != http.MethodPost || request.URL.Path != "/anthropic/v1/messages" || request.Header.Get("anthropic-version") == "" ||
		!strings.Contains(body, `"model":"fast-model"`) || !strings.Contains(body, `"messages":[]`) {
		t.Fatalf("probe = %s %s %q", request.Method, request.URL.Path, body)
	}
}
