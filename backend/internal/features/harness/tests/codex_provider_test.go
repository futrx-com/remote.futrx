package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/process"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// codexRuntimeOptions are the collaborators a test runtime is built with.
// The zero value builds a host-only runtime without saved accounts for the
// host environment codexTestHost reads.
type codexRuntimeOptions struct {
	// host replaces codexTestHost when set.
	host *service.HostEnvironment
	// store keeps saved accounts; nil leaves saved accounts unavailable.
	store auth.AccountStore
	// projects resolves project runs; nil runs everything on the host.
	projects   service.ProjectResolver
	containers provisioning.ContainerDependencies
	// launcher runs login commands; nil runs them as processes.
	launcher auth.Launcher
}

// codexRuntime is the Codex provider and auth binding of one test runtime,
// built the way the application builds them.
type codexRuntime struct {
	provider *codex.Provider
	binding  auth.Binding
}

// codexBuildRuntime builds Codex from its factory with options, allowing every
// account check.
func codexBuildRuntime(t *testing.T, options codexRuntimeOptions) codexRuntime {
	t.Helper()
	host := codexTestHost()
	if options.host != nil {
		host = *options.host
	}
	factory, err := codex.NewFactory(host)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	launcher := options.launcher
	if launcher == nil {
		launcher = process.New(os.Environ)
	}
	var vault *auth.AccountVault
	if options.store != nil {
		vault = auth.NewAccountVault(options.store, codexAllowAccountUse{})
	}
	runtime, err := catalog.Build(module.BuildDependencies{
		Projects:              options.projects,
		Containers:            options.containers,
		Accounts:              vault,
		AccountAuthorizer:     codexAllowAccountUse{},
		CredentialSyncTimeout: 30 * time.Second,
		Launcher:              launcher,
	})
	if err != nil {
		t.Fatal(err)
	}
	provider, ok := runtime.Lookup(service.ProviderCodex).(*codex.Provider)
	if !ok {
		t.Fatalf("Codex provider = %T", runtime.Lookup(service.ProviderCodex))
	}
	binding, ok := runtime.AuthBinding(service.ProviderCodex)
	if !ok {
		t.Fatal("Codex has no auth binding")
	}
	return codexRuntime{provider: provider, binding: binding}
}

// codexNewTestProvider builds the Codex provider without saved accounts.
func codexNewTestProvider(
	t *testing.T,
	projects service.ProjectResolver,
	dependencies provisioning.ContainerDependencies,
) *codex.Provider {
	t.Helper()
	return codexBuildRuntime(t, codexRuntimeOptions{projects: projects, containers: dependencies}).provider
}

func TestCodexFactoryDeclaresCodexHarnessExecutionPolicies(t *testing.T) {
	factory, err := codex.NewFactory(codexTestHost())
	if err != nil {
		t.Fatal(err)
	}
	if !factory.Descriptor().Features.ExecutionPolicies {
		t.Fatal("Codex must expose the approval and sandbox policies supported by its harness")
	}
}

func TestCodexFactoryAttachesSavedAccountsOnlyWithAVault(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	codexInstallFakeCodexUsage(t)
	for _, tc := range []struct {
		name  string
		store auth.AccountStore
	}{
		{"without a vault", nil},
		{"with a vault", &codexMemoryAccountStore{accounts: auth.AccountSet{
			Accounts: []auth.AccountRecord{{ID: "work", Label: "Work", Credential: codexTestCredential("work", "saved")}},
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runtime := codexBuildRuntime(t, codexRuntimeOptions{store: tc.store})
			want := tc.store != nil
			if runtime.binding.AccountsAvailable() != want || (runtime.binding.Snapshot().Accounts != nil) != want {
				t.Fatalf("accounts available = %v, want %v", runtime.binding.AccountsAvailable(), want)
			}
			// The provider reads a saved account's plan only when it shares
			// the binding's accounts; the host is signed out.
			usages := runtime.provider.ReadPlanUsage(context.Background())
			if attached := len(usages) == 1 && usages[0].AccountID == "work"; attached != want {
				t.Fatalf("provider plan usage = %+v, want saved accounts attached %v", usages, want)
			}
		})
	}
}

func TestCodexArgsUseCodexAppServer(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	codexInstallFakeCodex(t, "exit 2")
	record := filepath.Join(t.TempDir(), "args")
	t.Setenv("FAKE_CODEX_ARGS_RECORD", record)
	provider := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{})
	if err := provider.Run(context.Background(), service.RunRequest{
		ConversationID: "chat-1", Cwd: t.TempDir(), Model: "gpt-5.5 [fast]", Prompt: "hello",
	}, nil); err != nil {
		t.Fatal(err)
	}
	args := codexReadRecordedArgs(t, record)

	want := []string{"app-server"}
	if !slices.Equal(args, want) {
		t.Fatalf("args mismatch\n got: %#v\nwant: %#v", args, want)
	}
}

