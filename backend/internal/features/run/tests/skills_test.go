package tests

import (
	"context"
	"errors"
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

// runWithSkills runs prompt on a Claude chat, which holds the native session
// session ("" for none) and has picked and loaded skills, against a provider
// that ends with err, and returns the request it was given and the chat
// afterwards.
func runWithSkills(t *testing.T, session string, picked, loaded []servicechat.SkillRef, err error) (harnessservice.RunRequest, servicechat.Meta) {
	t.Helper()
	store := newMemoryChats()
	meta := servicechat.Meta{ID: "abcdef12", Provider: servicechat.ProviderClaude, SelectedSkills: picked, LoadedSkills: loaded}
	if session != "" {
		meta.SetSessionID(servicechat.ProviderClaude, session)
	}
	if _, err := store.Create(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	agent := &scriptedProvider{id: harnessservice.ProviderClaude, events: []harnessservice.Event{{Type: harnessservice.EventRunCompleted}}, err: err}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(agent); err != nil {
		t.Fatal(err)
	}
	policy := testHarnessPolicy{"claude": {ID: harnessservice.ProviderClaude, Label: "Claude", Features: harnessmodule.Features{
		Skills: harnessmodule.SkillsSlashCommand, Sessions: harnessmodule.SessionSupport{Resume: true},
	}}}
	handle, startErr := service.New(store, nil, nil, registry, service.WithHarnessPolicy(policy)).Start(service.StartInput{ChatID: meta.ID, Prompt: "go"}, nil)
	if startErr != nil {
		t.Fatal(startErr)
	}
	awaitIdle(t, handle)
	after, getErr := store.Get(context.Background(), meta.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	return agent.requests[0], after
}

// skillCommands returns the commands of skills.
func skillCommands(skills []servicechat.SkillRef) []string {
	var commands []string
	for _, skill := range skills {
		commands = append(commands, skill.Command)
	}
	return commands
}

// A skill is picked for one message: sending it clears the selection and
// records the skill as loaded in the chat, which the composer then offers as
// loaded rather than to pick again. Since the CLI keeps a skill it loaded for
// the rest of its session, a run continuing that session invokes only the
// skills picked now, while a new session invokes the loaded ones again too.
// A run that fails gives the picked skills back to the composer.
func TestPickedSkillsLoadOnceForEachNativeSession(t *testing.T) {
	review := servicechat.SkillRef{Name: "Review", Command: "review", Provider: servicechat.ProviderClaude}
	browser := servicechat.SkillRef{Name: "browser", Command: "browser", Provider: servicechat.ProviderClaude}
	picked := []servicechat.SkillRef{review}
	loaded := []servicechat.SkillRef{browser}

	req, after := runWithSkills(t, "native-1", picked, loaded, nil)
	if !slices.Equal(req.Skills, []string{"review"}) || len(after.SelectedSkills) != 0 ||
		!slices.Equal(skillCommands(after.LoadedSkills), []string{"browser", "review"}) {
		t.Fatalf("same session: invoked %q, chat selected %+v, loaded %+v", req.Skills, after.SelectedSkills, after.LoadedSkills)
	}
	if req, _ := runWithSkills(t, "", picked, loaded, nil); !slices.Equal(req.Skills, []string{"review", "browser"}) {
		t.Fatalf("new session invoked %q", req.Skills)
	}
	if req, _ := runWithSkills(t, "", nil, loaded, nil); !slices.Equal(req.Skills, []string{"browser"}) {
		t.Fatalf("new session without a pick invoked %q", req.Skills)
	}
	if req, _ := runWithSkills(t, "native-1", nil, loaded, nil); len(req.Skills) != 0 {
		t.Fatalf("same session without a pick invoked %q", req.Skills)
	}
	_, failed := runWithSkills(t, "native-1", picked, loaded, errors.New("container failed"))
	if !slices.Equal(skillCommands(failed.SelectedSkills), []string{"review"}) || !slices.Equal(skillCommands(failed.LoadedSkills), []string{"browser"}) {
		t.Fatalf("after a failed run: selected %+v, loaded %+v", failed.SelectedSkills, failed.LoadedSkills)
	}
}
