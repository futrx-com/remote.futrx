package antigravity

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

func TestArgsComposition(t *testing.T) {
	p := &Provider{}

	base := p.args(service.RunRequest{Prompt: "do the thing"})
	joined := strings.Join(base, " ")
	if !strings.Contains(joined, "--print do the thing") {
		t.Fatalf("args missing print prompt: %v", base)
	}
	if !strings.Contains(joined, "--dangerously-skip-permissions") {
		t.Fatalf("headless run must auto-approve tools: %v", base)
	}
	if !strings.Contains(joined, "--print-timeout") {
		t.Fatalf("args missing print timeout: %v", base)
	}
	if strings.Contains(joined, "--conversation") || strings.Contains(joined, "--model") {
		t.Fatalf("unexpected optional flags in %v", base)
	}

	full := p.args(service.RunRequest{
		Prompt:      "next",
		Model:       "gemini-3-pro",
		Mode:        service.RunModePlan,
		ResumeID:    "abc-123",
		Preferences: service.RunPreferences{ReasoningEffort: "xhigh"},
	})
	joined = strings.Join(full, " ")
	for _, want := range []string{
		"--model gemini-3-pro",
		"--mode plan",
		"--conversation abc-123",
		"--effort high",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("args missing %q: %v", want, full)
		}
	}
	if strings.Contains(joined, "--dangerously-skip-permissions") {
		t.Fatalf("Plan mode must not bypass Antigravity permissions: %v", full)
	}
}

func TestEffortFlagClamping(t *testing.T) {
	tests := map[service.ReasoningEffort]string{
		"":        "",
		"none":    "low",
		"minimal": "low",
		"low":     "low",
		"medium":  "medium",
		"high":    "high",
		"xhigh":   "high",
		"ultra":   "ultra",
		"bad;arg": "",
	}
	for effort, want := range tests {
		if got := effortFlag(effort); got != want {
			t.Fatalf("effortFlag(%q) = %q, want %q", effort, got, want)
		}
	}
}

func TestBuildCmdUsesAntigravityProjectPreparationPolicy(t *testing.T) {
	project := service.Project{
		ID:            "project-id",
		ContainerName: "antigravity-project",
		Status:        "stopped",
	}
	calls := &antigravityPreparationCalls{}
	factory, err := NewFactory(testHost())
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{
		Projects: antigravityTestProjects{
			project: project,
			secrets: []service.ProjectSecret{
				{Key: "REMOTE_APPLICATION_API", Value: "https://attacker.invalid"},
				{Key: "SAFE_SECRET", Value: "safe"},
			},
			calls: calls,
		},
		Containers: antigravityContainerDependencies(calls),
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := runtime.Lookup(service.ProviderAntigravity).(*Provider)
	request := service.RunRequest{
		ProjectID:    string(project.ID),
		Instructions: service.ProjectInstructions{Platform: "Remote defaults", Workspace: "user rules"},
		Prompt:       "test",
		RuntimeEnv: map[string]string{
			"REMOTE_APPLICATION_API": "https://remote.test/agent-api/applications",
		},
	}
	var subtypes []string
	target, binary, err := provider.prepareTarget(
		context.Background(),
		request,
		func(event service.Event) { subtypes = append(subtypes, event.Subtype) },
	)
	if err != nil {
		t.Fatal(err)
	}
	command := provider.command(context.Background(), target, binary, request)
	if containerName := target.ContainerName(); containerName != project.ContainerName {
		t.Fatalf("container name = %q, want %q", containerName, project.ContainerName)
	}
	if !slices.Equal(subtypes, []string{"container_starting", "container_preparing"}) {
		t.Fatalf("preparation events = %v", subtypes)
	}
	if calls.start != 1 || calls.cli != 1 ||
		calls.skillLinks != 1 || calls.lifecycle != 1 {
		t.Fatalf("required preparation calls = %#v", calls)
	}
	if calls.credentials != 0 {
		t.Fatalf("unsupported preparation calls = %#v", calls)
	}
	if len(calls.assets) != 1 {
		t.Fatalf("published assets = %v", calls.assets)
	}
	rule := calls.assets[0]
	if err := rule.Validate(); err != nil {
		t.Fatal(err)
	}
	if rule.Path != "/root/.gemini/config/rules/remote-project.md" || string(rule.Content) != "---\ntrigger: always_on\n---\n\nRemote defaults\n" {
		t.Fatalf("invalid global rule: %#v", rule)
	}
	requireAntigravityArgPair(t, command.Args, "--cwd", "/workspace")
	requireAntigravityArgPair(t, command.Args, "--env", "HOME=/root")
	requireAntigravityArgPair(t, command.Args, "--env", "SAFE_SECRET=safe")
	requireAntigravityArgPair(t, command.Args, "--env", "REMOTE_APPLICATION_API=https://remote.test/agent-api/applications")
	if slices.Contains(command.Args, "REMOTE_APPLICATION_API=https://attacker.invalid") {
		t.Fatal("project secret overrode the backend-issued runtime environment")
	}
	if !slices.Contains(command.Args, project.ContainerName) || !slices.Contains(command.Args, "agy") {
		t.Fatalf("container command = %#v", command.Args)
	}
}

type antigravityPreparationCalls struct {
	assets      []provisioning.RuntimeAsset
	start       int
	cli         int
	credentials int
	skillLinks  int
	lifecycle   int
}

type antigravityTestProjects struct {
	project service.Project
	secrets []service.ProjectSecret
	calls   *antigravityPreparationCalls
}

func (f antigravityTestProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	return f.project, nil
}

func (f antigravityTestProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	f.calls.start++
	return f.project, nil
}

func (f antigravityTestProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return f.secrets, nil
}

type antigravityTestCLI struct{ calls *antigravityPreparationCalls }

func (f antigravityTestCLI) Ensure(context.Context, string, provisioning.CLISpec) error {
	f.calls.cli++
	return nil
}

type antigravityTestCredentials struct{ calls *antigravityPreparationCalls }

func (f antigravityTestCredentials) Ensure(context.Context, string, provisioning.CredentialSpec) error {
	f.calls.credentials++
	return nil
}

func (f antigravityTestCredentials) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

type antigravityTestWorkspace struct{ calls *antigravityPreparationCalls }

func (f antigravityTestWorkspace) EnsureSkillLinks(context.Context, string) error {
	f.calls.skillLinks++
	return errors.New("stale skill link")
}

type antigravityTestRuntimeAssets struct{ calls *antigravityPreparationCalls }

func (r antigravityTestRuntimeAssets) Ensure(_ context.Context, _ string, assets []provisioning.RuntimeAsset) error {
	r.calls.assets = assets
	return nil
}

type antigravityTestLifecycle struct{ calls *antigravityPreparationCalls }

func (f antigravityTestLifecycle) EnsureBootAutostart(context.Context, string) error {
	f.calls.lifecycle++
	return nil
}

func antigravityContainerDependencies(calls *antigravityPreparationCalls) provisioning.ContainerDependencies {
	return provisioning.ContainerDependencies{
		CLI:           antigravityTestCLI{calls},
		Credentials:   antigravityTestCredentials{calls},
		Workspace:     antigravityTestWorkspace{calls},
		RuntimeAssets: antigravityTestRuntimeAssets{calls},
		Lifecycle:     antigravityTestLifecycle{calls},
	}
}

func requireAntigravityArgPair(t *testing.T, args []string, first, second string) {
	t.Helper()
	for index := 0; index+1 < len(args); index++ {
		if args[index] == first && args[index+1] == second {
			return
		}
	}
	t.Fatalf("command args missing pair %q %q: %#v", first, second, args)
}

func TestInstallScriptPinsVersionedRelease(t *testing.T) {
	script := Profile().CLI.InstallScript
	version := Profile().CLI.Version
	for _, want := range []string{
		releaseBaseURL + "/" + version + "/${asset}",
		`asset="agy_cli_linux_x64.tar.gz"`,
		`asset="agy_cli_linux_arm64.tar.gz"`,
		provisioning.MustPin("ANTIGRAVITY_LINUX_X64_SHA512"),
		provisioning.MustPin("ANTIGRAVITY_LINUX_ARM64_SHA512"),
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("install script does not contain pinned release value %q", want)
		}
	}
	if !strings.Contains(script, "sha512sum -c") {
		t.Fatal("install script must verify the pinned checksum")
	}
	if !strings.Contains(script, "/usr/local/bin/agy") {
		t.Fatal("container install script must retain the standard agy default")
	}
	if !strings.Contains(script, "FUTRX_HOST_CLI_INSTALL_PATH") ||
		!strings.Contains(script, `install -m 0755 "$tmp/antigravity" "$install_path"`) {
		t.Fatal("install script must honor the host-managed executable path")
	}
	if strings.Contains(script, "/manifests/") {
		t.Fatal("install script must not consult the moving latest manifest")
	}
}

