package antigravity

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// countingAuthorizer allows the first allowChecks checks and records them.
type countingAuthorizer struct {
	checks      []rbac.Check
	allowChecks int
}

// preparationCalls records what project preparation did.
type preparationCalls struct {
	assets      []provisioning.RuntimeAsset
	start       int
	cli         int
	credentials int
	skillLinks  int
	lifecycle   int
}

// testProjects resolves one project with its secrets.
type testProjects struct {
	project service.Project
	secrets []service.ProjectSecret
	calls   *preparationCalls
}

// testCLI, testCredentials, testWorkspace, testRuntimeAssets, and
// testLifecycle record the container preparation steps.
type (
	testCLI           struct{ calls *preparationCalls }
	testCredentials   struct{ calls *preparationCalls }
	testWorkspace     struct{ calls *preparationCalls }
	testRuntimeAssets struct{ calls *preparationCalls }
	testLifecycle     struct{ calls *preparationCalls }
)

// Require allows the first allowChecks checks.
func (a *countingAuthorizer) Require(_ context.Context, check rbac.Check) error {
	a.checks = append(a.checks, check)
	if len(a.checks) <= a.allowChecks {
		return nil
	}
	return rbac.ErrDenied
}

// Get returns the project.
func (p testProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	return p.project, nil
}

// Start counts the start.
func (p testProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	p.calls.start++
	return p.project, nil
}

// ListSecrets returns the secrets.
func (p testProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return p.secrets, nil
}

// Ensure counts the CLI install.
func (c testCLI) Ensure(context.Context, string, provisioning.CLISpec) error {
	c.calls.cli++
	return nil
}

// Ensure counts a credential copy.
func (c testCredentials) Ensure(context.Context, string, provisioning.CredentialSpec) error {
	c.calls.credentials++
	return nil
}

// SyncFromContainer copies nothing.
func (testCredentials) SyncFromContainer(context.Context, string, provisioning.CredentialSpec) error {
	return nil
}

// EnsureSkillLinks counts the links and fails, as best-effort links may.
func (w testWorkspace) EnsureSkillLinks(context.Context, string) error {
	w.calls.skillLinks++
	return errors.New("stale skill link")
}

// Ensure records the published assets.
func (r testRuntimeAssets) Ensure(_ context.Context, _ string, assets []provisioning.RuntimeAsset) error {
	if len(assets) > 0 {
		r.calls.assets = assets
	}
	return nil
}

// EnsureBootAutostart counts the lifecycle step.
func (l testLifecycle) EnsureBootAutostart(context.Context, string) error {
	l.calls.lifecycle++
	return nil
}

// buildProvider builds Antigravity's provider through a catalog, as the
// platform does.
func buildProvider(t *testing.T, deps module.BuildDependencies) service.Provider {
	t.Helper()
	factory, err := NewFactory(service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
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

// TestRunChecksAccountUse checks that a run needs permission to use the
// default login, rechecks it after preparation, and refuses a saved account.
func TestRunChecksAccountUse(t *testing.T) {
	deny := &countingAuthorizer{}
	provider := buildProvider(t, module.BuildDependencies{AccountAuthorizer: deny})
	if err := provider.Run(context.Background(), service.RunRequest{ProjectID: "project"}, nil); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("Run() without permission = %v", err)
	}
	if len(deny.checks) != 1 || deny.checks[0].Permission != auth.PermissionAccountUse ||
		deny.checks[0].Scope != rbac.ProviderAccountScope("antigravity", "") {
		t.Fatalf("checks = %#v", deny.checks)
	}

	revoked := &countingAuthorizer{allowChecks: 1}
	provider = buildProvider(t, module.BuildDependencies{AccountAuthorizer: revoked})
	if err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir(), Prompt: "hi"}, nil); !errors.Is(err, rbac.ErrDenied) || len(revoked.checks) != 2 {
		t.Fatalf("Run() with permission revoked during preparation = %v after %d checks", err, len(revoked.checks))
	}

	allowed := &countingAuthorizer{allowChecks: 10}
	provider = buildProvider(t, module.BuildDependencies{AccountAuthorizer: allowed})
	if err := provider.Run(context.Background(), service.RunRequest{AccountID: "invented-account"}, nil); !errors.Is(err, auth.ErrAccountNotFound) {
		t.Fatalf("Run() with a saved account = %v", err)
	}
}

// TestProjectRun checks a whole project run: the container is prepared
// without credentials, the platform rule is published, and agy runs in the
// container with HOME, the project's secrets except one the backend issues
// itself, and its runtime values, then completes.
func TestProjectRun(t *testing.T) {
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

	calls := &preparationCalls{}
	project := service.Project{ID: "project-id", ContainerName: "antigravity-project", Status: "stopped"}
	provider := buildProvider(t, module.BuildDependencies{
		AccountAuthorizer: &countingAuthorizer{allowChecks: 10},
		Projects: testProjects{project: project, calls: calls, secrets: []service.ProjectSecret{
			{Key: "REMOTE_APPLICATION_API", Value: "https://attacker.invalid"},
			{Key: "SAFE_SECRET", Value: "safe"},
		}},
		Containers: provisioning.ContainerDependencies{
			CLI: testCLI{calls}, Credentials: testCredentials{calls}, Workspace: testWorkspace{calls},
			RuntimeAssets: testRuntimeAssets{calls}, Lifecycle: testLifecycle{calls},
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
	} {
		if !containsPair(args, pair[0], pair[1]) {
			t.Errorf("lxc args lack %q %q: %q", pair[0], pair[1], args)
		}
	}
	if slices.Contains(args, "REMOTE_APPLICATION_API=https://attacker.invalid") {
		t.Fatal("a project secret overrode the backend-issued runtime value")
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

// containsPair reports whether args holds first directly followed by second.
func containsPair(args []string, first, second string) bool {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == first && args[index+1] == second {
			return true
		}
	}
	return false
}
