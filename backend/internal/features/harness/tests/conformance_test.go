package tests

// The conformance suite runs every built-in harness CLI through the same
// contract, so the integrations stay one shape and a new CLI is done when it
// passes. A CLI that does not meet a check yet is listed in knownDivergences
// with the reason; unifying the integrations removes those entries.

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
)

// builtin is one CLI integration compiled into Remote.
type builtin struct {
	pkg   string // the folder under integration/
	build module.FactoryBuilder
}

// builtins lists every CLI integration, in internal/app's registration order.
var builtins = []builtin{
	{"claude", claude.NewFactory},
	{"codex", codex.NewFactory},
	{"minimax", minimax.NewFactory},
	{"kimi", kimi.NewFactory},
	{"antigravity", antigravity.NewFactory},
}

// knownDivergences are checks a CLI does not meet yet, keyed by check and then
// provider ID, with the reason. Unifying the integrations empties this map.
var knownDivergences = map[string]map[service.ProviderID]string{
	"refuses a resume without its account home": {
		service.ProviderKimi: "Run ignores RequireAccountHome and resumes in the shared host home; moving it onto the shared turn runner fixes this",
	},
}

// skipKnown skips the current subtest when provider is a known divergence
// from check, and fails when a listed divergence no longer applies, so the map
// shrinks as the integrations converge.
func skipKnown(t *testing.T, check string, provider service.ProviderID, diverges bool) bool {
	t.Helper()
	reason, listed := knownDivergences[check][provider]
	switch {
	case listed && !diverges:
		t.Fatalf("%s now meets %q; remove it from knownDivergences", provider, check)
	case listed:
		t.Skipf("known divergence: %s", reason)
		return true
	}
	return false
}

var providerIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// testHostEnvironment returns a host environment whose home is a temporary
// folder and whose environment is the test's own.
func testHostEnvironment(t *testing.T) service.HostEnvironment {
	t.Helper()
	return service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ}
}

// profilesByID returns the catalog's provisioning profiles keyed by CLI ID.
// Profiles leaves out CLIs that cannot run in a project, so pairing them with
// descriptors by position would misalign.
func profilesByID(catalog *module.Catalog) map[service.ProviderID]provisioning.Profile {
	profiles := map[service.ProviderID]provisioning.Profile{}
	for _, profile := range catalog.Profiles() {
		profiles[service.ProviderID(profile.ID)] = profile
	}
	return profiles
}