func TestCodexSummaryLaunchConfig(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	// The fake only records how Codex was launched, so the export itself
	// fails and its error is not what this test checks.
	record := filepath.Join(t.TempDir(), "args")
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "codex"), []byte("#!/bin/sh\nprintf '%s\\0' \"$@\" > '"+record+"'\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	provider := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{})
	// A summary compacts an isolated fork of the retained source session.
	_ = provider.Run(context.Background(), service.RunRequest{
		ConversationID: "chat-1", Cwd: t.TempDir(), ContextOperation: service.CompactContext,
		ResumeID: "source-thread", Fork: true,
	}, nil)
	args := codexReadRecordedArgs(t, record)
	want := []string{"app-server", "-c", `model_providers.openai_local_compact.name="OpenAI"`, "-c", `model_providers.openai_local_compact.wire_api="responses"`, "-c", "model_providers.openai_local_compact.requires_openai_auth=true", "-c", `model_providers.openai_local_compact.capabilities.remote_compaction="unsupported"`, "-c", "features.token_budget=false", "-c", "mcp_servers={}", "-c", "features.shell_tool=false", "-c", "features.unified_exec=false", "-c", "features.apps=false", "-c", "features.hooks=false", "-c", "features.multi_agent=false", "-c", `web_search="disabled"`}
	if !slices.Equal(args, want) {
		t.Fatalf("summary launch: %q", args)
	}
}

// A host run strips the server's OpenAI API key and points Codex at
// $HOME/.codex when the server sets no CODEX_HOME.
func TestCodexEnvStripsOpenAIAPIKey(t *testing.T) {
	home := t.TempDir()
	codexInstallFakeCodex(t, "exit 2")
	record := filepath.Join(t.TempDir(), "env")
	host := service.HostEnvironment{Home: home, Environ: func() []string {
		return []string{
			"HOME=" + home,
			"OPENAI_API_KEY=sk-test",
			"PATH=" + os.Getenv("PATH"),
			"FAKE_CODEX_ENV_RECORD=" + record,
		}
	}}
	provider := codexBuildRuntime(t, codexRuntimeOptions{host: &host}).provider
	if err := provider.Run(context.Background(), service.RunRequest{
		ConversationID: "chat-1", Cwd: t.TempDir(), Prompt: "hello",
	}, nil); err != nil {
		t.Fatal(err)
	}
	env := codexReadRecordedEnv(t, record)

	for _, item := range env {
		if strings.HasPrefix(item, "OPENAI_API_KEY=") {
			t.Fatalf("OPENAI_API_KEY leaked into codex env: %#v", env)
		}
	}
	if !slices.Contains(env, "CODEX_HOME="+home+"/.codex") {
		t.Fatalf("CODEX_HOME missing from env: %#v", env)
	}
}

