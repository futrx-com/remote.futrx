package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/skillfolders"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/skills"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// skillsProjects is one project, at workspace, that only member may use.
type skillsProjects struct {
	workspace string
	member    string
}

// skillsSession signs in as email.
type skillsSession struct{ email string }

// skillsLinkFailure fails to link a project's skills.
type skillsLinkFailure struct{}

// Get returns the project "p", and project.ErrNotFound for any other.
func (p skillsProjects) Get(_ context.Context, id projectservice.ID) (projectservice.Meta, error) {
	if id != "p" {
		return projectservice.Meta{}, project.ErrNotFound
	}
	return projectservice.Meta{ID: id, Cwd: p.workspace}, nil
}

// HasAccess lets only the member in.
func (p skillsProjects) HasAccess(_ context.Context, _ projectservice.ID, email string) (bool, error) {
	return email == p.member, nil
}

// CurrentSession returns the signed-in user, or none.
func (s skillsSession) CurrentSession(context.Context, string) (*authservice.Session, error) {
	if s.email == "" {
		return nil, errors.New("signed out")
	}
	return &authservice.Session{Email: s.email}, nil
}

// IsAdmin says no one is.
func (skillsSession) IsAdmin(context.Context, string) (bool, error) { return false, nil }

// EnsureSkillLinks fails.
func (skillsLinkFailure) EnsureSkillLinks(context.Context, string) error {
	return errors.New("cannot link skills")
}