// buildCatalog builds the catalog of every built-in CLI for host.
func buildCatalog(t *testing.T, host service.HostEnvironment) *module.Catalog {
	t.Helper()
	factories := make([]module.Factory, 0, len(builtins))
	for _, b := range builtins {
		factory, err := b.build(host)
		if err != nil {
			t.Fatalf("%s: NewFactory: %v", b.pkg, err)
		}
		factories = append(factories, factory)
	}
	catalog, err := module.NewCatalog(factories...)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

// Every CLI package with a factory is in this suite, so a new CLI cannot skip it.
func TestEveryCLIPackageIsInTheConformanceSuite(t *testing.T) {
	entries, err := os.ReadDir("../integration")
	if err != nil {
		t.Fatal(err)
	}
	var withFactory []string
	for _, entry := range entries {
		if _, err := os.Stat(filepath.Join("../integration", entry.Name(), "factory.go")); err == nil {
			withFactory = append(withFactory, entry.Name())
		}
	}
	var listed []string
	for _, b := range builtins {
		listed = append(listed, b.pkg)
	}
	slices.Sort(withFactory)
	slices.Sort(listed)
	if !slices.Equal(withFactory, listed) {
		t.Fatalf("CLI packages with a factory = %v, conformance suite lists %v", withFactory, listed)
	}
}

// Every descriptor uses a stable ID, a label, at least one execution scope,
// and a known auth mode; exactly one CLI is the default.
func TestDescriptorsFollowTheContract(t *testing.T) {
	catalog := buildCatalog(t, testHostEnvironment(t))
	authModes := []module.AuthMode{module.AuthManagedCode, module.AuthManagedDevice, module.AuthManagedAPIKey, module.AuthExternal, module.AuthNone}
	defaults := 0
	for _, d := range catalog.Descriptors() {
		t.Run(string(d.ID), func(t *testing.T) {
			if !providerIDPattern.MatchString(string(d.ID)) {
				t.Errorf("ID %q is not lowercase letters, digits, and dashes", d.ID)
			}
			if strings.TrimSpace(d.Label) == "" {
				t.Error("missing label")
			}
			if len(d.ExecutionScopes) == 0 {
				t.Error("no execution scope")
			}
			if !slices.Contains(authModes, d.Auth) {
				t.Errorf("unknown auth mode %q", d.Auth)
			}
			if d.Auth != module.AuthNone && strings.TrimSpace(d.AuthInstructions) == "" {
				t.Error("an authenticated CLI tells the user how to sign in")
			}
		})
		if d.Default {
			defaults++
		}
	}
	if defaults != 1 {
		t.Fatalf("%d default CLIs, want exactly one", defaults)
	}
}

// A profile belongs to its CLI, and each call to the factory's profile is a
// fresh copy that callers may change.
func TestProfilesMatchTheirCLIAndAreCopies(t *testing.T) {
	host := testHostEnvironment(t)
	catalog := buildCatalog(t, host)
	first, second := catalog.Profiles(), catalog.Profiles()
	byID := profilesByID(catalog)
	for _, d := range catalog.Descriptors() {
		if !slices.Contains(d.ExecutionScopes, module.ScopeProject) {
			continue
		}
		t.Run(string(d.ID), func(t *testing.T) {
			if _, ok := byID[d.ID]; !ok {
				t.Fatal("project CLI has no profile of its own")
			}
		})
	}
	for index := range first {
		first[index].CLI.Binary = "changed"
		if second[index].CLI.Binary == "changed" {
			t.Fatalf("%s: profiles share state", first[index].ID)
		}
	}
}

// Host files a CLI provisions live under the host environment's folders, never
// at a path fixed when the binary was built.
func TestHostCredentialPathsComeFromTheHostEnvironment(t *testing.T) {
	host := testHostEnvironment(t)
	catalog := buildCatalog(t, host)
	profiles := profilesByID(catalog)
	for _, d := range catalog.Descriptors() {
		profile, ok := profiles[d.ID]
		if !ok {
			continue
		}
		t.Run(string(d.ID), func(t *testing.T) {
			var outside []string
			check := func(path string) {
				if path != "" && !strings.HasPrefix(path, host.Home+string(filepath.Separator)) {
					outside = append(outside, path)
				}
			}
			check(profile.Credentials.HostDir)
			for _, file := range profile.Credentials.Files {
				check(file.HostPath)
			}
			if profile.Credentials.Directory != nil {
				check(profile.Credentials.Directory.HostPath)
			}
			if skipKnown(t, "host paths from the host environment", d.ID, len(outside) > 0) {
				return
			}
			if len(outside) > 0 {
				t.Fatalf("host paths outside the host home: %v", outside)
			}
		})
	}
}

// fakeCLIs puts a fake of every CLI binary first on PATH. Each records that it
// ran and fails. ran reports the fakes started since it was last called, so a
// subtest calls it once before running to start clean.
func fakeCLIs(t *testing.T) (ran func() []string) {
	t.Helper()
	bin, marks := t.TempDir(), t.TempDir()
	for _, name := range []string{"claude", "codex", "kimi", "agy", "codex-minimax", "node", "lxc"} {
		script := "#!/bin/sh\ntouch " + filepath.Join(marks, name) + "\necho 'fake " + name + " failed' >&2\nexit 7\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		entries, _ := os.ReadDir(marks)
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
			_ = os.Remove(filepath.Join(marks, entry.Name()))
		}
		return names
	}
}

// policy answers every permission check with allow or with ErrDenied.
type policy struct{ allow bool }

func (p policy) Require(context.Context, rbac.Check) error {
	if p.allow {
		return nil
	}
	return rbac.ErrDenied
}

// memoryAccounts keeps saved provider accounts in memory.
type memoryAccounts struct {
	mu   sync.Mutex
	sets map[service.ProviderID]auth.AccountSet
}

func (m *memoryAccounts) HarnessAccounts(_ context.Context, id service.ProviderID) (auth.AccountSet, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sets[id].Clone(), nil
}

func (m *memoryAccounts) SaveHarnessAccounts(_ context.Context, id service.ProviderID, set auth.AccountSet) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sets == nil {
		m.sets = map[service.ProviderID]auth.AccountSet{}
	}
	m.sets[id] = set.Clone()
	return nil
}

// memoryAPIKeys keeps API keys in memory.
type memoryAPIKeys struct {
	mu   sync.Mutex
	keys map[service.ProviderID]string
}

func (m *memoryAPIKeys) HarnessAPIKey(_ context.Context, id service.ProviderID) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.keys[id], nil
}

func (m *memoryAPIKeys) SaveHarnessAPIKey(_ context.Context, id service.ProviderID, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.keys == nil {
		m.keys = map[service.ProviderID]string{}
	}
	m.keys[id] = key
	return nil
}

func (m *memoryAPIKeys) DeleteHarnessAPIKey(_ context.Context, id service.ProviderID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.keys, id)
	return nil
}

// buildRuntime builds every built-in CLI's provider with in-memory stores and
// an authorizer that allows or denies every check.
func buildRuntime(t *testing.T, allow bool) *module.Runtime {
	t.Helper()
	return buildRuntimeWithProjects(t, allow, &refusingProjects{t: t})
}