// Reading the host login's plan runs Codex on the host's own Codex home, not
// on the CODEX_HOME the server inherited, and without its OpenAI API key.
func TestCodexAuthEnvForOverridesInheritedCredentialHome(t *testing.T) {
	isolated := t.TempDir()
	codexWriteCodexHostCredential(t, filepath.Join(isolated, "auth.json"), codexTestCredential("host", "token"))
	codexInstallFakeCodex(t, "exit 2")
	record := filepath.Join(t.TempDir(), "env")
	host := service.HostEnvironment{Home: "/root", CodexHome: isolated, Environ: func() []string {
		return []string{
			"HOME=/root",
			"CODEX_HOME=/root/.codex",
			"OPENAI_API_KEY=sk-test",
			"PATH=" + os.Getenv("PATH"),
			"FAKE_CODEX_ENV_RECORD=" + record,
		}
	}}
	provider := codexBuildRuntime(t, codexRuntimeOptions{host: &host}).provider
	if usages := provider.ReadPlanUsage(context.Background()); len(usages) != 1 || usages[0].Err != nil {
		t.Fatalf("host usage = %+v", usages)
	}
	env := codexReadRecordedEnv(t, record)
	if slices.Contains(env, "CODEX_HOME=/root/.codex") || !slices.Contains(env, "CODEX_HOME="+isolated) {
		t.Fatalf("isolated auth env = %#v", env)
	}
	for _, item := range env {
		if strings.HasPrefix(item, "OPENAI_API_KEY=") {
			t.Fatalf("OPENAI_API_KEY leaked into isolated auth env: %#v", env)
		}
	}
}

func TestCodexEnsureHostSubscriptionAuthRejectsAPIKeyAuth(t *testing.T) {
	home := t.TempDir()
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".codex", "auth.json"),
		[]byte(`{"auth_mode":"apikey","OPENAI_API_KEY":"sk-test"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	codexInstallFakeCodex(t, "exit 2")

	provider := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{})
	err := provider.Run(context.Background(), service.RunRequest{ConversationID: "chat-1", Cwd: t.TempDir(), Prompt: "hello"}, nil)
	if !errors.Is(err, codex.ErrCodexAPIKeyAuth) {
		t.Fatalf("expected API key auth to be rejected, got %v", err)
	}
}

func TestCodexContainerCredentialsRejectAPIKeyAuthBeforeProvisioning(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	if err := os.WriteFile(filepath.Join(codexHome, "auth.json"), []byte(`{"auth_mode":"apikey","OPENAI_API_KEY":"sk-test"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	codexInstallFakeContainerAppServer(t)

	credentials := &codexFakeCodexCredentials{}
	project := service.Project{
		ID:            service.ProjectID("project-id"),
		ContainerName: "project",
		Status:        service.ProjectStatusRunning,
	}
	provider := codexNewTestProvider(t, codexFakeCodexProjects{project: project}, codexContainerDependencies(credentials))

	err := provider.Run(context.Background(), service.RunRequest{
		ProjectID: string(project.ID), ConversationID: "chat-1", Prompt: "hello",
	}, nil)
	if !errors.Is(err, codex.ErrCodexAPIKeyAuth) {
		t.Fatalf("prepare project error = %v, want %v", err, codex.ErrCodexAPIKeyAuth)
	}
	if credentials.ensureCalls != 0 {
		t.Fatalf("credentials provisioned despite API-key auth: %d", credentials.ensureCalls)
	}
}

func TestCodexProfileReturnsIndependentProvisioningPolicy(t *testing.T) {
	first := codex.Profile()
	first.Credentials.Files[0].HostPath = "/changed"

	second := codex.Profile()
	if second.ID != "codex" {
		t.Fatalf("profile ID = %q, want codex", second.ID)
	}
	if second.CLI.NPMPackage() != "@openai/codex@"+provisioning.MustCLIVersion("CODEX_CLI_VERSION") {
		t.Fatalf("CLI package = %q", second.CLI.NPMPackage())
	}
	if second.Credentials.Files[0].HostPath != "/root/.codex/auth.json" {
		t.Fatalf("profile mutation escaped clone: %q", second.Credentials.Files[0].HostPath)
	}
}

func TestCodexBuildCmdPassesRuntimeEnvironmentOnHostAndIntoContainer(t *testing.T) {
	runtimeEnv := map[string]string{
		"REMOTE_APPLICATION_API":   "https://remote.test/agent-api/applications",
		"REMOTE_APPLICATION_GRANT": "short-lived-grant",
	}

	t.Setenv("CODEX_HOME", t.TempDir())
	containerArgs := codexInstallFakeContainerAppServer(t)
	codexInstallFakeCodex(t, "exit 2")
	hostEnv := filepath.Join(t.TempDir(), "env")
	t.Setenv("FAKE_CODEX_ENV_RECORD", hostEnv)
	hostProvider := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{})
	hostRequest := service.RunRequest{ConversationID: "chat-1", Cwd: t.TempDir(), RuntimeEnv: runtimeEnv, Prompt: "hello"}
	if err := hostProvider.Run(context.Background(), hostRequest, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(containerArgs); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("host run used a container command: %v", err)
	}
	hostCmdEnv := codexReadRecordedEnv(t, hostEnv)
	for key, value := range runtimeEnv {
		if !slices.Contains(hostCmdEnv, key+"="+value) {
			t.Fatalf("host command env missing %s: %#v", key, hostCmdEnv)
		}
	}

	project := service.Project{
		ID:            service.ProjectID("abcd"),
		ContainerName: "schedule-project",
		Status:        service.ProjectStatusRunning,
	}
	containerProvider := codexNewTestProvider(t,
		codexFakeCodexProjects{
			project: project,
			secrets: []service.ProjectSecret{{
				Key:   "REMOTE_APPLICATION_API",
				Value: "https://attacker.invalid",
			}},
		},
		codexContainerDependencies(nil),
	)
	containerRequest := service.RunRequest{
		ProjectID:      string(project.ID),
		ConversationID: "chat-1",
		RuntimeEnv:     runtimeEnv,
		Prompt:         "hello",
	}
	if err := containerProvider.Run(context.Background(), containerRequest, nil); err != nil {
		t.Fatal(err)
	}
	args := codexReadRecordedArgs(t, containerArgs)
	if separator := slices.Index(args, "--"); separator < 1 || args[separator-1] != project.ContainerName {
		t.Fatalf("container command args = %q, want container %q", args, project.ContainerName)
	}
	for key, value := range runtimeEnv {
		codexRequireCodexArgPair(t, args, "--env", key+"="+value)
	}
	if slices.Contains(args, "REMOTE_APPLICATION_API=https://attacker.invalid") {
		t.Fatal("project secret overrode the backend-issued schedule API")
	}
}

