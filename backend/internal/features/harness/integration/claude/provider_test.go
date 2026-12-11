package claude

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func newTestProvider(
	projects service.ProjectResolver,
	dependencies provisioning.ContainerDependencies,
) *Provider {
	return newTestRuntime(module.BuildDependencies{
		Projects:   projects,
		Containers: dependencies,
	}).Lookup(service.ProviderClaude).(*Provider)
}

func newTestRuntime(dependencies module.BuildDependencies) *module.Runtime {
	factory, err := NewFactory(testHost())
	if err != nil {
		panic(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		panic(err)
	}
	dependencies.CredentialSyncTimeout = 30 * time.Second
	// Without saved accounts a run needs the caller's permission for the host
	// login; these tests run as a caller who has it.
	if dependencies.AccountAuthorizer == nil {
		dependencies.AccountAuthorizer = allowAccountUse{}
	}
	runtime, err := catalog.Build(dependencies)
	if err != nil {
		panic(err)
	}
	return runtime
}

// A nil vault must leave the binding without saved accounts rather than
// attaching a nil *AccountService that reads as available.
func TestFactoryOffersSavedAccountsOnlyWithAVault(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, test := range []struct {
		vault *auth.AccountVault
		want  bool
	}{
		{vault: nil, want: false},
		{vault: auth.NewAccountVault(&memoryAccountStore{}, allowAccountUse{}), want: true},
	} {
		runtime := newTestRuntime(module.BuildDependencies{Accounts: test.vault})
		binding, ok := runtime.AuthBinding(service.ProviderClaude)
		if !ok || binding.AccountsAvailable() != test.want {
			t.Fatalf("vault %v: accounts available = %v, want %v", test.vault != nil, binding.AccountsAvailable(), test.want)
		}
		if provider := runtime.Lookup(service.ProviderClaude).(*Provider); (provider.accounts != nil) != test.want {
			t.Fatalf("vault %v: provider accounts = %v", test.vault != nil, provider.accounts)
		}
	}
}

// A run may leave any Claude login in its isolated account home. Only a login
// for the selected account is validated and saved; another account never
// changes either the vault or the canonical host login.
func TestRunSavesOnlyTheActiveAccountsRefreshedLogin(t *testing.T) {
	installFakeClaude(t, `
case "$1" in
auth)
  printf '%s\n' '{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"max"}' ;;
-p)
  printf '{"claudeAiOauth":{"refreshToken":"%s"},"mcpOAuth":{"server":"kept"}}' "$FAKE_CLAUDE_TOKEN" > "$CLAUDE_CONFIG_DIR/.credentials.json"
  printf '{"oauthAccount":{"accountUuid":"uuid-%s","emailAddress":"%s@example.test"}}' "$FAKE_CLAUDE_ACCOUNT" "$FAKE_CLAUDE_ACCOUNT" > "$CLAUDE_CONFIG_DIR/.claude.json" ;;
esac
`)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	writeHostFiles(t, host,
		`{"claudeAiOauth":{"refreshToken":"saved"}}`,
		`{"oauthAccount":{"accountUuid":"uuid-one","emailAddress":"one@example.test"}}`,
	)
	store := &memoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: testClaudeCredential("saved", "uuid-one", "one@example.test")},
		},
	}}
	provider := newTestRuntime(module.BuildDependencies{
		Accounts: auth.NewAccountVault(store, allowAccountUse{}),
	}).Lookup(service.ProviderClaude).(*Provider)
	run := func(token, account string) {
		t.Helper()
		t.Setenv("FAKE_CLAUDE_TOKEN", token)
		t.Setenv("FAKE_CLAUDE_ACCOUNT", account)
		if err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir(), Prompt: "hello"}, nil); err != nil {
			t.Fatalf("run: %v", err)
		}
	}

	run("refreshed", "one")
	if saved := string(store.accounts.Accounts[0].Credential); !strings.Contains(saved, `"refreshed"`) {
		t.Fatalf("refreshed login for the active account was not saved: %s", saved)
	}

	run("intruder", "other")
	if saved := string(store.accounts.Accounts[0].Credential); !strings.Contains(saved, `"refreshed"`) || strings.Contains(saved, "intruder") {
		t.Fatalf("another account's login changed the vault: %s", saved)
	}
	// The host holds the active account's login, so it follows that login's
	// refresh; another account's login never reaches it.
	credentials := readFile(t, filepath.Join(host, ".credentials.json"))
	config := readFile(t, filepath.Join(host, ".claude.json"))
	if !strings.Contains(credentials, `"refreshed"`) || strings.Contains(credentials, "intruder") ||
		!strings.Contains(config, "uuid-one") {
		t.Fatalf("host login = credentials %s, config %s; want the active account's refreshed login", credentials, config)
	}
}

