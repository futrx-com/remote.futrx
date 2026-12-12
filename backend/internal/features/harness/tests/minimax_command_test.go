package tests

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestMinimaxMiniMaxConfigUsesSelectedModelResponsesAndEnvironmentKey(t *testing.T) {
	env := minimaxNewEnv(t)
	if _, err := env.run(context.Background(), service.RunRequest{ProjectID: "project", Model: "MiniMax-M2.7"}, nil); err != nil {
		t.Fatal(err)
	}
	_, _, args := env.launch()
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

func TestMinimaxSummaryLaunchKeepsMiniMaxProviderConfig(t *testing.T) {
	env := minimaxNewEnv(t)
	if _, err := env.run(context.Background(), service.RunRequest{ProjectID: "project", Model: "MiniMax-M2.7"}, nil); err != nil {
		t.Fatal(err)
	}
	_, _, prefix := env.launch()
	// The fake app server has no source session to fork, so the summary run
	// fails once it has launched.
	_, _ = env.run(context.Background(), service.RunRequest{
		ProjectID: "project", ContextOperation: service.CompactContext, Model: "MiniMax-M2.7", ResumeID: "source", Fork: true,
	}, nil)
	_, _, args := env.launch()
	if len(prefix) == 0 || prefix[0] != "app-server" || len(args) <= len(prefix) || !slices.Equal(args[:len(prefix)], prefix) ||
		!slices.Contains(args[len(prefix):], "features.shell_tool=false") {
		t.Fatalf("summary launch: %q", args)
	}
}

func TestMinimaxMiniMaxContextWindowUsesDocumentedFamilyCapabilities(t *testing.T) {
	env := minimaxNewEnv(t)
	env.api.serveModels(minimaxJSON(`{"data":[{"id":"MiniMax-M3","context_window":5000000},{"id":"MiniMax-M2.7","context_window":5000000}]}`))
	caps, err := env.provider().Capabilities(context.Background(), service.CapabilityRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(caps.Models) != 3 || caps.Models[1].ID != "MiniMax-M3" || caps.Models[2].ID != "MiniMax-M2.7" {
		t.Fatalf("models = %#v", caps.Models)
	}
	if got := caps.Models[1].ContextWindowTokens; got != 1_000_000 {
		t.Fatalf("M3 context window = %d", got)
	}
	if got := caps.Models[2].ContextWindowTokens; got != 204_800 {
		t.Fatalf("M2.7 context window = %d", got)
	}
	if _, err := env.run(context.Background(), service.RunRequest{ProjectID: "project", Model: "MiniMax-M3"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, args := env.launch(); !slices.Contains(args, "model_context_window=1000000") {
		t.Fatalf("M3 launch = %q", args)
	}
}

// MiniMax reads plan usage with each saved account's own key, so an account
// without a usable key reports the missing key instead of reaching MiniMax.
func TestMinimaxProviderRequiresConfiguredMiniMaxAPIKey(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = ""
	env.accounts = &minimaxAccountStore{set: auth.AccountSet{
		ActiveAccountID: "empty",
		Accounts:        []auth.AccountRecord{{ID: "empty", Label: "Empty", Credential: json.RawMessage(`""`)}},
	}}
	usage := env.provider().(service.PlanUsageReader).ReadPlanUsage(context.Background())
	if len(usage) != 1 || usage[0].AccountID != "empty" || !errors.Is(usage[0].Err, runner.ErrNoAPIKey) ||
		!strings.Contains(usage[0].Err.Error(), "MiniMax Token Plan subscription key is not configured") {
		t.Fatalf("usage = %#v, want ErrNoAPIKey", usage)
	}
	if calls := env.api.calls(); len(calls) != 0 {
		t.Fatalf("a missing key reached MiniMax: %q", calls)
	}
}

func TestMinimaxRunRefusesWithoutKeyOrWithAccountHome(t *testing.T) {
	for name, test := range map[string]struct {
		keys *minimaxKeyStore
		req  service.RunRequest
		want error
	}{
		"no key store": {nil, service.RunRequest{ProjectID: "project"}, runner.ErrNoAPIKey},
		"no key":       {&minimaxKeyStore{}, service.RunRequest{ProjectID: "project"}, runner.ErrNoAPIKey},
		"account home": {&minimaxKeyStore{key: "sk-cp-managed-key"}, service.RunRequest{ProjectID: "project", RequireAccountHome: true}, harness.ErrUnverifiedSession},
	} {
		env := minimaxNewEnv(t)
		env.keys = test.keys
		if _, err := env.run(context.Background(), test.req, nil); !errors.Is(err, test.want) {
			t.Fatalf("%s: error = %v, want %v", name, err, test.want)
		}
	}
}

func TestMinimaxPrepareTargetPublishesLiveCatalogAndPreservesManagedSecret(t *testing.T) {
	env := minimaxNewEnv(t)
	env.projects.secrets = []service.ProjectSecret{
		{Key: minimax.MiniMaxAPIKeyEnvironment, Value: "project-key-must-not-pass"},
		{Key: "OPENAI_API_KEY", Value: "must-not-pass"},
		{Key: "HOME", Value: "/workspace/attacker-home"},
		{Key: "CODEX_HOME", Value: "/workspace/attacker-codex-home"},
	}
	req := service.RunRequest{
		ProjectID: "project",
		Model:     "MiniMax-M2.7",
		RuntimeEnv: map[string]string{
			minimax.MiniMaxAPIKeyEnvironment: "request-key-must-not-pass",
		},
	}
	if _, err := env.run(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	container, binary, _ := env.launch()
	if container != "project-container" || binary != "codex" {
		t.Fatalf("target = (%q, %q)", container, binary)
	}
	published := env.assets.catalogs()
	if len(published) != 1 || published[0].container != "project-container" || len(published[0].assets) != 1 {
		t.Fatalf("published catalog = %#v", published)
	}
	if catalog := minimaxDecodeCatalog(t, published[0].assets[0].Content); len(catalog.Models) != 1 || catalog.Models[0].Slug != "MiniMax-M2.7" {
		t.Fatalf("published catalog = %#v, want the live model list", catalog)
	}
	joined := strings.Join(env.lxcArgs(), " ")
	for _, want := range []string{
		"HOME=/root",
		"CODEX_HOME=/root/.minimax",
		"MINIMAX_API_KEY=sk-cp-managed-key",
		`model="MiniMax-M2.7"`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("command is missing %q: %#v", want, env.lxcArgs())
		}
	}
	// The command gets only the variables Remote passes, so OPENAI_API_KEY
	// is not set at all.
	if strings.Contains(joined, "OPENAI_API_KEY") ||
		strings.Contains(joined, "MINIMAX_API_KEY=project-key-must-not-pass") ||
		strings.Contains(joined, "MINIMAX_API_KEY=request-key-must-not-pass") ||
		strings.Contains(joined, "/workspace/attacker-home") ||
		strings.Contains(joined, "/workspace/attacker-codex-home") {
		t.Fatalf("untrusted environment escaped into MiniMax command: %#v", env.lxcArgs())
	}
}

// Cancelling a run interrupts its turn through the app server, so the
// app-server process must not be killed with the request's context: the
// fake waits before it confirms the interrupt.
func TestMinimaxCommandProcessOutlivesRequestCancellation(t *testing.T) {
	env := minimaxNewEnv(t)
	env.api.serveModels(minimaxJSON(`{"data":[{"id":"MiniMax-M3"}]}`))
	env.holdTurn()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events, err := env.run(ctx, service.RunRequest{ProjectID: "project", Model: "MiniMax-M3"}, func(event service.Event) {
		if event.Type == service.EventTurnStatus && event.Status == "inProgress" {
			cancel()
		}
	})
	if err != nil {
		t.Fatalf("app-server command did not outlive request cancellation: %v", err)
	}
	if len(events) == 0 || events[len(events)-1].Type != service.EventRunInterrupted || len(env.sent("turn/interrupt")) != 1 {
		t.Fatalf("events = %#v", events)
	}
}

func TestMinimaxPrepareTargetRequiresRuntimeCatalogProvisioner(t *testing.T) {
	env := minimaxNewEnv(t)
	env.api.serveModels(minimaxJSON(`{"data":[{"id":"MiniMax-M3"}]}`))
	env.containers = false
	_, err := env.run(context.Background(), service.RunRequest{ProjectID: "project", Model: "MiniMax-M3"}, nil)
	if !errors.Is(err, runner.ErrAssetsUnavailable) {
		t.Fatalf("error = %v, want ErrAssetsUnavailable", err)
	}
}

// minimaxFakeLXC is an lxc that records its arguments in @DIR@/args and plays
// the Codex app server, logging each line it receives to @DIR@/requests.jsonl.
// It opens thread "thread-1" and completes the turn at once, or, when
// @DIR@/hold exists, leaves the turn running until it is interrupted. It has
// no source session to fork.
const minimaxFakeLXC = `#!/bin/sh
dir='@DIR@'
printf '%s\n' "$@" > "$dir/args"
while IFS= read -r line; do
  printf '%s\n' "$line" >> "$dir/requests.jsonl"
  case "$line" in
    *'"method":"initialize"'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"method":"thread/start"'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"MiniMax"}}' ;;
    *'"method":"thread/fork"'*) printf '%s\n' '{"id":2,"error":{"code":-1,"message":"thread not found"}}' ;;
    *'"method":"turn/start"'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress"}}}'
      if [ -f "$dir/hold" ]; then
        printf '%s\n' '{"method":"turn/started","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"inProgress"}}}'
      else
        printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed"}}}'
      fi
      ;;
    *'"method":"turn/interrupt"'*)
      sleep 0.3
      printf '%s\n' '{"id":4,"result":{}}'
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"interrupted"}}}'
      ;;
  esac
done
`

// minimaxEnv is a MiniMax module wired to fakes: an API key store, optional
// saved API key accounts, a recording authorizer, a project with a running
// container, container ports that record the runtime assets they publish, a
// fake MiniMax API, and the minimaxFakeLXC on PATH. Tests change its fields
// before they build the provider.
type minimaxEnv struct {
	t *testing.T
	// keys is the API key store; nil builds the module without one.
	keys *minimaxKeyStore
	// accounts holds saved API key accounts; nil leaves accounts off.
	accounts   *minimaxAccountStore
	authorizer *minimaxAuthorizer
	projects   *minimaxProjects
	assets     *minimaxRuntimeAssets
	// containers wires the container ports; false leaves them all out.
	containers bool
	api        *minimaxAPI
	// client, when set, sends the module's API requests instead of the fake
	// API's own client.
	client *http.Client
	lxc    string
}

// minimaxKeyStore is an in-memory API key store holding one key.
type minimaxKeyStore struct {
	mu  sync.Mutex
	key string
}

// minimaxAccountStore is an in-memory saved-account store holding one
// provider's account set.
type minimaxAccountStore struct {
	mu  sync.Mutex
	set auth.AccountSet
}

// minimaxAuthorizer records every permission check and denies a check when
// deny, if set, says so; otherwise it allows everything.
type minimaxAuthorizer struct {
	mu     sync.Mutex
	checks []rbac.Check
	deny   func(index int, check rbac.Check) bool
}

// minimaxProjects resolves every project to a running "project-container"
// with secrets.
type minimaxProjects struct {
	secrets []service.ProjectSecret
}

// minimaxRuntimeAssets records each set of runtime assets published.
type minimaxRuntimeAssets struct {
	mu        sync.Mutex
	published []minimaxPublishedAssets
}

// minimaxPublishedAssets is one call to publish runtime assets.
type minimaxPublishedAssets struct {
	container string
	assets    []provisioning.RuntimeAsset
}

// minimaxContainerPorts accepts every CLI, credential, workspace, and
// lifecycle preparation.
type minimaxContainerPorts struct{}

// minimaxCLIPort accepts every CLI installation.
type minimaxCLIPort struct{}

// minimaxCredentialPort accepts every credential seeding and collection.
type minimaxCredentialPort struct{}

// minimaxAPI is a fake MiniMax API. It serves /v1/models and
// /v1/token_plan/remains with replaceable handlers and records each request
// as its path and Authorization header.
type minimaxAPI struct {
	server    *httptest.Server
	mu        sync.Mutex
	models    http.HandlerFunc
	tokenPlan http.HandlerFunc
	requests  []string
}

// minimaxRuntimeCatalog is the part of the published runtime model catalog
// the tests read.
type minimaxRuntimeCatalog struct {
	Models []struct {
		Slug                     string `json:"slug"`
		Priority                 int    `json:"priority"`
		SupportedReasoningLevels []struct {
			Effort string `json:"effort"`
		} `json:"supported_reasoning_levels"`
	} `json:"models"`
}

// minimaxNewEnv returns an environment with the key "sk-cp-managed-key", no
// saved accounts, an authorizer that allows everything, container ports, a
// fake API that lists MiniMax-M2.7, and the fake lxc on PATH.
func minimaxNewEnv(t *testing.T) *minimaxEnv {
	t.Helper()
	env := &minimaxEnv{
		t:          t,
		keys:       &minimaxKeyStore{key: "sk-cp-managed-key"},
		authorizer: &minimaxAuthorizer{},
		projects:   &minimaxProjects{},
		assets:     &minimaxRuntimeAssets{},
		containers: true,
		api:        minimaxNewAPI(t),
		lxc:        t.TempDir(),
	}
	bin := t.TempDir()
	script := strings.ReplaceAll(minimaxFakeLXC, "@DIR@", env.lxc)
	if err := os.WriteFile(filepath.Join(bin, "lxc"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return env
}

// runtime builds the MiniMax module runtime around the environment's fakes.
func (env *minimaxEnv) runtime() *module.Runtime {
	t := env.t
	t.Helper()
	client := env.client
	if client == nil {
		client = env.api.server.Client()
	}
	factory, err := minimax.NewFactoryWithEndpoints(minimax.APIEndpoints{
		Client:       client,
		TokenPlanURL: env.api.server.URL + "/v1/token_plan/remains",
		ModelsURL:    env.api.server.URL + "/v1/models",
	})(minimaxTestHost())
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	deps := module.BuildDependencies{Projects: env.projects, AccountAuthorizer: env.authorizer}
	if env.keys != nil {
		deps.APIKeys = env.keys
	}
	if env.accounts != nil {
		deps.Accounts = auth.NewAccountVault(env.accounts, env.authorizer)
	}
	if env.containers {
		deps.Containers = provisioning.ContainerDependencies{
			CLI:           minimaxCLIPort{},
			Credentials:   minimaxCredentialPort{},
			Workspace:     minimaxContainerPorts{},
			RuntimeAssets: env.assets,
			Lifecycle:     minimaxContainerPorts{},
		}
	}
	runtime, err := catalog.Build(deps)
	if err != nil {
		t.Fatal(err)
	}
	return runtime
}

// provider builds the runtime and returns its MiniMax provider.
func (env *minimaxEnv) provider() service.Provider {
	env.t.Helper()
	provider := env.runtime().Lookup(service.ProviderMiniMax)
	if provider == nil {
		env.t.Fatal("the runtime has no MiniMax provider")
	}
	return provider
}

// run builds the provider and runs req with it, after clearing what the fake
// lxc recorded for earlier runs. It returns the events the run emitted and
// its error; observe, when set, sees each event as it is emitted. A run that
// does not end within ten seconds is cancelled.
func (env *minimaxEnv) run(ctx context.Context, req service.RunRequest, observe func(service.Event)) ([]service.Event, error) {
	env.t.Helper()
	for _, name := range []string{"args", "requests.jsonl"} {
		if err := os.Remove(filepath.Join(env.lxc, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			env.t.Fatal(err)
		}
	}
	provider := env.provider()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var events []service.Event
	err := provider.Run(ctx, req, func(event service.Event) {
		events = append(events, event)
		if observe != nil {
			observe(event)
		}
	})
	return events, err
}

// holdTurn makes the fake app server leave each turn running until it is
// interrupted.
func (env *minimaxEnv) holdTurn() {
	if err := os.WriteFile(filepath.Join(env.lxc, "hold"), nil, 0o600); err != nil {
		env.t.Fatal(err)
	}
}

// lxcArgs returns the arguments the fake lxc ran with in the last run, or nil
// when it did not run.
func (env *minimaxEnv) lxcArgs() []string {
	env.t.Helper()
	data, err := os.ReadFile(filepath.Join(env.lxc, "args"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		env.t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// launch splits the last lxc exec command into the container it ran in, the
// binary it started there, and that binary's arguments.
func (env *minimaxEnv) launch() (container, binary string, args []string) {
	env.t.Helper()
	all := env.lxcArgs()
	i := slices.Index(all, "--")
	if i < 1 || i+1 >= len(all) || all[0] != "exec" {
		env.t.Fatalf("lxc ran with %q", all)
	}
	return all[i-1], all[i+1], all[i+2:]
}

// sent returns the params of every request of method the fake app server
// received in the last run.
func (env *minimaxEnv) sent(method string) []json.RawMessage {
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
		if err := json.Unmarshal([]byte(line), &message); err != nil {
			env.t.Fatalf("decode %q: %v", line, err)
		}
		if message.Method == method {
			params = append(params, message.Params)
		}
	}
	return params
}

// HarnessAPIKey returns the stored key.
func (s *minimaxKeyStore) HarnessAPIKey(context.Context, service.ProviderID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.key, nil
}

// SaveHarnessAPIKey stores key.
func (s *minimaxKeyStore) SaveHarnessAPIKey(_ context.Context, _ service.ProviderID, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.key = key
	return nil
}

// DeleteHarnessAPIKey forgets the stored key.
func (s *minimaxKeyStore) DeleteHarnessAPIKey(context.Context, service.ProviderID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.key = ""
	return nil
}

// HarnessAccounts returns a copy of the stored account set.
func (s *minimaxAccountStore) HarnessAccounts(context.Context, service.ProviderID) (auth.AccountSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.set.Clone(), nil
}

// SaveHarnessAccounts stores set.
func (s *minimaxAccountStore) SaveHarnessAccounts(_ context.Context, _ service.ProviderID, set auth.AccountSet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.set = set.Clone()
	return nil
}

// Require records check and allows it unless deny rejects it.
func (a *minimaxAuthorizer) Require(_ context.Context, check rbac.Check) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checks = append(a.checks, check)
	if a.deny != nil && a.deny(len(a.checks)-1, check) {
		return rbac.ErrDenied
	}
	return nil
}

// recorded returns the checks made so far.
func (a *minimaxAuthorizer) recorded() []rbac.Check {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.checks)
}

// Get returns project id with a running "project-container".
func (p *minimaxProjects) Get(_ context.Context, id service.ProjectID) (service.Project, error) {
	return service.Project{ID: id, ContainerName: "project-container", Status: service.ProjectStatusRunning}, nil
}

// Start returns project id, already running.
func (p *minimaxProjects) Start(ctx context.Context, id service.ProjectID) (service.Project, error) {
	return p.Get(ctx, id)
}

// ListSecrets returns the project's secrets.
func (p *minimaxProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return p.secrets, nil
}

// Ensure records assets as published in container.
func (r *minimaxRuntimeAssets) Ensure(_ context.Context, container string, assets []provisioning.RuntimeAsset) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.published = append(r.published, minimaxPublishedAssets{container: container, assets: slices.Clone(assets)})
	return nil
}

// catalogs returns the publications that include the MiniMax model catalog.
func (r *minimaxRuntimeAssets) catalogs() []minimaxPublishedAssets {
	r.mu.Lock()
	defer r.mu.Unlock()
	var catalogs []minimaxPublishedAssets
	for _, published := range r.published {
		if slices.ContainsFunc(published.assets, func(asset provisioning.RuntimeAsset) bool {
			return asset.Path == minimax.MiniMaxContainerCatalog
		}) {
			catalogs = append(catalogs, published)
		}
	}
	return catalogs
}

// EnsureSkillLinks accepts the workspace skill links.
func (minimaxContainerPorts) EnsureSkillLinks(context.Context, string) error { return nil }

// EnsureBootAutostart accepts the container's boot autostart.
func (minimaxContainerPorts) EnsureBootAutostart(context.Context, string) error { return nil }

// Ensure accepts the CLI installation.
func (minimaxCLIPort) Ensure(context.Context, string, provisioning.CLISpec) error { return nil }

// Ensure accepts the credential seeding.
func (minimaxCredentialPort) Ensure(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

// SyncFromContainer accepts the credential collection.
func (minimaxCredentialPort) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

// minimaxNewAPI starts a fake MiniMax API that lists MiniMax-M2.7 and accepts
// every Token Plan key with no quota rows. It stops when the test ends.
func minimaxNewAPI(t *testing.T) *minimaxAPI {
	t.Helper()
	api := &minimaxAPI{
		models:    minimaxJSON(`{"data":[{"id":"MiniMax-M2.7"}]}`),
		tokenPlan: minimaxJSON(`{"model_remains":[],"base_resp":{"status_code":0}}`),
	}
	api.server = httptest.NewServer(http.HandlerFunc(api.serve))
	t.Cleanup(api.server.Close)
	return api
}

// serve records the request and answers it with the handler for its path.
func (api *minimaxAPI) serve(w http.ResponseWriter, r *http.Request) {
	api.mu.Lock()
	api.requests = append(api.requests, r.URL.Path+" "+r.Header.Get("Authorization"))
	var handler http.HandlerFunc
	switch r.URL.Path {
	case "/v1/models":
		handler = api.models
	case "/v1/token_plan/remains":
		handler = api.tokenPlan
	default:
		handler = http.NotFound
	}
	api.mu.Unlock()
	handler(w, r)
}

// serveModels answers model list requests with handler.
func (api *minimaxAPI) serveModels(handler http.HandlerFunc) {
	api.mu.Lock()
	defer api.mu.Unlock()
	api.models = handler
}

// serveTokenPlan answers Token Plan requests with handler.
func (api *minimaxAPI) serveTokenPlan(handler http.HandlerFunc) {
	api.mu.Lock()
	defer api.mu.Unlock()
	api.tokenPlan = handler
}

// calls returns each request received so far as its path and Authorization
// header.
func (api *minimaxAPI) calls() []string {
	api.mu.Lock()
	defer api.mu.Unlock()
	return slices.Clone(api.requests)
}

// minimaxModelList returns a handler that answers with body as JSON.
func minimaxJSON(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

// minimaxRespond returns a handler that answers with status and body.
func minimaxRespond(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

// minimaxDecodeCatalog decodes a published runtime model catalog.
func minimaxDecodeCatalog(t *testing.T, content []byte) minimaxRuntimeCatalog {
	t.Helper()
	var catalog minimaxRuntimeCatalog
	if err := json.Unmarshal(content, &catalog); err != nil {
		t.Fatal(err)
	}
	return catalog
}

// A handoff gives MiniMax image files only for a model that takes images:
// MiniMax-M3 and later do, the text-only M2 and older do not, and a model
// whose generation cannot be read is assumed to.
func TestMinimaxHandoffsKnowWhichModelsViewImages(t *testing.T) {
	views := minimaxNewEnv(t).provider().(interface{ CompactionConfig() compaction.Config }).CompactionConfig().ViewsImages
	if views == nil {
		t.Fatal("MiniMax declares no image support")
	}
	for model, want := range map[string]bool{
		"MiniMax-M2": false, "MiniMax-M2.7": false, "minimax-m1": false,
		"MiniMax-M3": true, "MiniMax-M3.1-Flash": true, "MiniMax-M4": true, "MiniMax-M": true, "other": true,
	} {
		if got := views(model); got != want {
			t.Errorf("ViewsImages(%q) = %v, want %v", model, got, want)
		}
	}
}