func TestCodexBuildCmdReconcilesContainerEvenWhenCachedStatusIsRunning(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	codexInstallFakeContainerAppServer(t)
	project := service.Project{
		ID:            service.ProjectID("abcd"),
		ContainerName: "recycled-project",
		Status:        service.ProjectStatusRunning,
	}
	startCalls := 0
	provider := codexNewTestProvider(t, codexFakeCodexProjects{project: project, startCalls: &startCalls}, provisioning.ContainerDependencies{})
	req := service.RunRequest{ProjectID: string(project.ID), ConversationID: "chat-1", Prompt: "hello"}

	if err := provider.Run(context.Background(), req, nil); err != nil {
		t.Fatal(err)
	}
	if startCalls != 1 {
		t.Fatalf("Start() calls = %d, want 1", startCalls)
	}
}

// A project container can write any login into its isolated auth.json. Only a
// refreshed login for the selected account may reach the vault, and the
// canonical host login is never changed by the run.
func TestCodexContainerRunKeepsOnlyTheActiveAccountsLogin(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	hostPath := filepath.Join(codexHome, "auth.json")
	codexInstallFakeContainerAppServer(t)
	// The host's codex validates logins; validation refreshes the login
	// through the Codex app server.
	codexInstallFakeCodex(t, "exit 2")
	validatedLog := filepath.Join(t.TempDir(), "validated")
	t.Setenv("FAKE_CODEX_VALIDATED", validatedLog)
	t.Setenv("FAKE_CODEX_REFRESH", "validated-")
	saved := codexTestCredential("personal", "saved")
	codexWriteCodexHostCredential(t, hostPath, saved)
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "personal",
		Accounts:        []auth.AccountRecord{{ID: "personal", Label: "Personal", Credential: saved}},
	}}

	project := service.Project{ID: service.ProjectID("abcd"), ContainerName: "account-project", Status: service.ProjectStatusRunning}
	credentials := &codexFakeCodexCredentials{}
	provider := codexBuildRuntime(t, codexRuntimeOptions{
		store: store, projects: codexFakeCodexProjects{project: project}, containers: codexContainerDependencies(credentials),
	}).provider
	run := func(synced json.RawMessage) {
		t.Helper()
		credentials.synced = synced
		err := provider.Run(context.Background(), service.RunRequest{
			ProjectID: string(project.ID), ConversationID: "chat-1", Prompt: "hello",
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	requireSaved := func(want json.RawMessage) {
		t.Helper()
		accounts := store.saved()
		if len(accounts.Accounts) != 1 || accounts.ActiveAccountID != "personal" ||
			string(accounts.Accounts[0].Credential) != string(want) {
			t.Fatalf("saved accounts = %#v, want credential %s", accounts, want)
		}
	}

	run(codexTestCredential("intruder", "intruder"))
	requireSaved(saved)
	codexRequireCodexHostCredential(t, hostPath, saved)

	// Copying back an API-key login fails the sync, but the login it left
	// on the host is still replaced.
	run(json.RawMessage(`{"auth_mode":"apikey","OPENAI_API_KEY":"sk-test"}`))
	requireSaved(saved)
	codexRequireCodexHostCredential(t, hostPath, saved)
	if validated := codexReadLines(t, validatedLog); len(validated) != 0 {
		t.Fatalf("logins for other accounts were validated: %q", validated)
	}

	rotated := codexTestCredential("personal", "rotated")
	run(rotated)
	want := codexTestCredential("personal", "validated-rotated")
	if validated := codexReadLines(t, validatedLog); len(validated) != 1 || validated[0] != string(rotated) {
		t.Fatalf("validated logins = %q, want the rotated login", validated)
	}
	requireSaved(want)
	// The host holds the active account's login, so it follows the refresh.
	codexRequireCodexHostCredential(t, hostPath, want)
}

// A plan belongs to the account that ran, so the windows a saved-account run
// reports carry that account rather than only the provider.
func TestCodexRunAttributesPlanLimitsToTheAccountThatRan(t *testing.T) {
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	codexInstallFakeContainerAppServerWith(t,
		`{"method":"account/rateLimits/updated","params":{"rateLimits":{"limitId":"codex","primary":{"usedPercent":25,"windowDurationMins":300}}}}`,
	)
	saved := codexTestCredential("personal", "saved")
	codexWriteCodexHostCredential(t, filepath.Join(codexHome, "auth.json"), saved)
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "personal",
		Accounts:        []auth.AccountRecord{{ID: "personal", Label: "Personal", Credential: saved}},
	}}
	project := service.Project{ID: service.ProjectID("abcd"), ContainerName: "account-project", Status: service.ProjectStatusRunning}
	provider := codexBuildRuntime(t, codexRuntimeOptions{
		store: store, projects: codexFakeCodexProjects{project: project}, containers: codexContainerDependencies(&codexFakeCodexCredentials{}),
	}).provider

	var quotas []service.Event
	err := provider.Run(context.Background(), service.RunRequest{
		ProjectID: string(project.ID), ConversationID: "chat-1", Prompt: "hello",
	}, func(event service.Event) {
		if event.Type == service.EventQuotaUpdated {
			quotas = append(quotas, event)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(quotas) != 1 || quotas[0].Provider != service.ProviderCodex || quotas[0].AccountID != "personal" ||
		quotas[0].Quota == nil || *quotas[0].Quota.UsedPercent != 25 {
		t.Fatalf("quota events = %#v; want one reading for the personal account", quotas)
	}
}

func TestCodexAccountRunHomesSeparateChats(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	codexInstallFakeContainerAppServer(t)
	saved := codexTestCredential("personal", "token")
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "personal",
		Accounts:        []auth.AccountRecord{{ID: "personal", Label: "Personal", Credential: saved}},
	}}
	project := service.Project{ID: "project", ContainerName: "account-project", Status: service.ProjectStatusRunning}
	credentials := &codexFakeCodexCredentials{}
	provider := codexBuildRuntime(t, codexRuntimeOptions{
		store: store, projects: codexFakeCodexProjects{project: project}, containers: codexContainerDependencies(credentials),
	}).provider

	first := codexRunAccountHome(t, provider, credentials, service.RunRequest{ConversationID: "chat-one", ProjectID: "project", Prompt: "hello"})
	second := codexRunAccountHome(t, provider, credentials, service.RunRequest{ConversationID: "chat-two", ProjectID: "project", Prompt: "hello"})
	if first.HostDir == second.HostDir || first.ContainerDir == second.ContainerDir {
		t.Fatalf("chat account homes overlap: first %#v, second %#v", first, second)
	}
	codexRequireCodexHostCredential(t, filepath.Join(first.HostDir, "auth.json"), saved)
	codexRequireCodexHostCredential(t, filepath.Join(second.HostDir, "auth.json"), saved)
}

func TestCodexBuildCmdUsesTheSelectedChatsPrivateAccountHome(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	containerArgs := codexInstallFakeContainerAppServer(t)
	project := service.Project{ID: "project", ContainerName: "account-project", Status: service.ProjectStatusRunning}
	store := &codexMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "personal",
		Accounts: []auth.AccountRecord{{
			ID: "personal", Label: "Personal", Credential: codexTestCredential("personal", "token"),
		}},
	}}
	credentials := &codexFakeCodexCredentials{}
	provider := codexBuildRuntime(t, codexRuntimeOptions{
		store: store, projects: codexFakeCodexProjects{project: project}, containers: codexContainerDependencies(credentials),
	}).provider
	req := service.RunRequest{ProjectID: string(project.ID), ConversationID: "chat-one", Prompt: "hello"}

	ensured := codexRunAccountHome(t, provider, credentials, req)
	containerHome := ensured.ContainerDir
	if !strings.HasPrefix(containerHome, "/root/.codex/run-accounts/") ||
		ensured.Files[0].ContainerPath != filepath.Join(containerHome, "auth.json") {
		t.Fatalf("prepared credential spec = %#v", ensured)
	}
	args := codexReadRecordedArgs(t, containerArgs)
	codexRequireCodexArgPair(t, args, "--env", "CODEX_HOME="+containerHome)
	// The container links the shared Codex state into the private account
	// home before it runs Codex there.
	separator := slices.Index(args, "--")
	if separator < 0 {
		t.Fatalf("container command has no command: %#v", args)
	}
	command := args[separator+1:]
	if len(command) < 3 || command[0] != "sh" || command[1] != "-c" ||
		!strings.Contains(command[2], "for name in AGENTS.md config.toml skills; do") ||
		!slices.Equal(command[3:], []string{"remote-codex-account", containerHome, "/root/.codex", "codex", "app-server"}) {
		t.Fatalf("container command does not initialize the private account home: %#v", command)
	}
}