// A plan belongs to the account that ran: a saved-account run stamps its
// account on the windows the CLI reports, and a host-login run stamps none.
func TestRunAttributesPlanLimitsToTheAccountThatRan(t *testing.T) {
	installFakeClaude(t, `
case "$1" in
auth)
  printf '%s\n' '{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"max"}' ;;
-p)
  printf '%s\n' '{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour","resetsAt":1790000000}}' ;;
esac
`)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	writeHostFiles(t, host,
		`{"claudeAiOauth":{"refreshToken":"saved"}}`,
		`{"oauthAccount":{"accountUuid":"uuid-one","emailAddress":"one@example.test"}}`,
	)
	store := &memoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: testClaudeCredential("saved", "uuid-one", "one@example.test")},
		},
	}}
	for _, test := range []struct {
		name         string
		dependencies module.BuildDependencies
		want         string
	}{
		{"saved account", module.BuildDependencies{Accounts: auth.NewAccountVault(store, allowAccountUse{})}, "one"},
		{"host login", module.BuildDependencies{}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := newTestRuntime(test.dependencies).Lookup(service.ProviderClaude).(*Provider)
			var quotas []service.Event
			err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir(), Prompt: "hello"}, func(event service.Event) {
				if event.Type == service.EventQuotaUpdated {
					quotas = append(quotas, event)
				}
			})
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if len(quotas) != 1 || quotas[0].AccountID != test.want ||
				quotas[0].Quota == nil || quotas[0].Quota.Window != service.QuotaWindowSession {
				t.Fatalf("quota events = %#v; want one session window for account %q", quotas, test.want)
			}
		})
	}
}

func TestAccountRunHomesSeparateChats(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	saved := auth.RunCredential{
		AccountID:  "one",
		Credential: testClaudeCredential("saved", "uuid-one", "one@example.test"),
	}
	first, err := newAccountRun(service.RunRequest{ConversationID: "chat-one", ProjectID: "project"}, saved, testHost())
	if err != nil {
		t.Fatal(err)
	}
	second, err := newAccountRun(service.RunRequest{ConversationID: "chat-two", ProjectID: "project"}, saved, testHost())
	if err != nil {
		t.Fatal(err)
	}
	if first.hostHome == second.hostHome || first.containerHome == second.containerHome {
		t.Fatalf("chat account homes overlap: first %#v, second %#v", first, second)
	}
	for _, run := range []*accountRun{first, second} {
		credential, err := run.hostCredential()
		if err != nil {
			t.Fatal(err)
		}
		if accountIdentity(credential)["account"] != "uuid-one" {
			t.Fatalf("isolated credential = %s", credential)
		}
	}
}

func TestArgsUseDesktopLikeClaudeHeadlessMode(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	args := provider.args(service.RunRequest{Model: "sonnet[1m]", ResumeID: "session-123"})

	want := []string{
		"-p",
		"--output-format", "stream-json",
		"--include-partial-messages",
		"--verbose",
		"--dangerously-skip-permissions",
		"--model", "sonnet[1m]",
		"--resume", "session-123",
	}
	if !slices.Equal(args, want) {
		t.Fatalf("args mismatch\n got: %#v\nwant: %#v", args, want)
	}
	if slices.Contains(args, "--bare") {
		t.Fatal("claude provider must not use --bare for desktop-like behavior")
	}
}

func TestArgsUseNativePlanModeWithoutPermissionBypass(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	args := provider.args(service.RunRequest{Mode: service.RunModePlan})

	modeIndex := slices.Index(args, "--permission-mode")
	if modeIndex < 0 || modeIndex+1 >= len(args) || args[modeIndex+1] != string(service.RunModePlan) {
		t.Fatalf("native Plan mode missing: %#v", args)
	}
	if slices.Contains(args, "--dangerously-skip-permissions") {
		t.Fatalf("Plan mode must not bypass Claude permissions: %#v", args)
	}
}

func TestArgsIncludeReasoningEffort(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	args := provider.args(service.RunRequest{
		Model: "opus",
		Preferences: service.RunPreferences{
			ReasoningEffort: "max",
		},
	})

	effortIndex := slices.Index(args, "--effort")
	if effortIndex < 0 || effortIndex+1 >= len(args) {
		t.Fatalf("missing --effort pair: %#v", args)
	}
	if args[effortIndex+1] != "max" {
		t.Fatalf("--effort = %q, want %q", args[effortIndex+1], "max")
	}
}

