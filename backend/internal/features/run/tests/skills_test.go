package tests

import (
	"context"
	"slices"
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

// requestWithSelectedSkills runs prompt on a chat of provider with skills
// selected, for a module whose skill strategy is strategy, and returns the
// request the provider was given.
func requestWithSelectedSkills(
	t *testing.T,
	strategy harnessmodule.SkillStrategy,
	provider harnessservice.ProviderID,
	skills []servicechat.SkillRef,
	prompt string,
) harnessservice.RunRequest {
	t.Helper()
	store := newMemoryChats()
	meta := servicechat.Meta{ID: "abcdef12", Provider: provider, SelectedSkills: skills, ProjectID: "p1"}
	if _, err := store.Create(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	agent := &scriptedProvider{id: provider, events: []harnessservice.Event{{Type: harnessservice.EventRunCompleted}}}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(agent); err != nil {
		t.Fatal(err)
	}
	policy := testHarnessPolicy{string(provider): {ID: provider, Label: string(provider), Features: harnessmodule.Features{Skills: strategy}}}
	handle, err := service.New(store, nil, nil, registry, service.WithHarnessPolicy(policy)).Start(service.StartInput{ChatID: meta.ID, Prompt: prompt}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := awaitIdle(t, handle); result.Err != nil {
		t.Fatal(result.Err)
	}
	return agent.requests[0]
}

// The run service hands the harness the chat's selected skills for it, by
// the name its CLI invokes them by (the skill's folder, or its name made one
// word), each once, and leaves the prompt alone: each harness invokes skills
// its CLI's way, ahead of any history a handoff adds.
func TestRunHandsTheHarnessItsSelectedSkills(t *testing.T) {
	req := requestWithSelectedSkills(t, harnessmodule.SkillsSlashCommand, harnessservice.ProviderClaude, []servicechat.SkillRef{
		{Name: "Frontend Design", Command: "frontend-design", Provider: servicechat.ProviderClaude},
		{Name: "Review", Provider: servicechat.ProviderClaude},
		{Name: "Frontend Design", Command: "frontend-design", Provider: servicechat.ProviderClaude, Source: "user"},
		{Name: "Codex Only", Command: "codex-only", Provider: servicechat.ProviderCodex},
	}, "build the UI")
	if req.Prompt != "build the UI" || !slices.Equal(req.Skills, []string{"frontend-design", "Review"}) {
		t.Fatalf("request prompt %q, skills %q", req.Prompt, req.Skills)
	}
	spaced := requestWithSelectedSkills(t, harnessmodule.SkillsDollarMention, harnessservice.ProviderCodex, []servicechat.SkillRef{
		{Name: "Frontend Design", Provider: servicechat.ProviderCodex},
	}, "ship it")
	if !slices.Equal(spaced.Skills, []string{"Frontend-Design"}) {
		t.Fatalf("skills = %q", spaced.Skills)
	}
	// A module without skills gets none.
	none := requestWithSelectedSkills(t, harnessmodule.SkillsNone, "future-agent", []servicechat.SkillRef{
		{Name: "Review", Command: "review", Provider: "future-agent"},
	}, "ship it")
	if len(none.Skills) != 0 || none.Prompt != "ship it" {
		t.Fatalf("request = %q, %q", none.Prompt, none.Skills)
	}
}
