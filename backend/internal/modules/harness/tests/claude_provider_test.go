package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// claudeFakeRun is a fake `claude -p` that records each run in
// $FAKE_CLAUDE_RECORD: its arguments, NUL-separated, in args, its environment
// in env, and a copy of the file passed with --append-system-prompt-file in
// instructions, since the run removes that file afterwards. It then
// completes the turn.
const claudeFakeRun = `
if [ "$1" = "-p" ]; then
  printf '%s\0' "$@" > "$FAKE_CLAUDE_RECORD/args"
  env > "$FAKE_CLAUDE_RECORD/env"
  previous=
  for arg in "$@"; do
    if [ "$previous" = "--append-system-prompt-file" ]; then cp "$arg" "$FAKE_CLAUDE_RECORD/instructions"; fi
    previous=$arg
  done
  printf '%s\n' '` + claudeResult + `'
fi
`

// claudeFakeLXC is a fake `lxc` that records its arguments, NUL-separated, in
// $FAKE_LXC_RECORD/args and, without running anything, prints what a
// completed Claude turn prints.
const claudeFakeLXC = `printf '%s\0' "$@" > "$FAKE_LXC_RECORD/args"
printf '%s\n' '` + claudeResult + `'
`

// claudeResult is the result line of a completed Claude turn, which the
// fakes print.
const claudeResult = `{"type":"result","subtype":"success","is_error":false,"result":"done","usage":{"input_tokens":1}}`

// claudeNewTestProvider builds Claude's provider from its factory, with
// project runs prepared through projects and dependencies.
func claudeNewTestProvider(
	projects service.ProjectResolver,
	dependencies provisioning.ContainerDependencies,
) service.Provider {
	return claudeNewTestRuntime(module.BuildDependencies{
		Projects:   projects,
		Containers: dependencies,
	}).Lookup(service.ProviderClaude)
}

// claudeNewTestRuntime builds Claude from its factory with dependencies, as
// the server does, for the host environment the test set.
func claudeNewTestRuntime(dependencies module.BuildDependencies) *module.Runtime {
	factory, err := claude.NewFactory(claudeTestHost())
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
		dependencies.AccountAuthorizer = claudeAllowAccountUse{}
	}
	runtime, err := catalog.Build(dependencies)
	if err != nil {
		panic(err)
	}
	return runtime
}

// A nil vault must leave the binding without saved accounts rather than
// attaching a nil *AccountService that reads as available. The provider gets
// the same accounts: without them a run needs the deployment's
// AccountAuthorizer, which denies here, to allow the host login; with them
// the vault's authorizer, which allows, decides.
func TestClaudeFactoryOffersSavedAccountsOnlyWithAVault(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	claudeInstallFakeClaude(t, "printf '%s\\n' '"+claudeResult+"'\n")
	for _, test := range []struct {
		vault *auth.AccountVault
		want  bool
	}{
		{vault: nil, want: false},
		{vault: auth.NewAccountVault(&claudeMemoryAccountStore{}, claudeAllowAccountUse{}), want: true},
	} {
		runtime := claudeNewTestRuntime(module.BuildDependencies{Accounts: test.vault, AccountAuthorizer: claudeDenyAccountUse{}})
		binding, ok := runtime.AuthBinding(service.ProviderClaude)
		if !ok || binding.AccountsAvailable() != test.want {
			t.Fatalf("vault %v: accounts available = %v, want %v", test.vault != nil, binding.AccountsAvailable(), test.want)
		}
		provider := runtime.Lookup(service.ProviderClaude)
		err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir(), Prompt: "hello"}, nil)
		if usesAccounts := err == nil; usesAccounts != test.want || (!test.want && !errors.Is(err, rbac.ErrDenied)) {
			t.Fatalf("vault %v: provider uses saved accounts = %v (run error %v)", test.vault != nil, usesAccounts, err)
		}
	}
}