func TestArgsEnableUltracodeForRun(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	args := provider.args(service.RunRequest{
		Model: "opus",
		Preferences: service.RunPreferences{
			ReasoningEffort: ultracodeEffort,
		},
	})

	effortIndex := slices.Index(args, "--effort")
	if effortIndex < 0 || effortIndex+1 >= len(args) {
		t.Fatalf("missing --effort pair: %#v", args)
	}
	if args[effortIndex+1] != ultracodeEffort {
		t.Fatalf("--effort = %q, want %q", args[effortIndex+1], ultracodeEffort)
	}
}

func TestArgsIgnoreInvalidReasoningEffort(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	args := provider.args(service.RunRequest{
		Model: "opus",
		Preferences: service.RunPreferences{
			ReasoningEffort: "extreme;invalid",
		},
	})
	if slices.Contains(args, "--effort") {
		t.Fatalf("unexpected --effort for invalid effort: %#v", args)
	}
}

func TestArgsEnableFastModeForRun(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	args := provider.args(service.RunRequest{
		Model: "opus",
		Preferences: service.RunPreferences{
			ServiceTier: service.ServiceTier(fastServiceTier),
		},
	})

	settingsIndex := slices.Index(args, "--settings")
	if settingsIndex < 0 || settingsIndex+1 >= len(args) {
		t.Fatalf("missing --settings pair: %#v", args)
	}
	if args[settingsIndex+1] != `{"fastMode":true}` {
		t.Fatalf("--settings = %q, want fast mode", args[settingsIndex+1])
	}
}

func TestArgsIgnoreUnsupportedServiceTier(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	args := provider.args(service.RunRequest{
		Preferences: service.RunPreferences{ServiceTier: "priority"},
	})
	if slices.Contains(args, "--settings") {
		t.Fatalf("unexpected --settings for unsupported service tier: %#v", args)
	}
}

func TestBuildCmdPassesRuntimeEnvironmentOnHostAndIntoContainer(t *testing.T) {
	runtimeEnv := map[string]string{
		"REMOTE_APPLICATION_API":   "https://remote.test/agent-api/applications",
		"REMOTE_APPLICATION_GRANT": "short-lived-grant",
	}

	hostProvider := newTestProvider(nil, provisioning.ContainerDependencies{})
	hostRequest := service.RunRequest{Cwd: t.TempDir(), RuntimeEnv: runtimeEnv}
	hostCmd, containerName, err := hostProvider.buildCmd(
		context.Background(),
		hostRequest,
		hostProvider.args(hostRequest),
		func(service.Event) {},
	)
	if err != nil {
		t.Fatal(err)
	}
	if containerName != "" {
		t.Fatalf("host command container = %q", containerName)
	}
	for key, value := range runtimeEnv {
		if !slices.Contains(hostCmd.Env, key+"="+value) {
			t.Fatalf("host command env missing %s: %#v", key, hostCmd.Env)
		}
	}

	project := service.Project{
		ID:            service.ProjectID("abcd"),
		ContainerName: "schedule-project",
		Status:        service.ProjectStatusRunning,
	}
	containerProvider := newTestProvider(
		fakeClaudeProjects{
			project: project,
			secrets: []service.ProjectSecret{{
				Key:   "REMOTE_APPLICATION_API",
				Value: "https://attacker.invalid",
			}},
		},
		claudeContainerDependencies(),
	)
	containerRequest := service.RunRequest{
		ProjectID:  string(project.ID),
		RuntimeEnv: runtimeEnv,
	}
	containerCmd, containerName, err := containerProvider.buildCmd(
		context.Background(),
		containerRequest,
		containerProvider.args(containerRequest),
		func(service.Event) {},
	)
	if err != nil {
		t.Fatal(err)
	}
	if containerName != project.ContainerName {
		t.Fatalf("container name = %q, want %q", containerName, project.ContainerName)
	}
	for key, value := range runtimeEnv {
		requireClaudeArgPair(t, containerCmd.Args, "--env", key+"="+value)
	}
	if slices.Contains(containerCmd.Args, "REMOTE_APPLICATION_API=https://attacker.invalid") {
		t.Fatal("project secret overrode the backend-issued schedule API")
	}
}

func TestBuildCmdRejectsPartialContainerDependencies(t *testing.T) {
	project := service.Project{
		ID:            service.ProjectID("abcd"),
		ContainerName: "partial-dependencies",
		Status:        service.ProjectStatusRunning,
	}
	provider := newTestProvider(
		fakeClaudeProjects{project: project},
		provisioning.ContainerDependencies{CLI: fakeClaudeCLI{}},
	)
	req := service.RunRequest{ProjectID: string(project.ID)}

	_, _, err := provider.buildCmd(context.Background(), req, provider.args(req), func(service.Event) {})
	if err == nil {
		t.Fatal("expected partial container dependencies to fail")
	}
	const want = "incomplete container dependencies: missing credentials, workspace, runtime assets, lifecycle"
	if err.Error() != want {
		t.Fatalf("buildCmd error = %q, want %q", err, want)
	}
}

