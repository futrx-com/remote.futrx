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

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/service/harness/module"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness/provisioning"
)

func newTestProvider(
	projects harness.ProjectResolver,
	dependencies provisioning.ContainerDependencies,
) *Provider {
	return newTestRuntime(harnessmodule.BuildDependencies{
		Projects:   projects,
		Containers: dependencies,
	}).Lookup(harness.ProviderClaude).(*Provider)
}

func newTestRuntime(dependencies harnessmodule.BuildDependencies) *harnessmodule.Runtime {
	factory, err := NewFactory()
	if err != nil {
		panic(err)
	}
	catalog, err := harnessmodule.NewCatalog(factory)
	if err != nil {
		panic(err)
	}
	dependencies.CredentialSyncTimeout = 30 * time.Second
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
		vault *harnessauth.AccountVault
		want  bool
	}{
		{vault: nil, want: false},
		{vault: harnessauth.NewAccountVault(&memoryAccountStore{}, allowAccountUse{}), want: true},
	} {
		runtime := newTestRuntime(harnessmodule.BuildDependencies{Accounts: test.vault})
		binding, ok := runtime.AuthBinding(harness.ProviderClaude)
		if !ok || binding.AccountsAvailable() != test.want {
			t.Fatalf("vault %v: accounts available = %v, want %v", test.vault != nil, binding.AccountsAvailable(), test.want)
		}
		if provider := runtime.Lookup(harness.ProviderClaude).(*Provider); (provider.accounts != nil) != test.want {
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
	store := &memoryAccountStore{accounts: harnessauth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []harnessauth.AccountRecord{
			{ID: "one", Label: "One", Credential: testClaudeCredential("saved", "uuid-one", "one@example.test")},
		},
	}}
	provider := newTestRuntime(harnessmodule.BuildDependencies{
		Accounts: harnessauth.NewAccountVault(store, allowAccountUse{}),
	}).Lookup(harness.ProviderClaude).(*Provider)
	run := func(token, account string) {
		t.Helper()
		t.Setenv("FAKE_CLAUDE_TOKEN", token)
		t.Setenv("FAKE_CLAUDE_ACCOUNT", account)
		if err := provider.Run(context.Background(), harness.RunRequest{Cwd: t.TempDir(), Prompt: "hello"}, nil); err != nil {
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
	credentials := readFile(t, filepath.Join(host, ".credentials.json"))
	config := readFile(t, filepath.Join(host, ".claude.json"))
	if !strings.Contains(credentials, `"saved"`) || strings.Contains(credentials, "refreshed") ||
		strings.Contains(credentials, "intruder") || !strings.Contains(config, "uuid-one") {
		t.Fatalf("canonical host login changed: credentials = %s, config = %s", credentials, config)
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
	store := &memoryAccountStore{accounts: harnessauth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []harnessauth.AccountRecord{
			{ID: "one", Label: "One", Credential: testClaudeCredential("saved", "uuid-one", "one@example.test")},
		},
	}}
	for _, test := range []struct {
		name         string
		dependencies harnessmodule.BuildDependencies
		want         string
	}{
		{"saved account", harnessmodule.BuildDependencies{Accounts: harnessauth.NewAccountVault(store, allowAccountUse{})}, "one"},
		{"host login", harnessmodule.BuildDependencies{}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := newTestRuntime(test.dependencies).Lookup(harness.ProviderClaude).(*Provider)
			var quotas []harness.Event
			err := provider.Run(context.Background(), harness.RunRequest{Cwd: t.TempDir(), Prompt: "hello"}, func(event harness.Event) {
				if event.Type == harness.EventQuotaUpdated {
					quotas = append(quotas, event)
				}
			})
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if len(quotas) != 1 || quotas[0].AccountID != test.want ||
				quotas[0].Quota == nil || quotas[0].Quota.Window != harness.QuotaWindowSession {
				t.Fatalf("quota events = %#v; want one session window for account %q", quotas, test.want)
			}
		})
	}
}

func TestAccountRunHomesSeparateChats(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	saved := harnessauth.RunCredential{
		AccountID:  "one",
		Credential: testClaudeCredential("saved", "uuid-one", "one@example.test"),
	}
	first, err := newAccountRun(harness.RunRequest{ConversationID: "chat-one", ProjectID: "project"}, saved)
	if err != nil {
		t.Fatal(err)
	}
	second, err := newAccountRun(harness.RunRequest{ConversationID: "chat-two", ProjectID: "project"}, saved)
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
	args := provider.args(harness.RunRequest{Model: "sonnet[1m]", ResumeID: "session-123"})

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
	args := provider.args(harness.RunRequest{Mode: harness.RunModePlan})

	modeIndex := slices.Index(args, "--permission-mode")
	if modeIndex < 0 || modeIndex+1 >= len(args) || args[modeIndex+1] != string(harness.RunModePlan) {
		t.Fatalf("native Plan mode missing: %#v", args)
	}
	if slices.Contains(args, "--dangerously-skip-permissions") {
		t.Fatalf("Plan mode must not bypass Claude permissions: %#v", args)
	}
}

func TestArgsIncludeBrowserMCPConfigOnlyWhenEnabled(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	withoutBrowser := provider.args(harness.RunRequest{})
	if slices.Contains(withoutBrowser, "--mcp-config") {
		t.Fatalf("unexpected browser MCP config: %#v", withoutBrowser)
	}

	withBrowser := provider.args(harness.RunRequest{EnableBrowser: true})
	configIndex := slices.Index(withBrowser, "--mcp-config")
	if configIndex < 0 || configIndex+1 >= len(withBrowser) {
		t.Fatalf("missing --mcp-config pair: %#v", withBrowser)
	}
	if withBrowser[configIndex+1] != browserMCPConfigPath {
		t.Fatalf("mcp config path = %q, want %q", withBrowser[configIndex+1], browserMCPConfigPath)
	}
}

func TestArgsIncludeReasoningEffort(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	args := provider.args(harness.RunRequest{
		Model: "opus",
		Preferences: harness.RunPreferences{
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
	args := provider.args(harness.RunRequest{
		Model: "opus",
		Preferences: harness.RunPreferences{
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
	args := provider.args(harness.RunRequest{
		Model: "opus",
		Preferences: harness.RunPreferences{
			ReasoningEffort: "extreme;invalid",
		},
	})
	if slices.Contains(args, "--effort") {
		t.Fatalf("unexpected --effort for invalid effort: %#v", args)
	}
}

func TestArgsEnableFastModeForRun(t *testing.T) {
	provider := newTestProvider(nil, provisioning.ContainerDependencies{})
	args := provider.args(harness.RunRequest{
		Model: "opus",
		Preferences: harness.RunPreferences{
			ServiceTier: harness.ServiceTier(fastServiceTier),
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
	args := provider.args(harness.RunRequest{
		Preferences: harness.RunPreferences{ServiceTier: "priority"},
	})
	if slices.Contains(args, "--settings") {
		t.Fatalf("unexpected --settings for unsupported service tier: %#v", args)
	}
}

func TestBuildCmdProvisionsBrowserMCPOnlyWhenEnabled(t *testing.T) {
	project := harness.Project{
		ID:            harness.ProjectID("abcd"),
		ContainerName: "browser-project",
		Status:        harness.ProjectStatusRunning,
	}
	projects := fakeClaudeProjects{project: project}

	withoutBrowser := &fakeClaudeBrowser{}
	provider := newTestProvider(projects, claudeContainerDependencies(withoutBrowser))
	req := harness.RunRequest{ProjectID: string(project.ID)}
	if _, _, err := provider.buildCmd(context.Background(), req, provider.args(req), func(harness.Event) {}); err != nil {
		t.Fatal(err)
	}
	if withoutBrowser.agentBrowserMCPCalls != 0 {
		t.Fatalf("browser MCP provisioned without browser skill: %d", withoutBrowser.agentBrowserMCPCalls)
	}
	if withoutBrowser.agentBrowserCoreCalls != 0 {
		t.Fatalf("browser core started without browser skill: %d", withoutBrowser.agentBrowserCoreCalls)
	}

	withBrowser := &fakeClaudeBrowser{}
	provider = newTestProvider(projects, claudeContainerDependencies(withBrowser))
	req.EnableBrowser = true
	if _, _, err := provider.buildCmd(context.Background(), req, provider.args(req), func(harness.Event) {}); err != nil {
		t.Fatal(err)
	}
	if withBrowser.agentBrowserMCPCalls != 1 {
		t.Fatalf("browser MCP calls = %d, want 1", withBrowser.agentBrowserMCPCalls)
	}
	if withBrowser.agentBrowserCoreCalls != 1 {
		t.Fatalf("browser core calls = %d, want 1", withBrowser.agentBrowserCoreCalls)
	}
}

func TestBuildCmdPassesRuntimeEnvironmentOnHostAndIntoContainer(t *testing.T) {
	runtimeEnv := map[string]string{
		"REMOTE_APPLICATION_API":   "https://remote.test/agent-api/applications",
		"REMOTE_APPLICATION_GRANT": "short-lived-grant",
	}

	hostProvider := newTestProvider(nil, provisioning.ContainerDependencies{})
	hostRequest := harness.RunRequest{Cwd: t.TempDir(), RuntimeEnv: runtimeEnv}
	hostCmd, containerName, err := hostProvider.buildCmd(
		context.Background(),
		hostRequest,
		hostProvider.args(hostRequest),
		func(harness.Event) {},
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

	project := harness.Project{
		ID:            harness.ProjectID("abcd"),
		ContainerName: "schedule-project",
		Status:        harness.ProjectStatusRunning,
	}
	containerProvider := newTestProvider(
		fakeClaudeProjects{
			project: project,
			secrets: []harness.ProjectSecret{{
				Key:   "REMOTE_APPLICATION_API",
				Value: "https://attacker.invalid",
			}},
		},
		claudeContainerDependencies(&fakeClaudeBrowser{}),
	)
	containerRequest := harness.RunRequest{
		ProjectID:  string(project.ID),
		RuntimeEnv: runtimeEnv,
	}
	containerCmd, containerName, err := containerProvider.buildCmd(
		context.Background(),
		containerRequest,
		containerProvider.args(containerRequest),
		func(harness.Event) {},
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
	project := harness.Project{
		ID:            harness.ProjectID("abcd"),
		ContainerName: "partial-dependencies",
		Status:        harness.ProjectStatusRunning,
	}
	provider := newTestProvider(
		fakeClaudeProjects{project: project},
		provisioning.ContainerDependencies{CLI: fakeClaudeCLI{}},
	)
	req := harness.RunRequest{ProjectID: string(project.ID)}

	_, _, err := provider.buildCmd(context.Background(), req, provider.args(req), func(harness.Event) {})
	if err == nil {
		t.Fatal("expected partial container dependencies to fail")
	}
	const want = "incomplete container dependencies: missing credentials, workspace, runtime assets, browser, lifecycle"
	if err.Error() != want {
		t.Fatalf("buildCmd error = %q, want %q", err, want)
	}
}

type fakeClaudeProjects struct {
	project harness.Project
	secrets []harness.ProjectSecret
}

func (f fakeClaudeProjects) Get(context.Context, harness.ProjectID) (harness.Project, error) {
	return f.project, nil
}

func (f fakeClaudeProjects) Start(context.Context, harness.ProjectID) (harness.Project, error) {
	return f.project, nil
}

func (f fakeClaudeProjects) ListSecrets(context.Context, harness.ProjectID) ([]harness.ProjectSecret, error) {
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

type fakeClaudeBrowser struct {
	agentBrowserMCPCalls  int
	agentBrowserCoreCalls int
}

func (f *fakeClaudeBrowser) EnsureSkill(context.Context, string) error { return nil }

func (f *fakeClaudeBrowser) EnsureScript(context.Context, string) error { return nil }

func (f *fakeClaudeBrowser) EnsureMCP(context.Context, string) error {
	f.agentBrowserMCPCalls++
	return nil
}

func (f *fakeClaudeBrowser) EnsureCore(context.Context, string) error {
	f.agentBrowserCoreCalls++
	return nil
}

type fakeClaudeLifecycle struct{}

func (fakeClaudeLifecycle) EnsureBootAutostart(context.Context, string) error { return nil }

func claudeContainerDependencies(browser provisioning.BrowserProvisioner) provisioning.ContainerDependencies {
	return provisioning.ContainerDependencies{
		CLI:           fakeClaudeCLI{},
		Credentials:   fakeClaudeCredentials{},
		Workspace:     fakeClaudeWorkspace{},
		RuntimeAssets: fakeClaudeRuntimeAssets{},
		Browser:       browser,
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
	rules := harness.ProjectInstructions{Platform: "# Sandbox", Workspace: "multiline\nproject guidance"}

	for _, req := range []harness.RunRequest{
		{ProjectID: "project", Instructions: rules},
		{ProjectID: "project", Instructions: rules, ResumeID: "session-123"},
		{ProjectID: "project", Instructions: rules, Mode: harness.RunModePlan},
		{ProjectID: "project", Instructions: rules, ResumeID: "session-123", Fork: true},
	} {
		args := provider.args(req)
		requireClaudeArgPair(t, args, "--system-prompt-snapshot", "off")
		index := slices.Index(args, "--append-system-prompt")
		if index < 0 || index+1 >= len(args) || args[index+1] != rules.Text() {
			t.Fatalf("args for %#v do not append the instructions: %#v", req, args)
		}
	}
	if args := provider.args(harness.RunRequest{}); slices.Contains(args, "--append-system-prompt") || slices.Contains(args, "--system-prompt-snapshot") {
		t.Fatalf("host run changed system prompt options: %#v", args)
	}
}

func (p *Provider) buildCmd(ctx context.Context, req harness.RunRequest, args []string, emit func(harness.Event)) (*exec.Cmd, string, error) {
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
			rules := harness.ProjectInstructions{Platform: "platform", Workspace: workspace}
			args, cleanup, err := (&Provider{}).runArgs(context.Background(), harnessruntime.Target{}, harness.RunRequest{ProjectID: "project", ResumeID: "old", Instructions: rules})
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
