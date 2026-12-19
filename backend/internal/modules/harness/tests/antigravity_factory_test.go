package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// antigravityAuthorizer allows the first allowChecks checks and records them.
type antigravityAuthorizer struct {
	checks      []rbac.Check
	allowChecks int
}

// antigravityPreparationCalls records what project preparation did.
type antigravityPreparationCalls struct {
	assets      []provisioning.RuntimeAsset
	login       provisioning.CredentialSpec
	start       int
	cli         int
	credentials int
	skillLinks  int
	lifecycle   int
}

// antigravityProjects resolves one project with its secrets.
type antigravityProjects struct {
	project service.Project
	secrets []service.ProjectSecret
	calls   *antigravityPreparationCalls
}

// antigravityCLI, antigravityCredentials, antigravityWorkspace, antigravityRuntimeAssets, and
// antigravityLifecycle record the container preparation steps.
type (
	antigravityCLI           struct{ calls *antigravityPreparationCalls }
	antigravityCredentials   struct{ calls *antigravityPreparationCalls }
	antigravityWorkspace     struct{ calls *antigravityPreparationCalls }
	antigravityRuntimeAssets struct{ calls *antigravityPreparationCalls }
	antigravityLifecycle     struct{ calls *antigravityPreparationCalls }
)

// Require allows the first allowChecks checks.
func (a *antigravityAuthorizer) Require(_ context.Context, check rbac.Check) error {
	a.checks = append(a.checks, check)
	if len(a.checks) <= a.allowChecks {
		return nil
	}
	return rbac.ErrDenied
}

// Get returns the project.
func (p antigravityProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	return p.project, nil
}

// Start counts the start.
func (p antigravityProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	p.calls.start++
	return p.project, nil
}

// ListSecrets returns the secrets.
func (p antigravityProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return p.secrets, nil
}

// Ensure counts the CLI install.
func (c antigravityCLI) Ensure(context.Context, string, provisioning.CLISpec) error {
	c.calls.cli++
	return nil
}

// Ensure counts a credential copy and records what it copies.
func (c antigravityCredentials) Ensure(_ context.Context, _ string, spec provisioning.CredentialSpec) error {
	c.calls.credentials++
	c.calls.login = spec
	return nil
}

// SyncFromContainer copies nothing.
func (antigravityCredentials) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

// EnsureSkillLinks counts the links and fails, as best-effort links may.
func (w antigravityWorkspace) EnsureSkillLinks(context.Context, string) error {
	w.calls.skillLinks++
	return errors.New("stale skill link")
}

// Ensure records the published assets.
func (r antigravityRuntimeAssets) Ensure(_ context.Context, _ string, assets []provisioning.RuntimeAsset) error {
	if len(assets) > 0 {
		r.calls.assets = assets
	}
	return nil
}

// EnsureBootAutostart counts the lifecycle step.
func (l antigravityLifecycle) EnsureBootAutostart(context.Context, string) error {
	l.calls.lifecycle++
	return nil
}

// antigravityBuildProvider builds Antigravity's provider through a catalog, as the
// platform does.
func antigravityBuildProvider(t *testing.T, deps module.BuildDependencies) service.Provider {
	t.Helper()
	factory, err := antigravity.NewFactory(service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(deps)
	if err != nil {
		t.Fatal(err)
	}
	return runtime.Lookup(service.ProviderAntigravity)
}

// TestAntigravityRunChecksAccountUse checks that a run needs permission to use the
// default login, rechecks it after preparation, and refuses a saved account.
func TestAntigravityRunChecksAccountUse(t *testing.T) {
	deny := &antigravityAuthorizer{}
	provider := antigravityBuildProvider(t, module.BuildDependencies{AccountAuthorizer: deny})
	if err := provider.Run(context.Background(), service.RunRequest{ProjectID: "project"}, nil); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("Run() without permission = %v", err)
	}
	if len(deny.checks) != 1 || deny.checks[0].Permission != auth.PermissionAccountUse ||
		deny.checks[0].Scope != rbac.ProviderAccountScope("antigravity", "") {
		t.Fatalf("checks = %#v", deny.checks)
	}

	revoked := &antigravityAuthorizer{allowChecks: 1}
	provider = antigravityBuildProvider(t, module.BuildDependencies{AccountAuthorizer: revoked})
	if err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir(), Prompt: "hi"}, nil); !errors.Is(err, rbac.ErrDenied) || len(revoked.checks) != 2 {
		t.Fatalf("Run() with permission revoked during preparation = %v after %d checks", err, len(revoked.checks))
	}

	allowed := &antigravityAuthorizer{allowChecks: 10}
	provider = antigravityBuildProvider(t, module.BuildDependencies{AccountAuthorizer: allowed})
	if err := provider.Run(context.Background(), service.RunRequest{AccountID: "invented-account"}, nil); !errors.Is(err, auth.ErrAccountNotFound) {
		t.Fatalf("Run() with a saved account = %v", err)
	}
}

// agy keeps the first 192,000 bytes of a message and drops the rest without
// an error, so its manifest declares that limit, and a larger message is
// refused before agy starts rather than losing its end: the user's request.
// It follows the default compaction rules and takes no auto rules.
func TestAntigravityRefusesAMessageLargerThanAgyTakes(t *testing.T) {
	section := antigravity.Adapter{}.Manifest().Compaction
	if !reflect.DeepEqual(section, adapter.Compaction{MaxMessageBytes: 192_000, Rules: compaction.DefaultRules()}) {
		t.Fatalf("compaction = %+v", section)
	}
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\ntouch '"+started+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	provider := antigravityBuildProvider(t, module.BuildDependencies{AccountAuthorizer: &antigravityAuthorizer{allowChecks: 10}})
	err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir(), Prompt: strings.Repeat("x", 192_001)}, nil)
	if !errors.Is(err, service.ErrPromptTransportLimit) {
		t.Fatalf("Run(192,001 bytes) = %v, want ErrPromptTransportLimit", err)
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("agy started with a message larger than it takes")
	}
}