type fakeClaudeProjects struct {
	project service.Project
	secrets []service.ProjectSecret
}

func (f fakeClaudeProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	return f.project, nil
}

func (f fakeClaudeProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	return f.project, nil
}

func (f fakeClaudeProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return f.secrets, nil
}

type fakeClaudeCLI struct{}

func (fakeClaudeCLI) Ensure(context.Context, string, provisioning.CLISpec) error { return nil }

type fakeClaudeCredentials struct{}

func (fakeClaudeCredentials) Ensure(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

func (fakeClaudeCredentials) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

type fakeClaudeWorkspace struct{}

func (fakeClaudeWorkspace) EnsureSkillLinks(context.Context, string) error { return nil }

type fakeClaudeRuntimeAssets struct{}

func (fakeClaudeRuntimeAssets) Ensure(context.Context, string, []provisioning.RuntimeAsset) error {
	return nil
}

type fakeClaudeLifecycle struct{}

func (fakeClaudeLifecycle) EnsureBootAutostart(context.Context, string) error { return nil }

func claudeContainerDependencies() provisioning.ContainerDependencies {
	return provisioning.ContainerDependencies{
		CLI:           fakeClaudeCLI{},
		Credentials:   fakeClaudeCredentials{},
		Workspace:     fakeClaudeWorkspace{},
		RuntimeAssets: fakeClaudeRuntimeAssets{},
		Lifecycle:     fakeClaudeLifecycle{},
	}
}

func requireClaudeArgPair(t *testing.T, args []string, first, second string) {
	t.Helper()
	for index := 0; index+1 < len(args); index++ {
		if args[index] == first && args[index+1] == second {
			return
		}
	}
	t.Fatalf("command args missing pair %q %q: %#v", first, second, args)
}

func TestArgsAppendSharedInstructionsToTheSystemPrompt(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	rules := service.ProjectInstructions{Platform: "# Sandbox", Workspace: "multiline\nproject guidance"}

	for _, req := range []service.RunRequest{
		{ProjectID: "project", Instructions: rules},
		{ProjectID: "project", Instructions: rules, ResumeID: "session-123"},
		{ProjectID: "project", Instructions: rules, Mode: service.RunModePlan},
		{ProjectID: "project", Instructions: rules, ResumeID: "session-123", Fork: true},
	} {
		args := provider.args(req)
		requireClaudeArgPair(t, args, "--system-prompt-snapshot", "off")
		index := slices.Index(args, "--append-system-prompt")
		if index < 0 || index+1 >= len(args) || args[index+1] != rules.Text() {
			t.Fatalf("args for %#v do not append the instructions: %#v", req, args)
		}
	}
	if args := provider.args(service.RunRequest{}); slices.Contains(args, "--append-system-prompt") || slices.Contains(args, "--system-prompt-snapshot") {
		t.Fatalf("host run changed system prompt options: %#v", args)
	}
}

func (p *Provider) buildCmd(ctx context.Context, req service.RunRequest, args []string, emit func(service.Event)) (*exec.Cmd, string, error) {
	target, binary, err := p.prepareCommand(ctx, req, emit, nil)
	if err != nil {
		return nil, "", err
	}
	cmd := target.Command(ctx, binary, args...)
	cmd.Stdin = strings.NewReader(req.Prompt)
	return cmd, target.ContainerName(), nil
}

func TestWorkspaceRulesUseClaudePromptFileWhenNeeded(t *testing.T) {
	for name, workspace := range map[string]string{
		"large": strings.Repeat("long rule\n", 20000),
		"nul":   "rule\x00text",
	} {
		t.Run(name, func(t *testing.T) {
			rules := service.ProjectInstructions{Platform: "platform", Workspace: workspace}
			args, cleanup, err := (&Provider{host: testHost()}).runArgs(context.Background(), harnessruntime.Target{}, service.RunRequest{ProjectID: "project", ResumeID: "old", Instructions: rules})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(cleanup)
			requireClaudeArgPair(t, args, "--system-prompt-snapshot", "off")
			i := slices.Index(args, "--append-system-prompt-file")
			if i < 0 || slices.Contains(args, "--append-system-prompt") || !slices.Contains(args, "--resume") {
				t.Fatal("missing native file flag or resume")
			}
			path := args[i+1]
			if text := readFile(t, path); text != rules.Text() {
				t.Fatal("system prompt file differed from rendered guidance")
			}
			cleanup()
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("temporary instructions survived: %v", err)
			}
		})
	}
}