// codexInstallFakeContainerAppServer puts an lxc command first on PATH that
// completes one Codex app-server turn. It returns the file in which each call
// records its arguments, NUL-separated.
func codexInstallFakeContainerAppServer(t *testing.T) string {
	t.Helper()
	return codexInstallFakeContainerAppServerWith(t)
}

// codexInstallFakeContainerAppServerWith is codexInstallFakeContainerAppServer
// whose turn also sends each notification line before it completes.
func codexInstallFakeContainerAppServerWith(t *testing.T, notifications ...string) string {
	t.Helper()
	binDir := t.TempDir()
	record := filepath.Join(t.TempDir(), "lxc-args")
	var sent strings.Builder
	for _, notification := range notifications {
		sent.WriteString("      printf '%s\\n' '" + notification + "'\n")
	}
	script := `#!/bin/sh
printf '%s\0' "$@" > '` + record + `'
while IFS= read -r line; do
  case "$line" in
    *'"id":1'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"id":2'*) printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"gpt-test"}}' ;;
    *'"id":3'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress","items":[]}}}'
` + sent.String() + `      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed","items":[]}}}'
      exit 0
      ;;
  esac
done
`
	if err := os.WriteFile(filepath.Join(binDir, "lxc"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return record
}

// codexReadRecordedArgs returns the NUL-separated arguments a fake command
// recorded at path.
func codexReadRecordedArgs(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
}

// codexReadRecordedEnv returns the environment a fake command recorded at
// path with env.
func codexReadRecordedEnv(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// codexReadLines returns the lines of the file at path, or none when it does
// not exist.
func codexReadLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

type codexFakeCodexProjects struct {
	project    service.Project
	startCalls *int
	secrets    []service.ProjectSecret
}

func (f codexFakeCodexProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	return f.project, nil
}

func (f codexFakeCodexProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	if f.startCalls != nil {
		(*f.startCalls)++
	}
	return f.project, nil
}

func (f codexFakeCodexProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return f.secrets, nil
}

type codexFakeCodexCLI struct{}

func (codexFakeCodexCLI) Ensure(context.Context, string, provisioning.CLISpec) error { return nil }

type codexFakeCodexCredentials struct {
	ensureCalls int
	ensured     provisioning.CredentialSpec
	// synced, when set, is the login a run copies back from the container
	// over the host credential.
	synced json.RawMessage
}

func (f *codexFakeCodexCredentials) Ensure(_ context.Context, _ string, spec provisioning.CredentialSpec) error {
	f.ensureCalls++
	f.ensured = spec.Clone()
	return nil
}

func (f *codexFakeCodexCredentials) SyncFromContainer(_ context.Context, _ string, spec provisioning.CredentialSpec) error {
	if f.synced == nil {
		return nil
	}
	path := spec.Files[0].HostPath
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, bytes.Clone(f.synced), 0o600)
}

type codexFakeCodexWorkspace struct{}

func (codexFakeCodexWorkspace) EnsureSkillLinks(context.Context, string) error { return nil }

type codexFakeCodexRuntimeAssets struct{}

func (codexFakeCodexRuntimeAssets) Ensure(context.Context, string, []provisioning.RuntimeAsset) error {
	return nil
}

type codexFakeCodexLifecycle struct{}

func (codexFakeCodexLifecycle) EnsureBootAutostart(context.Context, string) error { return nil }

func codexContainerDependencies(credentials *codexFakeCodexCredentials) provisioning.ContainerDependencies {
	if credentials == nil {
		credentials = &codexFakeCodexCredentials{}
	}
	return provisioning.ContainerDependencies{
		CLI:           codexFakeCodexCLI{},
		Credentials:   credentials,
		Workspace:     codexFakeCodexWorkspace{},
		RuntimeAssets: codexFakeCodexRuntimeAssets{},
		Lifecycle:     codexFakeCodexLifecycle{},
	}
}

func codexRequireCodexArgPair(t *testing.T, args []string, first, second string) {
	t.Helper()
	for index := 0; index+1 < len(args); index++ {
		if args[index] == first && args[index+1] == second {
			return
		}
	}
	t.Fatalf("command args missing pair %q %q: %#v", first, second, args)
}

// Codex counts a model's tokens with the encoding tiktoken lists for it, and
// a newer GPT model tiktoken does not list yet with o200k_base; any other
// model is left to the estimate.
func TestCodexCountsGPTModelsWithTheirEncoding(t *testing.T) {
	config := codexNewTestProvider(t, nil, provisioning.ContainerDependencies{}).CompactionConfig()
	for model, want := range map[string]int{"gpt-4o": 16, "openai/gpt-6-luna": 16, "gpt-4": 31} {
		counter := config.Tokenizer(model)
		if counter == nil {
			t.Fatalf("%s has no tokenizer", model)
		}
		if n, err := counter.Count("안녕하세요, 오늘 날씨가 좋네요. 코드를 리뷰해 주세요."); err != nil || n != want {
			t.Errorf("%s counts %d tokens (%v), want %d", model, n, err, want)
		}
	}
	if config.Tokenizer("MiniMax-M3") != nil {
		t.Fatal("a model of another maker was counted with OpenAI's tokenizer")
	}
}