// skillsWrite writes a SKILL.md named name under dir.
func skillsWrite(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: " + name + "\ndescription: " + name + " skill\n---\n"
	if err := os.WriteFile(filepath.Join(dir, skills.FileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// skillsLink links link to target.
func skillsLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// skillsCatalog builds Claude, Kimi, and Antigravity for a server whose home
// is home, as the platform does, and their skills catalog for a member of
// the project at workspace.
func skillsCatalog(t *testing.T, home, workspace string) *skills.Catalog {
	t.Helper()
	host := service.HostEnvironment{Home: home, Environ: func() []string { return nil }}
	var factories []module.Factory
	for _, build := range []module.FactoryBuilder{claude.NewFactory, kimi.NewFactory, antigravity.NewFactory} {
		factory, err := build(host)
		if err != nil {
			t.Fatal(err)
		}
		factories = append(factories, factory)
	}
	catalog, err := module.NewCatalog(factories...)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{})
	if err != nil {
		t.Fatal(err)
	}
	return skills.NewCatalog(runtime, skillfolders.Scanner{}, skillsProjects{workspace: workspace, member: "ana@example.com"}, skillsSession{email: "ana@example.com"})
}

// skillsListed lists provider's skills, in project "p" when project is set,
// as "command/source" pairs.
func skillsListed(t *testing.T, catalog *skills.Catalog, provider service.ProviderID, project bool) []string {
	t.Helper()
	query := skills.ListQuery{Provider: provider}
	if project {
		query.ProjectID = "p"
	}
	found, err := catalog.List(context.Background(), query)
	if err != nil {
		t.Fatalf("List(%s, project %v) = %v", provider, project, err)
	}
	var listed []string
	for _, skill := range found {
		if skill.Provider != provider {
			t.Fatalf("skill %+v is not %s's", skill, provider)
		}
		listed = append(listed, skill.Command+"/"+skill.Source)
	}
	slices.Sort(listed)
	return listed
}

// Each harness offers the skills its CLI reads, from the folders its adapter
// declares from the CLI's documentation. On the server: Claude's home with
// its synced account skills, Kimi's home and the user's .agents/skills, and
// agy's config folder, never a CLI's hidden bundled skills. In a project:
// the project's .agents/skills, which every CLI sees (Claude through its
// .claude/skills link), linked skill folders, the CLI's own workspace
// folders, the skills Remote ships, marked as Remote's whether published
// yet or not, and only the server skills that follow the login (Claude's
// synced ones), never the server's own.
func TestSkillCatalogListsWhatEachCLIReads(t *testing.T) {
	home, workspace, outside := t.TempDir(), t.TempDir(), t.TempDir()
	skillsWrite(t, filepath.Join(home, ".claude", "skills", "personal"), "personal")
	skillsWrite(t, filepath.Join(home, ".claude", "skills", "synced", "account-1", "pdf"), "pdf")
	skillsWrite(t, filepath.Join(home, ".claude", "skills", ".system", "bundled"), "bundled")
	skillsWrite(t, filepath.Join(home, ".kimi-code", "skills", "kimi-personal"), "kimi-personal")
	skillsWrite(t, filepath.Join(home, ".agents", "skills", "server-skill"), "server-skill")
	skillsWrite(t, filepath.Join(home, ".gemini", "config", "skills", "agy-global"), "agy-global")
	skillsWrite(t, filepath.Join(workspace, ".agents", "skills", "browser"), "browser")
	skillsWrite(t, filepath.Join(outside, "linked"), "linked")
	skillsLink(t, filepath.Join(outside, "linked"), filepath.Join(workspace, ".agents", "skills", "linked"))
	skillsLink(t, "../.agents/skills", filepath.Join(workspace, ".claude", "skills"))
	skillsWrite(t, filepath.Join(workspace, ".kimi-code", "skills", "kimi-project"), "kimi-project")
	shipped := provisioning.DefaultSkills()
	if len(shipped) == 0 {
		t.Fatal("Remote ships no skills to test with")
	}
	// The first shipped skill is already published to the project.
	skillsWrite(t, filepath.Join(workspace, ".agents", "skills", shipped[0].Command), shipped[0].Command)
	var remote []string
	for _, skill := range shipped {
		remote = append(remote, skill.Command+"/"+service.SkillSourceRemote)
	}
	catalog := skillsCatalog(t, home, workspace)
	project := []string{"browser/project", "linked/project"}
	for _, c := range []struct {
		provider service.ProviderID
		project  bool
		want     []string
	}{
		{service.ProviderClaude, false, []string{"pdf/user", "personal/user"}},
		{service.ProviderKimi, false, []string{"kimi-personal/user", "server-skill/user"}},
		{service.ProviderAntigravity, false, []string{"agy-global/user"}},
		{service.ProviderClaude, true, append(append([]string{"pdf/user"}, project...), remote...)},
		{service.ProviderKimi, true, append(append([]string{"kimi-project/project"}, project...), remote...)},
		{service.ProviderAntigravity, true, append(slices.Clone(project), remote...)},
	} {
		slices.Sort(c.want)
		if got := skillsListed(t, catalog, c.provider, c.project); !slices.Equal(got, c.want) {
			t.Errorf("%s (project %v) skills = %q, want %q", c.provider, c.project, got, c.want)
		}
	}
}

// A project's skills are only for those who may use the project, and a
// harness must be registered and run where the chat is.
func TestSkillCatalogChecksTheCallerAndTheHarness(t *testing.T) {
	catalog := skillsCatalog(t, t.TempDir(), t.TempDir())
	for _, c := range []struct {
		query skills.ListQuery
		want  error
	}{
		{skills.ListQuery{Provider: service.ProviderKimi, ProjectID: "missing"}, skills.ErrProjectNotFound},
		{skills.ListQuery{Provider: "future-agent"}, skills.ErrInvalidProvider},
		{skills.ListQuery{Provider: service.ProviderMiniMax, ProjectID: "p"}, skills.ErrInvalidProvider},
	} {
		if _, err := catalog.List(context.Background(), c.query); !errors.Is(err, c.want) {
			t.Errorf("List(%+v) = %v, want %v", c.query, err, c.want)
		}
	}
	strangers := skills.NewCatalog(nil, nil, skillsProjects{member: "ana@example.com"}, skillsSession{email: "bo@example.com"})
	if _, err := strangers.List(context.Background(), skills.ListQuery{Provider: service.ProviderKimi, ProjectID: "p"}); !errors.Is(err, skills.ErrProjectAccessDenied) {
		t.Errorf("List(not a member) = %v", err)
	}
	signedOut := skills.NewCatalog(nil, nil, skillsProjects{member: "ana@example.com"}, skillsSession{})
	if _, err := signedOut.List(context.Background(), skills.ListQuery{Provider: service.ProviderKimi, ProjectID: "p"}); !errors.Is(err, skills.ErrAuthenticationRequired) {
		t.Errorf("List(signed out) = %v", err)
	}
}

// skillsRun is a run of prompt with the selected skills a and b.
func skillsRun(prompt string) adapter.Run {
	return adapter.Run{
		Request: service.RunRequest{Prompt: prompt},
		Message: adapter.Message{Parts: []adapter.Part{
			{Kind: adapter.PartSkill, Name: "a"}, {Kind: adapter.PartSkill, Name: "b"}, {Kind: adapter.PartSkill, Name: "a"},
			{Kind: adapter.PartText, Text: prompt},
		}},
	}
}

// Each harness invokes the selected skills the way its CLI documents, each
// once, ahead of the prompt and any history a handoff put in it:
//   - Claude Code runs only the slash command starting a `claude -p` message,
//     so the first skill starts it and the others are named after it.
//   - Kimi activates every /skill:<name> after whitespace, also in print
//     mode, so the prompt passed on the command line or stdin names them all.
//   - agy expands the slash commands starting a message, also over its
//     stream-json input.
//   - Codex resolves a $<name> mention anywhere in the message.
func TestEachHarnessInvokesSkillsItsCLIsWay(t *testing.T) {
	prompt := "Previous conversation recorded by Remote follows as JSON.\n\nCurrent user request:\nbuild the UI"
	output, err := claude.Adapter{}.NewProtocol(skillsRun(prompt)).Start()
	if want := "/a\n\nAlso use these skills: /b\n\n" + prompt; err != nil || len(output.Writes) != 1 || string(output.Writes[0]) != want {
		t.Errorf("Claude's stdin = %q, %v; want %q", output.Writes, err, want)
	}

	kimiPrompt := "Use these skills: /skill:a /skill:b\n\n" + prompt
	spec, err := kimi.Adapter{}.Launch(skillsRun(prompt), adapter.LaunchContext{Scope: adapter.ScopeHost})
	if err != nil || len(spec.Args) < 2 || spec.Args[1] != kimiPrompt {
		t.Errorf("Kimi's args = %q, %v; want -p %q", spec.Args, err, kimiPrompt)
	}
	large := strings.Repeat("x", 121<<10)
	output, err = kimi.Adapter{}.NewProtocol(skillsRun(large)).Start()
	if err != nil || len(output.Writes) != 1 || string(output.Writes[0]) != "Use these skills: /skill:a /skill:b\n\n"+large {
		t.Errorf("Kimi's stdin for a large prompt starts %q, %v", string(output.Writes[0])[:60], err)
	}

	output, err = antigravity.Adapter{}.NewProtocol(skillsRun(prompt)).Start()
	var input struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err != nil || len(output.Writes) != 1 || json.Unmarshal(output.Writes[0], &input) != nil || input.Message.Content != "/a /b\n\n"+prompt {
		t.Errorf("agy's input = %q, %v", output.Writes, err)
	}

	if got := codexharness.PromptWithSkills([]string{"a", "b"}, "ship it"); got != "Use these skills for this request: $a $b\n\nship it" {
		t.Errorf("Codex prompt = %q", got)
	}
	for name, render := range map[string]func() (adapter.Output, error){
		"Claude": claude.Adapter{}.NewProtocol(adapter.Run{Request: service.RunRequest{Prompt: "hi"}, Message: adapter.TextMessage("hi")}).Start,
		"Kimi":   kimi.Adapter{}.NewProtocol(adapter.Run{Request: service.RunRequest{Prompt: strings.Repeat("y", 121<<10)}, Message: adapter.TextMessage("y")}).Start,
	} {
		if output, err := render(); err != nil || strings.Contains(string(output.Writes[0]), "skills") {
			t.Errorf("%s without skills wrote %q, %v", name, output.Writes, err)
		}
	}
}

// runnerSkillsAdapter records the skills each run's message holds.
type runnerSkillsAdapter struct {
	runnerBridgeAdapter
	seen *[]string
}

// Launch records the run's skills.
func (a runnerSkillsAdapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	*a.seen = run.Message.Skills()
	return a.runnerBridgeAdapter.Launch(run, at)
}

// The bridge hands a run's selected skills to the adapter as skill parts of
// its message, before the prompt, for the adapter to invoke.
func TestRunnerHandsTheAdapterTheSelectedSkills(t *testing.T) {
	runnerInstallFakeCLI(t, `read prompt; echo "text:$prompt"; echo done`)
	var seen []string
	provider, _ := runnerBridgedProvider(t, runnerSkillsAdapter{seen: &seen}, true)
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello", Skills: []string{"review", "deploy"}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seen, []string{"review", "deploy"}) {
		t.Fatalf("the adapter got skills %q", seen)
	}
}

// Claude reads a project's skills only through its .claude/skills link to
// the project's .agents/skills, so a Claude project run fails when the link
// cannot be made; Kimi reads .agents/skills itself, so a failed link does
// not stop its run.
func TestSkillLinksAreRequiredOnlyForACLIThatNeedsThem(t *testing.T) {
	running := service.Project{ID: "p", ContainerName: "agent-project", Status: service.ProjectStatusRunning}
	dependencies := claudeContainerDependencies()
	dependencies.Workspace = skillsLinkFailure{}
	provider := claudeNewTestProvider(claudeFakeClaudeProjects{project: running}, dependencies)
	if err := provider.Run(context.Background(), service.RunRequest{ProjectID: "p", Prompt: "hi"}, nil); err == nil || !strings.Contains(err.Error(), "skill links") {
		t.Fatalf("Claude's run with no skills link = %v", err)
	}

	kimiInstallRecordingCLI(t)
	containers := &kimiFakeContainers{}
	kimiDependencies := containers.dependencies()
	kimiDependencies.Workspace = skillsLinkFailure{}
	kimiProvider := kimiNewProvider(t, module.BuildDependencies{
		Projects:          kimiFakeProjects{project: running},
		Containers:        kimiDependencies,
		AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 4},
	})
	if err := kimiProvider.Run(context.Background(), service.RunRequest{ProjectID: "p", Prompt: "hi"}, nil); err != nil {
		t.Fatalf("Kimi's run with no skills link = %v", err)
	}
}