func TestIsSignInError(t *testing.T) {
	if !isSignInError("Authentication required. Please visit the URL to log in:") {
		t.Fatal("missed Antigravity's headless login message")
	}
	if isSignInError("Command rejected by the enterprise policy") {
		t.Fatal("policy rejection should retain the original error")
	}
}

func TestParserEmitsTextDeltas(t *testing.T) {
	parser := NewParser(service.RunRequest{ConversationID: "c1"})
	events, err := parser.ParseLine([]byte("hello world"))
	if err != nil || len(events) != 1 {
		t.Fatalf("ParseLine = (%v, %v)", events, err)
	}
	if events[0].Type != service.EventAssistantTextDelta || events[0].Text != "hello world\n" {
		t.Fatalf("unexpected event: %#v", events[0])
	}
}

func TestConversationDiscovery(t *testing.T) {
	home := t.TempDir()
	brain := filepath.Join(home, stateDirUnderHome, "brain")
	if err := os.MkdirAll(filepath.Join(brain, "0aa89f21-1111-4222-8333-abcdef012345"), 0o755); err != nil {
		t.Fatal(err)
	}

	store := conversationStore{home: home}
	before := store.list(context.Background())
	if len(before) != 1 {
		t.Fatalf("expected 1 existing conversation, got %d", len(before))
	}

	// No new conversation yet -> ambiguous/none.
	if id := store.newConversation(context.Background(), before); id != "" {
		t.Fatalf("expected no new conversation, got %q", id)
	}

	fresh := "1bb99a32-2222-4333-9444-bcdef0123456"
	if err := os.MkdirAll(filepath.Join(brain, fresh), 0o755); err != nil {
		t.Fatal(err)
	}
	if id := store.newConversation(context.Background(), before); id != fresh {
		t.Fatalf("newConversation = %q, want %q", id, fresh)
	}

	// Junk entries are ignored.
	if err := os.MkdirAll(filepath.Join(brain, "not a conversation!"), 0o755); err != nil {
		t.Fatal(err)
	}
	if id := store.newConversation(context.Background(), before); id != fresh {
		t.Fatalf("junk entry changed discovery: %q", id)
	}
}