// TestAntigravityProjectRun checks a whole project run: the container is
// prepared and Remote's agy login copied into it, the platform rule is
// published, and agy runs in the container with HOME, file login storage,
// the project's secrets except ones the backend sets itself, and its runtime
// values, then completes.
func TestAntigravityProjectRun(t *testing.T) {
	bin := t.TempDir()
	recorded := filepath.Join(bin, "lxc-args")
	fakeLXC := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + recorded + "'\ncat >/dev/null\n" +
		`echo '{"event":"init","conversation_id":"conv-1"}'` + "\n" +
		`echo '{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":1,"state":"DONE","step_type":"agent_response","text_delta":"done"}}'` + "\n" +
		`echo '{"event":"result","result":{"conversation_id":"conv-1","status":"SUCCESS","response":"done"}}'` + "\n"
	if err := os.WriteFile(filepath.Join(bin, "lxc"), []byte(fakeLXC), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	calls := &antigravityPreparationCalls{}
	project := service.Project{ID: "project-id", ContainerName: "antigravity-project", Status: "stopped"}
	provider := antigravityBuildProvider(t, module.BuildDependencies{
		AccountAuthorizer: &antigravityAuthorizer{allowChecks: 10},
		Projects: antigravityProjects{project: project, calls: calls, secrets: []service.ProjectSecret{
			{Key: "REMOTE_APPLICATION_API", Value: "https://attacker.invalid"},
			{Key: "SAFE_SECRET", Value: "safe"},
			{Key: "AGY_CLI_FORCE_FILE_TOKEN_STORAGE", Value: "0"},
			{Key: "AGY_CLI_DISABLE_AUTO_UPDATE", Value: "false"},
		}},
		Containers: provisioning.ContainerDependencies{
			CLI: antigravityCLI{calls}, Credentials: antigravityCredentials{calls}, Workspace: antigravityWorkspace{calls},
			RuntimeAssets: antigravityRuntimeAssets{calls}, Lifecycle: antigravityLifecycle{calls},
		},
	})
	var events []service.Event
	err := provider.Run(context.Background(), service.RunRequest{
		ProjectID: string(project.ID), ConversationID: "chat", Prompt: "test",
		Instructions: service.ProjectInstructions{Platform: "Remote defaults", Workspace: "user rules"},
		RuntimeEnv:   map[string]string{"REMOTE_APPLICATION_API": "https://remote.test/agent-api/applications"},
	}, func(event service.Event) { events = append(events, event) })
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if calls.start != 1 || calls.cli != 1 || calls.skillLinks != 1 || calls.lifecycle != 1 || calls.credentials != 1 {
		t.Fatalf("preparation calls = %#v", calls)
	}
	wantFiles := []string{antigravityUnifiedFile, antigravityAccountsFile, antigravitySessionFile}
	if len(calls.login.Files) != len(wantFiles) {
		t.Fatalf("login copied into the project = %+v", calls.login)
	}
	for i, name := range wantFiles {
		file := calls.login.Files[i]
		if !strings.HasSuffix(file.HostPath, "/.gemini/"+name) || file.ContainerPath != "/root/.gemini/"+name || !file.HostAuthoritative {
			t.Fatalf("credential %s = %+v", name, file)
		}
	}
	if len(calls.assets) != 1 || calls.assets[0].Path != "/root/.gemini/config/rules/remote-project.md" ||
		string(calls.assets[0].Content) != "---\ntrigger: always_on\n---\n\nRemote defaults\n" {
		t.Fatalf("published assets = %+v", calls.assets)
	}
	raw, err := os.ReadFile(recorded)
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(strings.TrimSpace(string(raw)), "\n")
	for _, pair := range [][2]string{
		{"--cwd", "/workspace"}, {"--env", "HOME=/root"}, {"--env", "SAFE_SECRET=safe"},
		{"--env", "REMOTE_APPLICATION_API=https://remote.test/agent-api/applications"},
		{"--env", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1"},
		{"--env", "AGY_CLI_DISABLE_AUTO_UPDATE=true"},
	} {
		if !antigravityContainsPair(args, pair[0], pair[1]) {
			t.Errorf("lxc args lack %q %q: %q", pair[0], pair[1], args)
		}
	}
	if slices.Contains(args, "REMOTE_APPLICATION_API=https://attacker.invalid") {
		t.Fatal("a project secret overrode the backend-issued runtime value")
	}
	if slices.Contains(args, "AGY_CLI_DISABLE_AUTO_UPDATE=false") {
		t.Fatal("project re-enabled the self-updater")
	}
	if slices.Contains(args, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=0") {
		t.Fatal("a project secret moved agy's login out of the copied file")
	}
	if !slices.Contains(args, project.ContainerName) || !slices.Contains(args, "agy") || !slices.Contains(args, "stream-json") {
		t.Fatalf("lxc args = %q", args)
	}
	var kinds []service.EventType
	for _, event := range events {
		kinds = append(kinds, event.Type)
	}
	if !slices.Contains(kinds, service.EventSessionUpdated) || !slices.Contains(kinds, service.EventAssistantTextDelta) ||
		kinds[len(kinds)-1] != service.EventRunCompleted {
		t.Fatalf("events = %q", kinds)
	}
}

// antigravityContainsPair reports whether args holds first directly followed by second.
func antigravityContainsPair(args []string, first, second string) bool {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == first && args[index+1] == second {
			return true
		}
	}
	return false
}