// buildRuntimeWithProjects builds the runtime with projects resolving project
// runs.
func buildRuntimeWithProjects(t *testing.T, allow bool, projects service.ProjectResolver) *module.Runtime {
	t.Helper()
	host := testHostEnvironment(t)
	authorizer := policy{allow: allow}
	runtime, err := buildCatalog(t, host).Build(module.BuildDependencies{
		// No API key is stored, so MiniMax never reaches its API.
		APIKeys:               &memoryAPIKeys{},
		Projects:              projects,
		Accounts:              auth.NewAccountVault(&memoryAccounts{}, authorizer),
		AccountAuthorizer:     authorizer,
		CredentialSyncTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return runtime
}

// Every factory builds a provider that answers to its own ID.
func TestEveryProviderBuildsFromItsFactory(t *testing.T) {
	runtime := buildRuntime(t, true)
	for _, d := range runtime.Descriptors() {
		provider := runtime.Lookup(d.ID)
		if provider == nil {
			t.Errorf("%s: no provider", d.ID)
			continue
		}
		if provider.ID() != d.ID {
			t.Errorf("%s: provider answers to %q", d.ID, provider.ID())
		}
	}
}

// Every provider takes another CLI's history as input to a new turn, with the
// user's request last.
func TestEveryProviderAcceptsHistory(t *testing.T) {
	runtime := buildRuntime(t, true)
	history := conversation.History{ThroughSeq: 2, Records: []conversation.Record{
		{Seq: 1, Kind: "user", Text: "earlier question"},
		{Seq: 2, Kind: "assistant", Text: "earlier answer"},
	}}
	for _, d := range runtime.Descriptors() {
		t.Run(string(d.ID), func(t *testing.T) {
			adapter, ok := runtime.Lookup(d.ID).(service.HistoryInputAdapter)
			if !ok {
				t.Fatal("provider does not take history")
			}
			input, _, err := adapter.HistoryInput(history, "next question")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(input, "earlier answer") || !strings.HasSuffix(strings.TrimSpace(input), "next question") {
				t.Fatalf("history input = %q", input)
			}
		})
	}
}

// A caller who may not use the CLI's account is refused before any CLI starts.
func TestEveryProviderRefusesARunWithoutAccess(t *testing.T) {
	ran := fakeCLIs(t)
	runtime := buildRuntime(t, false)
	for _, d := range runtime.Descriptors() {
		if !slices.Contains(d.ExecutionScopes, module.ScopeHost) {
			continue
		}
		t.Run(string(d.ID), func(t *testing.T) {
			ran()
			ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("member@example.com"))
			err := runtime.Lookup(d.ID).Run(ctx, service.RunRequest{
				Provider: d.ID, ConversationID: "chat", Prompt: "hello", Cwd: t.TempDir(),
			}, func(service.Event) {})
			diverges := !errors.Is(err, rbac.ErrDenied)
			if skipKnown(t, "refuses a run without access", d.ID, diverges) {
				return
			}
			if diverges {
				t.Fatalf("Run = %v, want a permission error", err)
			}
			if started := ran(); len(started) > 0 {
				t.Fatalf("started %v before refusing", started)
			}
		})
	}
}

// With the CLI missing, a provider answers capabilities with its conservative
// fallback catalog and a warning, and returns the reason as the error so the
// capability cache retries sooner.
func TestCapabilitiesFallBackWhenTheCLIIsMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	runtime := buildRuntime(t, true)
	for _, d := range runtime.Descriptors() {
		t.Run(string(d.ID), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			caps, err := runtime.Lookup(d.ID).Capabilities(ctx, service.CapabilityRequest{})
			diverges := err == nil || caps.Source != service.CapabilitySourceFallback || len(caps.Models) == 0 ||
				strings.TrimSpace(caps.Warning) == ""
			if skipKnown(t, "falls back when the CLI is missing", d.ID, diverges) {
				return
			}
			if diverges {
				t.Fatalf("Capabilities: source %q, %d models, warning %q, error %v; want the fallback catalog, a warning, and the reason",
					caps.Source, len(caps.Models), caps.Warning, err)
			}
			if caps.Provider != d.ID {
				t.Fatalf("capabilities for %q", caps.Provider)
			}
		})
	}
}

// refusingProjects fails the test when a run reaches project preparation.
type refusingProjects struct{ t *testing.T }

func (p *refusingProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	p.t.Error("a refused run resolved its project")
	return service.Project{}, errors.New("unexpected project lookup")
}

func (p *refusingProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	p.t.Error("a refused run started its project")
	return service.Project{}, errors.New("unexpected project start")
}

func (p *refusingProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	p.t.Error("a refused run read its project's secrets")
	return nil, errors.New("unexpected secret read")
}