// Only the private renewal command may update Claude's saved login.
func TestCentralClaudeLoginRejectsRunWrites(t *testing.T) {
	claudeInstallFakeClaude(t, `
case "$1" in
auth)
  test "$2 $3" = "login --claudeai" || exit 13
  test "$CLAUDE_CODE_OAUTH_REFRESH_TOKEN" = saved || exit 14
  test "$CLAUDE_CODE_OAUTH_SCOPES" = user:inference || exit 15
  case "$CLAUDE_CONFIG_DIR" in */remote-claude-renew-*/*) ;; *) exit 16 ;; esac
  printf '%s' '{"claudeAiOauth":{"refreshToken":"refreshed","accessToken":"fresh","expiresAt":4102444800000,"scopes":["user:inference"]}}' > "$CLAUDE_CONFIG_DIR/.credentials.json" ;;
-p)
  test -z "$CLAUDE_CODE_OAUTH_REFRESH_TOKEN$CLAUDE_CODE_OAUTH_SCOPES" || exit 17
  grep -q fresh "$CLAUDE_CONFIG_DIR/.credentials.json" || exit 18
  if grep -q refreshToken "$CLAUDE_CONFIG_DIR/.credentials.json"; then exit 19; fi
  printf '{"claudeAiOauth":{"refreshToken":"%s"},"mcpOAuth":{"server":"kept"}}' "$FAKE_CLAUDE_TOKEN" > "$CLAUDE_CONFIG_DIR/.credentials.json"
  printf '{"oauthAccount":{"accountUuid":"uuid-%s","emailAddress":"%s@example.test"}}' "$FAKE_CLAUDE_ACCOUNT" "$FAKE_CLAUDE_ACCOUNT" > "$CLAUDE_CONFIG_DIR/.claude.json"
  printf '%s\n' '`+claudeResult+`' ;;
esac
`)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host,
		`{"claudeAiOauth":{"refreshToken":"saved"}}`,
		`{"oauthAccount":{"accountUuid":"uuid-one","emailAddress":"one@example.test"}}`,
	)
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: []byte(strings.Replace(string(claudeTestClaudeCredential("saved", "uuid-one", "one@example.test")), `"refreshToken"`, `"scopes":["user:inference"],"refreshToken"`, 1))},
		},
	}}
	provider := claudeNewTestRuntime(module.BuildDependencies{
		Accounts: auth.NewAccountVault(store, claudeAllowAccountUse{}),
	}).Lookup(service.ProviderClaude)
	run := func(token, account string) {
		t.Helper()
		t.Setenv("FAKE_CLAUDE_TOKEN", token)
		t.Setenv("FAKE_CLAUDE_ACCOUNT", account)
		if err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir(), Prompt: "hello"}, nil); err != nil {
			t.Fatalf("run: %v", err)
		}
	}

	run("untrusted", "one")
	if saved := string(store.accounts.Accounts[0].Credential); !strings.Contains(saved, `"refreshed"`) {
		t.Fatalf("refreshed login for the active account was not saved: %s", saved)
	}

	run("intruder", "other")
	if saved := string(store.accounts.Accounts[0].Credential); !strings.Contains(saved, `"refreshed"`) || strings.Contains(saved, "intruder") {
		t.Fatalf("another account's login changed the vault: %s", saved)
	}
	// The host holds the active account's login, so it follows that login's
	// refresh; another account's login never reaches it.
	credentials := claudeReadFile(t, filepath.Join(host, ".credentials.json"))
	config := claudeReadFile(t, filepath.Join(host, ".claude.json"))
	if !strings.Contains(credentials, `"refreshed"`) || strings.Contains(credentials, "intruder") ||
		!strings.Contains(config, "uuid-one") {
		t.Fatalf("host login = credentials %s, config %s; want the active account's refreshed login", credentials, config)
	}
}

