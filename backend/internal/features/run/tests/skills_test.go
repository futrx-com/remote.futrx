package tests

import (
	"context"
	"strings"
	"testing"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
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
		ID:    harnessservice.ProviderCodex,
		Label: "Codex",
		Features: harnessmodule.Features{
			Skills:           harnessmodule.SkillsDollarMention,
			ApplicationTools: true,
		},
	}}
}

// promptWithSelectedSkills runs prompt on a chat of provider with skills
// selected, for a module that triggers skills with strategy, and returns the
// prompt the provider was given.
func promptWithSelectedSkills(
	t *testing.T,
	strategy harnessmodule.SkillStrategy,
	label string,
	provider harnessservice.ProviderID,
	skills []servicechat.SkillRef,
	projectScoped bool,
	prompt string,
) string {
	t.Helper()
	store := newMemoryChats()
	meta := servicechat.Meta{ID: "abcdef12", Provider: provider, SelectedSkills: skills}
	if projectScoped {
		meta.ProjectID = "p1"
	}
	if _, err := store.Create(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	agent := &scriptedProvider{id: provider, events: []harnessservice.Event{{Type: harnessservice.EventRunCompleted}}}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(agent); err != nil {
		t.Fatal(err)
	}
	policy := testHarnessPolicy{string(provider): {ID: provider, Label: label, Features: harnessmodule.Features{Skills: strategy}}}
	handle, err := service.New(store, nil, nil, registry, service.WithHarnessPolicy(policy)).Start(service.StartInput{ChatID: meta.ID, Prompt: prompt}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := awaitIdle(t, handle); result.Err != nil {
		t.Fatal(result.Err)
	}
	return agent.requests[0].Prompt
}

func TestPromptWithSelectedSkillsPrefixesClaudeSlashCommands(t *testing.T) {
	got := promptWithSelectedSkills(t, harnessmodule.SkillsSlashCommand, "Claude", harnessservice.ProviderClaude, []servicechat.SkillRef{
		{Name: "Frontend Design", Command: "frontend-design", Provider: servicechat.ProviderClaude},
	}, true, "build the UI")

	want := "/frontend-design\n\nbuild the UI"
	if got != want {
		t.Fatalf("prompt = %q, want %q", got, want)
	}
}

func TestPromptWithSelectedSkillsPrefixesCodexDollarTriggers(t *testing.T) {
	got := promptWithSelectedSkills(t, harnessmodule.SkillsDollarMention, "Codex", harnessservice.ProviderCodex, []servicechat.SkillRef{
		{Name: "Frontend Design", Command: "frontend-design", Provider: servicechat.ProviderCodex},
		{Name: "Review", Command: "review", Provider: servicechat.ProviderCodex},
	}, true, "build the UI")

	if !strings.HasPrefix(got, "Use these Codex skills for this request: $frontend-design $review\n\n") {
		t.Fatalf("missing codex skill prefix: %q", got)
	}
	if !strings.HasSuffix(got, "build the UI") {
		t.Fatalf("missing original prompt: %q", got)
	}
}

func TestPromptWithSelectedSkillsFiltersOtherProviders(t *testing.T) {
	got := promptWithSelectedSkills(t, harnessmodule.SkillsDollarMention, "Codex", harnessservice.ProviderCodex, []servicechat.SkillRef{
		{Name: "Claude Only", Command: "claude-only", Provider: servicechat.ProviderClaude},
	}, true, "ship it")

	if got != "ship it" {
		t.Fatalf("prompt = %q", got)
	}
}

func TestPromptWithSelectedSkillsLoadsScheduledTasksForKimi(t *testing.T) {
	got := promptWithSelectedSkills(t, harnessmodule.SkillsInstructions, "Kimi", harnessservice.ProviderKimi, []servicechat.SkillRef{{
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
	got := promptWithSelectedSkills(t, harnessmodule.SkillsDollarMention, "Codex", harnessservice.ProviderCodex, []servicechat.SkillRef{
		{Name: "Frontend Design", Provider: servicechat.ProviderCodex},
	}, true, "ship it")

	if !strings.Contains(got, "$Frontend-Design") {
		t.Fatalf("prompt = %q", got)
	}
}

func TestPromptWithSelectedSkillsSupportsFutureInstructionAgent(t *testing.T) {
	got := promptWithSelectedSkills(
		t,
		harnessmodule.SkillsInstructions,
		"Future Agent",
		"future-agent",
		[]servicechat.SkillRef{{Name: "Review", Command: "review", Provider: "future-agent"}},
		false,
		"ship it",
	)
	if !strings.Contains(got, "/root/.agents/skills/review/SKILL.md") {
		t.Fatalf("future-agent prompt missing skill instructions: %q", got)
	}
}