// A project run the caller may not make is refused before its container is
// prepared.
func TestEveryProviderRefusesAProjectRunBeforePreparingIt(t *testing.T) {
	ran := fakeCLIs(t)
	runtime := buildRuntime(t, false)
	for _, d := range runtime.Descriptors() {
		if !slices.Contains(d.ExecutionScopes, module.ScopeProject) {
			continue
		}
		t.Run(string(d.ID), func(t *testing.T) {
			ran()
			ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("member@example.com"))
			err := runtime.Lookup(d.ID).Run(ctx, service.RunRequest{
				Provider: d.ID, ConversationID: "chat", ProjectID: "project", Prompt: "hello",
			}, func(service.Event) {})
			diverges := !errors.Is(err, rbac.ErrDenied)
			if skipKnown(t, "refuses a project run before preparing it", d.ID, diverges) {
				return
			}
			if diverges {
				t.Fatalf("Run = %v, want a permission error", err)
			}
			if started := ran(); len(started) > 0 {
				t.Fatalf("started %v before refusing", started)
			}
		})
	}
}

// Every provider takes part in conversation handoffs between CLIs.
func TestEveryProviderSupportsCompaction(t *testing.T) {
	runtime := buildRuntime(t, true)
	for _, d := range runtime.Descriptors() {
		if _, ok := runtime.Lookup(d.ID).(compaction.Integration); !ok {
			t.Errorf("%s does not declare its compaction settings", d.ID)
		}
	}
}

// A host run whose CLI is not installed ends with an error, without hanging.
func TestEveryProviderReportsAMissingCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	runtime := buildRuntime(t, true)
	for _, d := range runtime.Descriptors() {
		if !slices.Contains(d.ExecutionScopes, module.ScopeHost) {
			continue
		}
		t.Run(string(d.ID), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			ctx = rbac.ContextWithActor(ctx, rbac.UserActor("member@example.com"))
			err := runtime.Lookup(d.ID).Run(ctx, service.RunRequest{
				Provider: d.ID, ConversationID: "chat", Prompt: "hello", Cwd: t.TempDir(),
			}, func(service.Event) {})
			if err == nil {
				t.Fatal("Run succeeded without its CLI")
			}
			if ctx.Err() != nil {
				t.Fatalf("Run hung until the deadline: %v", err)
			}
		})
	}
}

// Cancelling the request stops a host run whose CLI does not answer. A known
// divergence is skipped before the run starts, because finding out would mean
// waiting for the CLI to give up.
func TestEveryProviderStopsWhenTheRequestIsCancelled(t *testing.T) {
	bin := t.TempDir()
	for _, name := range []string{"claude", "codex", "kimi", "agy"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexec sleep 60\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	runtime := buildRuntime(t, true)
	for _, d := range runtime.Descriptors() {
		if !slices.Contains(d.ExecutionScopes, module.ScopeHost) {
			continue
		}
		t.Run(string(d.ID), func(t *testing.T) {
			if reason, listed := knownDivergences["stops when the request is cancelled"][d.ID]; listed {
				t.Skipf("known divergence: %s", reason)
			}
			ctx, cancel := context.WithCancel(rbac.ContextWithActor(context.Background(), rbac.UserActor("member@example.com")))
			done := make(chan error, 1)
			go func() {
				done <- runtime.Lookup(d.ID).Run(ctx, service.RunRequest{
					Provider: d.ID, ConversationID: "chat", Prompt: "hello", Cwd: t.TempDir(),
				}, func(service.Event) {})
			}()
			time.Sleep(300 * time.Millisecond)
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("Run kept going after the request was cancelled")
			}
		})
	}
}

// A resume that may only continue inside an isolated account home is refused
// when the run has no such home, here because no saved account exists.
func TestEveryProviderRefusesAResumeWithoutItsAccountHome(t *testing.T) {
	ran := fakeCLIs(t)
	runtime := buildRuntime(t, true)
	for _, d := range runtime.Descriptors() {
		t.Run(string(d.ID), func(t *testing.T) {
			req := service.RunRequest{
				Provider: d.ID, ConversationID: "chat", Prompt: "hello", Cwd: t.TempDir(),
				ResumeID: "11111111-1111-4111-8111-111111111111", RequireAccountHome: true,
			}
			if !slices.Contains(d.ExecutionScopes, module.ScopeHost) {
				req.ProjectID = "project"
			}
			ran()
			ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("member@example.com"))
			err := runtime.Lookup(d.ID).Run(ctx, req, func(service.Event) {})
			diverges := !errors.Is(err, service.ErrUnverifiedSession)
			if skipKnown(t, "refuses a resume without its account home", d.ID, diverges) {
				return
			}
			if diverges {
				t.Fatalf("Run = %v, want an unverified session", err)
			}
			if started := ran(); len(started) > 0 {
				t.Fatalf("started %v before refusing", started)
			}
		})
	}
}
