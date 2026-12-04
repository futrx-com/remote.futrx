package prompt

import (
	"context"
	"slices"
	"strings"
	"testing"

	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/service/harness/module"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

type testHarnessPolicy map[string]harnessmodule.Descriptor

func (p testHarnessPolicy) Descriptor(provider string) (harnessmodule.Descriptor, bool) {
	descriptor, ok := p[provider]
	return descriptor, ok
}

func (p testHarnessPolicy) SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool {
	descriptor, ok := p[provider]
	if !ok {
		return false
	}
	if len(descriptor.ExecutionScopes) == 0 {
		return true
	}
	for _, configured := range descriptor.ExecutionScopes {
		if configured == scope {
			return true
		}
	}
	return false
}

func codexTestHarnessPolicy() testHarnessPolicy {
	return testHarnessPolicy{"codex": {
		ID:    harness.ProviderCodex,
		Label: "Codex",
		Features: harnessmodule.Features{
			Skills:           harnessmodule.SkillsDollarMention,
			BrowserTools:     true,
			ApplicationTools: true,
		},
	}}
}

func TestPromptWithSelectedSkillsPrefixesClaudeSlashCommands(t *testing.T) {
	got := promptWithSelectedSkills(harnessmodule.SkillsSlashCommand, harness.ProviderClaude, []servicechat.SkillRef{
		{Name: "Frontend Design", Command: "frontend-design", Provider: servicechat.ProviderClaude},
	}, true, "build the UI")

	want := "/frontend-design\n\nbuild the UI"
	if got != want {
		t.Fatalf("prompt = %q, want %q", got, want)
	}
}

func TestPromptWithSelectedSkillsFiltersOtherProviders(t *testing.T) {
	got := promptWithSelectedSkills(harnessmodule.SkillsSlashCommand, harness.ProviderCodex, []servicechat.SkillRef{
		{Name: "Claude Only", Command: "claude-only", Provider: servicechat.ProviderClaude},
	}, true, "ship it")

	if got != "ship it" {
		t.Fatalf("prompt = %q", got)
	}
}

func TestPromptWithSelectedSkillsLoadsScheduledTasksForKimi(t *testing.T) {
	got := promptWithSelectedSkills(harnessmodule.SkillsInstructions, harness.ProviderKimi, []servicechat.SkillRef{{
		Name:     "Scheduled Tasks",
		Command:  "scheduled-tasks",
		Provider: servicechat.ProviderKimi,
	}}, true, "watch the deploy")

	if !strings.Contains(got, "/workspace/.agents/skills/scheduled-tasks/SKILL.md") {
		t.Fatalf("Kimi prompt missing scheduled-task skill path: %q", got)
	}
	if !strings.HasSuffix(got, "watch the deploy") {
		t.Fatalf("Kimi prompt missing user request: %q", got)
	}
}

func TestSkillTriggerNameFallsBackToSingleToken(t *testing.T) {
	got := promptWithSelectedSkills(harnessmodule.SkillsSlashCommand, harness.ProviderCodex, []servicechat.SkillRef{
		{Name: "Frontend Design", Provider: servicechat.ProviderCodex},
	}, true, "ship it")

	if !strings.Contains(got, "/Frontend-Design") {
		t.Fatalf("prompt = %q", got)
	}
}

func TestPromptWithSelectedSkillsSupportsFutureInstructionAgent(t *testing.T) {
	got := promptWithSelectedSkills(
		harnessmodule.SkillsInstructions,
		"future-agent",
		[]servicechat.SkillRef{{Name: "Review", Command: "review", Provider: "future-agent"}},
		false,
		"ship it",
	)
	if !strings.Contains(got, "/root/.agents/skills/review/SKILL.md") {
		t.Fatalf("future-agent prompt missing skill instructions: %q", got)
	}
}

func TestHasBrowserSkill(t *testing.T) {
	if !hasBrowserSkill([]servicechat.SkillRef{{Name: "Browser", Command: "browser"}}) {
		t.Fatal("expected browser skill command to enable browser tools")
	}
	if hasBrowserSkill([]servicechat.SkillRef{{Name: "Review", Command: "review"}}) {
		t.Fatal("non-browser skill should not enable browser tools")
	}
}

func TestRequestedSkillsStayWithTheirMessage(t *testing.T) {
	ctx := context.Background()
	store, err := sqlitechat.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	meta, err := store.Create(ctx, servicechat.Meta{ID: "abcdef42", Provider: harness.ProviderCodex, Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	provider := &applicationPromptProvider{}
	registry := harness.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	service := New(store, nil, nil, nil, registry, WithHarnessPolicy(codexTestHarnessPolicy()))

	turns := []struct {
		text    string
		skills  []servicechat.SkillRef
		browser bool
	}{
		{"review this", []servicechat.SkillRef{{Name: "review"}}, false},
		{"open the page", []servicechat.SkillRef{{Name: "browser"}}, true},
		{"click the link", []servicechat.SkillRef{}, true},
	}
	for i, turn := range turns {
		handle, err := service.Start(StartInput{ChatID: meta.ID, Prompt: turn.text, RequestedSkills: turn.skills}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for result := range handle.Done {
			if result.Err != nil {
				t.Fatal(result.Err)
			}
		}
		request := provider.request(t, i)
		if !slices.Equal(request.RequestedSkills, servicechat.NormalizeSelectedSkills(turn.skills, meta.Provider)) || request.EnableBrowser != turn.browser {
			t.Fatalf("turn %d: skills %#v, browser %v", i, request.RequestedSkills, request.EnableBrowser)
		}
	}
	page, err := store.ReadTranscriptPage(ctx, meta.ID, servicechat.TranscriptPageQuery{})
	if err != nil {
		t.Fatal(err)
	}
	i := 0
	for _, turn := range page.Turns {
		for _, event := range turn.Events {
			if event.Type != "user" {
				continue
			}
			if i >= len(turns) || event.Text != turns[i].text || !slices.Equal(event.RequestedSkills, servicechat.NormalizeSelectedSkills(turns[i].skills, meta.Provider)) {
				t.Fatalf("unexpected stored user event: %#v", event)
			}
			i++
		}
	}
	if i != len(turns) {
		t.Fatalf("got %d user events", i)
	}
}