// A plan belongs to the account that ran: a saved-account run stamps its
// account on the windows the CLI reports, and a host-login run stamps none.
func TestClaudeRunAttributesPlanLimitsToTheAccountThatRan(t *testing.T) {
	claudeInstallFakeClaude(t, `
case "$1" in
auth)
  printf '%s\n' '{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"max"}' ;;
-p)
  printf '%s\n' '{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","rateLimitType":"five_hour","resetsAt":1790000000}}'
  printf '%s\n' '`+claudeResult+`' ;;
esac
`)
	host := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", host)
	claudeWriteHostFiles(t, host,
		`{"claudeAiOauth":{"refreshToken":"saved"}}`,
		`{"oauthAccount":{"accountUuid":"uuid-one","emailAddress":"one@example.test"}}`,
	)
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: "one",
		Accounts: []auth.AccountRecord{
			{ID: "one", Label: "One", Credential: claudeChatLogin("uuid-one", "one@example.test")},
		},
	}}
	for _, test := range []struct {
		name         string
		dependencies module.BuildDependencies
		want         string
	}{
		{"saved account", module.BuildDependencies{Accounts: auth.NewAccountVault(store, claudeAllowAccountUse{})}, "one"},
		{"host login", module.BuildDependencies{}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := claudeNewTestRuntime(test.dependencies).Lookup(service.ProviderClaude)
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

// Independent project chats reuse a single assigned account home.
func TestClaudeAccountRunHomesShareProject(t *testing.T) {
	provider, credentials := claudeNewAccountProjectProvider(t, "one", "uuid-one", "one@example.test")
	first := claudeAccountHome(t, provider, credentials, service.RunRequest{ConversationID: "chat-one", ProjectID: "project"})
	// Simulate Claude's auto memory below the CLI home selected inside
	// the container. A second chat should see the same memory file.
	container := t.TempDir()
	memory := func(home provisioning.CredentialSpec) string {
		args := strings.Split(claudeReadFile(t, filepath.Join(os.Getenv("FAKE_LXC_RECORD"), "args")), "\x00")
		if !slices.Contains(args, "CLAUDE_CONFIG_DIR="+home.ContainerDir) {
			t.Fatal("CLI launched outside its project account home")
		}
		return filepath.Join(container, home.ContainerDir, "projects", "-workspace", "memory", "MEMORY.md")
	}
	if err := os.MkdirAll(filepath.Dir(memory(first)), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(memory(first), []byte("use go test"), 0600); err != nil {
		t.Fatal(err)
	}
	second := claudeAccountHome(t, provider, credentials, service.RunRequest{ConversationID: "chat-two", ProjectID: "project"})
	if claudeReadFile(t, memory(second)) != "use go test" {
		t.Fatal("project memory missing in a new chat")
	}
	if first.HostDir != second.HostDir || first.ContainerDir != second.ContainerDir {
		t.Fatalf("project account homes differ: first %#v, second %#v", first, second)
	}
	for _, home := range []provisioning.CredentialSpec{first, second} {
		if identity := claudeHomeIdentity(t, home.HostDir); identity["account"] != "uuid-one" {
			t.Fatalf("isolated credential in %s signs in as %#v", home.HostDir, identity)
		}
	}
}

func TestClaudeArgsUseDesktopLikeClaudeHeadlessMode(t *testing.T) {
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	args := claudeRecordedRun(t, provider, service.RunRequest{Cwd: t.TempDir(), Model: "sonnet[1m]", ResumeID: "session-123"}).args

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

func TestClaudeArgsUseNativePlanModeWithoutPermissionBypass(t *testing.T) {
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	args := claudeRecordedRun(t, provider, service.RunRequest{Cwd: t.TempDir(), Mode: service.RunModePlan}).args

	modeIndex := slices.Index(args, "--permission-mode")
	if modeIndex < 0 || modeIndex+1 >= len(args) || args[modeIndex+1] != string(service.RunModePlan) {
		t.Fatalf("native Plan mode missing: %#v", args)
	}
	if slices.Contains(args, "--dangerously-skip-permissions") {
		t.Fatalf("Plan mode must not bypass Claude permissions: %#v", args)
	}
}

func TestClaudeArgsIncludeReasoningEffort(t *testing.T) {
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	args := claudeRecordedRun(t, provider, service.RunRequest{
		Cwd:   t.TempDir(),
		Model: "opus",
		Preferences: service.RunPreferences{
			ReasoningEffort: "max",
		},
	}).args

	effortIndex := slices.Index(args, "--effort")
	if effortIndex < 0 || effortIndex+1 >= len(args) {
		t.Fatalf("missing --effort pair: %#v", args)
	}
	if args[effortIndex+1] != "max" {
		t.Fatalf("--effort = %q, want %q", args[effortIndex+1], "max")
	}
}

func TestClaudeArgsEnableUltracodeForRun(t *testing.T) {
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	args := claudeRecordedRun(t, provider, service.RunRequest{
		Cwd:   t.TempDir(),
		Model: "opus",
		Preferences: service.RunPreferences{
			ReasoningEffort: "ultracode",
		},
	}).args

	effortIndex := slices.Index(args, "--effort")
	if effortIndex < 0 || effortIndex+1 >= len(args) {
		t.Fatalf("missing --effort pair: %#v", args)
	}
	if args[effortIndex+1] != "ultracode" {
		t.Fatalf("--effort = %q, want %q", args[effortIndex+1], "ultracode")
	}
}

func TestClaudeArgsIgnoreInvalidReasoningEffort(t *testing.T) {
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	args := claudeRecordedRun(t, provider, service.RunRequest{
		Cwd:   t.TempDir(),
		Model: "opus",
		Preferences: service.RunPreferences{
			ReasoningEffort: "extreme;invalid",
		},
	}).args
	if slices.Contains(args, "--effort") {
		t.Fatalf("unexpected --effort for invalid effort: %#v", args)
	}
}

func TestClaudeArgsEnableFastModeForRun(t *testing.T) {
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	args := claudeRecordedRun(t, provider, service.RunRequest{
		Cwd:   t.TempDir(),
		Model: "opus",
		Preferences: service.RunPreferences{
			ServiceTier: "fast",
		},
	}).args

	settingsIndex := slices.Index(args, "--settings")
	if settingsIndex < 0 || settingsIndex+1 >= len(args) {
		t.Fatalf("missing --settings pair: %#v", args)
	}
	if args[settingsIndex+1] != `{"fastMode":true}` {
		t.Fatalf("--settings = %q, want fast mode", args[settingsIndex+1])
	}
}

func TestClaudeArgsIgnoreUnsupportedServiceTier(t *testing.T) {
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	args := claudeRecordedRun(t, provider, service.RunRequest{
		Cwd:         t.TempDir(),
		Preferences: service.RunPreferences{ServiceTier: "priority"},
	}).args
	if slices.Contains(args, "--settings") {
		t.Fatalf("unexpected --settings for unsupported service tier: %#v", args)
	}
}

func TestClaudeBuildCmdPassesRuntimeEnvironmentOnHostAndIntoContainer(t *testing.T) {
	runtimeEnv := map[string]string{
		"REMOTE_APPLICATION_API":   "https://remote.test/agent-api/applications",
		"REMOTE_APPLICATION_GRANT": "short-lived-grant",
	}
	lxcArgs := claudeInstallFakeLXC(t)

	hostProvider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	hostRun := claudeRecordedRun(t, hostProvider, service.RunRequest{Cwd: t.TempDir(), RuntimeEnv: runtimeEnv})
	if args := lxcArgs(); args != nil {
		t.Fatalf("host command ran in a container: %#v", args)
	}
	if !slices.Contains(hostRun.env, "DISABLE_AUTOUPDATER=1") {
		t.Fatal("host Claude can self-update")
	}
	for key, value := range runtimeEnv {
		if !slices.Contains(hostRun.env, key+"="+value) {
			t.Fatalf("host command env missing %s: %#v", key, hostRun.env)
		}
	}

	project := service.Project{
		ID:            service.ProjectID("abcd"),
		ContainerName: "schedule-project",
		Status:        service.ProjectStatusRunning,
	}
	containerProvider := claudeNewTestProvider(
		claudeFakeClaudeProjects{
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
	if err := containerProvider.Run(context.Background(), containerRequest, nil); err != nil {
		t.Fatal(err)
	}
	containerArgs := lxcArgs()
	if separator := slices.Index(containerArgs, "--"); separator < 1 || containerArgs[separator-1] != project.ContainerName {
		t.Fatalf("container command %#v does not run in %q", containerArgs, project.ContainerName)
	}
	for key, value := range runtimeEnv {
		claudeRequireClaudeArgPair(t, containerArgs, "--env", key+"="+value)
	}
	if slices.Contains(containerArgs, "REMOTE_APPLICATION_API=https://attacker.invalid") {
		t.Fatal("project secret overrode the backend-issued schedule API")
	}
	claudeRequireClaudeArgPair(t, containerArgs, "--env", "DISABLE_AUTOUPDATER=1")
	// The variables that would override Claude's login are left unset, not
	// set empty: an empty CLAUDE_SECURESTORAGE_CONFIG_DIR hides the login
	// from Claude Code ("OAuth session expired and could not be refreshed").
	for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "CLAUDE_SECURESTORAGE_CONFIG_DIR"} {
		if slices.ContainsFunc(containerArgs, func(arg string) bool { return strings.HasPrefix(arg, name+"=") }) {
			t.Errorf("container command sets %s: %q", name, containerArgs)
		}
	}
}

// The variables of protected secrets reach the agent like plain ones. They
// must not replace what the CLI signs in with, or what Remote issues to the
// run, and the container's own environment has them too.
func TestClaudeSignsInWithItsAccountDespiteAProtectedKey(t *testing.T) {
	lxcArgs := claudeInstallFakeLXC(t)
	project := service.Project{ID: "abcd", ContainerName: "vault-project", Status: service.ProjectStatusRunning}
	provider := claudeNewTestProvider(
		claudeFakeClaudeProjects{project: project, secrets: []service.ProjectSecret{
			{Key: "PLAIN", Value: "readable"},
			{Key: "ANTHROPIC_API_KEY", Value: "placeholder", Protected: true},
			{Key: "ANTHROPIC_API_KEY_URL", Value: "https://remote.test/gateway", Protected: true},
			{Key: "REMOTE_APPLICATION_GRANT", Value: "mine", Protected: true},
		}},
		claudeContainerDependencies(),
	)
	if err := provider.Run(context.Background(), service.RunRequest{
		ProjectID: string(project.ID), RuntimeEnv: map[string]string{"REMOTE_APPLICATION_GRANT": "issued"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	args := lxcArgs()
	for _, want := range []string{"PLAIN=readable", "ANTHROPIC_API_KEY_URL=https://remote.test/gateway", "REMOTE_APPLICATION_GRANT=issued"} {
		claudeRequireClaudeArgPair(t, args, "--env", want)
	}
	for _, refused := range []string{"ANTHROPIC_API_KEY=placeholder", "REMOTE_APPLICATION_GRANT=mine"} {
		if slices.Contains(args, refused) {
			t.Errorf("a protected secret set %s", refused)
		}
	}
	separator := slices.Index(args, "--")
	if want := []string{"env", "-u", "ANTHROPIC_API_KEY"}; separator < 0 || !slices.Equal(args[separator+1:separator+4], want) {
		t.Errorf("the CLI runs with the container's placeholder: %q", args)
	}
}

func TestClaudeBuildCmdRejectsPartialContainerDependencies(t *testing.T) {
	lxcArgs := claudeInstallFakeLXC(t)
	project := service.Project{
		ID:            service.ProjectID("abcd"),
		ContainerName: "partial-dependencies",
		Status:        service.ProjectStatusRunning,
	}
	provider := claudeNewTestProvider(
		claudeFakeClaudeProjects{project: project},
		provisioning.ContainerDependencies{CLI: claudeFakeClaudeCLI{}},
	)
	req := service.RunRequest{ProjectID: string(project.ID)}

	err := provider.Run(context.Background(), req, nil)
	if err == nil {
		t.Fatal("expected partial container dependencies to fail")
	}
	const want = "incomplete container dependencies: missing credentials, workspace, runtime assets, lifecycle"
	if err.Error() != want {
		t.Fatalf("run error = %q, want %q", err, want)
	}
	if args := lxcArgs(); args != nil {
		t.Fatalf("the CLI ran without prepared container dependencies: %#v", args)
	}
}

type claudeFakeClaudeProjects struct {
	project service.Project
	secrets []service.ProjectSecret
}

func (f claudeFakeClaudeProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	return f.project, nil
}

func (f claudeFakeClaudeProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	return f.project, nil
}

func (f claudeFakeClaudeProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return f.secrets, nil
}

type claudeFakeClaudeCLI struct{}

func (claudeFakeClaudeCLI) Ensure(context.Context, string, provisioning.CLISpec) error { return nil }

type claudeFakeClaudeCredentials struct{}

func (claudeFakeClaudeCredentials) Ensure(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

func (claudeFakeClaudeCredentials) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

type claudeFakeClaudeWorkspace struct{}

func (claudeFakeClaudeWorkspace) EnsureSkillLinks(context.Context, string) error { return nil }

type claudeFakeClaudeRuntimeAssets struct{}

func (claudeFakeClaudeRuntimeAssets) Ensure(context.Context, string, []provisioning.RuntimeAsset) error {
	return nil
}

type claudeFakeClaudeLifecycle struct{}

func (claudeFakeClaudeLifecycle) EnsureBootAutostart(context.Context, string) error { return nil }

func claudeContainerDependencies() provisioning.ContainerDependencies {
	return provisioning.ContainerDependencies{
		CLI:           claudeFakeClaudeCLI{},
		Credentials:   claudeFakeClaudeCredentials{},
		Workspace:     claudeFakeClaudeWorkspace{},
		RuntimeAssets: claudeFakeClaudeRuntimeAssets{},
		Lifecycle:     claudeFakeClaudeLifecycle{},
	}
}

// claudeRecordingCredentials accepts every credential copy, like
// claudeFakeClaudeCredentials, and remembers each credential spec project
// preparation seeded a container with.
type claudeRecordingCredentials struct {
	claudeFakeClaudeCredentials
	mu     sync.Mutex
	seeded []provisioning.CredentialSpec
}

func (c *claudeRecordingCredentials) Ensure(_ context.Context, _ string, spec provisioning.CredentialSpec) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seeded = append(c.seeded, spec.Clone())
	return nil
}

func claudeRequireClaudeArgPair(t *testing.T, args []string, first, second string) {
	t.Helper()
	for index := 0; index+1 < len(args); index++ {
		if args[index] == first && args[index+1] == second {
			return
		}
	}
	t.Fatalf("command args missing pair %q %q: %#v", first, second, args)
}

func TestClaudeArgsAppendSharedInstructionsToTheSystemPrompt(t *testing.T) {
	// Without a project service the project's runs execute on the host, where
	// the fake CLI records them.
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	rules := service.ProjectInstructions{Platform: "# Sandbox", Workspace: "multiline\nproject guidance"}

	for _, req := range []service.RunRequest{
		{ProjectID: "project", Instructions: rules},
		{ProjectID: "project", Instructions: rules, ResumeID: "session-123"},
		{ProjectID: "project", Instructions: rules, Mode: service.RunModePlan},
		{ProjectID: "project", Instructions: rules, ResumeID: "session-123", Fork: true},
	} {
		req.Cwd = t.TempDir()
		args := claudeRecordedRun(t, provider, req).args
		claudeRequireClaudeArgPair(t, args, "--system-prompt-snapshot", "off")
		index := slices.Index(args, "--append-system-prompt")
		if index < 0 || index+1 >= len(args) || args[index+1] != rules.Text() {
			t.Fatalf("args for %#v do not append the instructions: %#v", req, args)
		}
	}
	if args := claudeRecordedRun(t, provider, service.RunRequest{Cwd: t.TempDir()}).args; slices.Contains(args, "--append-system-prompt") || slices.Contains(args, "--system-prompt-snapshot") {
		t.Fatalf("host run changed system prompt options: %#v", args)
	}
}

func TestClaudeWorkspaceRulesUseClaudePromptFileWhenNeeded(t *testing.T) {
	for name, workspace := range map[string]string{
		"large": strings.Repeat("long rule\n", 20000),
		"nul":   "rule\x00text",
	} {
		t.Run(name, func(t *testing.T) {
			rules := service.ProjectInstructions{Platform: "platform", Workspace: workspace}
			provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
			run := claudeRecordedRun(t, provider, service.RunRequest{Cwd: t.TempDir(), ProjectID: "project", ResumeID: "old", Instructions: rules})
			args := run.args
			claudeRequireClaudeArgPair(t, args, "--system-prompt-snapshot", "off")
			i := slices.Index(args, "--append-system-prompt-file")
			if i < 0 || i+1 >= len(args) || slices.Contains(args, "--append-system-prompt") || !slices.Contains(args, "--resume") {
				t.Fatal("missing native file flag or resume")
			}
			path := args[i+1]
			if run.instructions != rules.Text() {
				t.Fatal("system prompt file differed from rendered guidance")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("temporary instructions survived: %v", err)
			}
		})
	}
}

// claudeRun is what claudeFakeRun recorded about one run.
type claudeRun struct {
	args []string
	env  []string
	// instructions is the content of the file passed with
	// --append-system-prompt-file, or "" without one.
	instructions string
}

// claudeRecordedRun runs req with claudeFakeRun as the CLI and returns what
// the CLI received. It fails the test when the run fails or never started the
// CLI.
func claudeRecordedRun(t *testing.T, provider service.Provider, req service.RunRequest) claudeRun {
	t.Helper()
	claudeInstallFakeClaude(t, claudeFakeRun)
	record := t.TempDir()
	t.Setenv("FAKE_CLAUDE_RECORD", record)
	if err := provider.Run(context.Background(), req, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	args, err := os.ReadFile(filepath.Join(record, "args"))
	if err != nil {
		t.Fatalf("the CLI did not run: %v", err)
	}
	run := claudeRun{
		args: strings.Split(strings.TrimSuffix(string(args), "\x00"), "\x00"),
		env:  strings.Split(strings.TrimSpace(claudeReadFile(t, filepath.Join(record, "env"))), "\n"),
	}
	if instructions, err := os.ReadFile(filepath.Join(record, "instructions")); err == nil {
		run.instructions = string(instructions)
	}
	return run
}

// claudeEnvValues returns the values env sets for name, in order.
func claudeEnvValues(env []string, name string) []string {
	var values []string
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			values = append(values, value)
		}
	}
	return values
}

// claudeInstallFakeLXC puts claudeFakeLXC first on PATH. The returned function
// reads the arguments of the latest lxc command, or nil when none ran.
func claudeInstallFakeLXC(t *testing.T) func() []string {
	t.Helper()
	claudeInstallFakeCommand(t, "lxc", claudeFakeLXC)
	record := t.TempDir()
	t.Setenv("FAKE_LXC_RECORD", record)
	return func() []string {
		args, err := os.ReadFile(filepath.Join(record, "args"))
		if err != nil {
			return nil
		}
		return strings.Split(strings.TrimSuffix(string(args), "\x00"), "\x00")
	}
}

// claudeNewAccountProjectProvider builds Claude for project runs on the
// active saved account accountID, signed in as accountUUID and email. Project
// preparation is faked and records the credentials it seeds; lxc is faked too.
func claudeNewAccountProjectProvider(t *testing.T, accountID, accountUUID, email string) (service.Provider, *claudeRecordingCredentials) {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	claudeInstallFakeClaude(t, claudeFakeAuthStatus)
	claudeInstallFakeLXC(t)
	store := &claudeMemoryAccountStore{accounts: auth.AccountSet{
		ActiveAccountID: accountID,
		Accounts: []auth.AccountRecord{
			{ID: accountID, Label: "Account", Credential: claudeChatLogin(accountUUID, email)},
		},
	}}
	credentials := &claudeRecordingCredentials{}
	containers := claudeContainerDependencies()
	containers.Credentials = credentials
	provider := claudeNewTestRuntime(module.BuildDependencies{
		Projects: claudeFakeClaudeProjects{project: service.Project{
			ID: "project", ContainerName: "project-container", Status: service.ProjectStatusRunning,
		}},
		Containers: containers,
		Accounts:   auth.NewAccountVault(store, claudeAllowAccountUse{}),
	}).Lookup(service.ProviderClaude)
	return provider, credentials
}

// claudeAccountHome runs req as a project turn on a saved account and returns
// the isolated account home preparation seeded the container with: HostDir is
// the home on the host and ContainerDir the home in the container.
func claudeAccountHome(t *testing.T, provider service.Provider, credentials *claudeRecordingCredentials, req service.RunRequest) provisioning.CredentialSpec {
	t.Helper()
	if err := provider.Run(context.Background(), req, nil); err != nil {
		t.Fatalf("run %#v: %v", req, err)
	}
	credentials.mu.Lock()
	defer credentials.mu.Unlock()
	if len(credentials.seeded) == 0 {
		t.Fatal("the run seeded no account home")
	}
	return credentials.seeded[len(credentials.seeded)-1]
}

// claudeHomeIdentity returns the account the login in the Claude config
// directory home signs in as.
func claudeHomeIdentity(t *testing.T, home string) map[string]string {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range []string{".credentials.json", ".claude.json"} {
		files[name] = []byte(claudeReadFile(t, filepath.Join(home, name)))
	}
	login, err := claude.Adapter{}.ReadLogin("subscription", files)
	if err != nil {
		t.Fatal(err)
	}
	return claude.Adapter{}.AccountIdentity("subscription", login)
}
