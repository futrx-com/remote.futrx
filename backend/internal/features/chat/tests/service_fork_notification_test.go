package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"context"
	"testing"

	permission "github.com/futrx-com/remote.futrx.com/internal/core/access"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/service/harness/module"
)

type forkRepository struct {
	service.Repository
	events  []service.Event
	copied  []service.Event
	source  service.Meta
	created service.Meta
}

type forkSessionPolicy map[string]bool

func (p forkSessionPolicy) SupportsNativeFork(provider string) bool {
	return p[provider]
}

type forkProviderPolicy map[string]bool

func (p forkProviderPolicy) HasProvider(provider string) bool { return p[provider] }
func (p forkProviderPolicy) SupportsScope(provider string, _ harnessmodule.ExecutionScope) bool {
	return p[provider]
}

type scopedProviderPolicy map[string]map[harnessmodule.ExecutionScope]bool

func (p scopedProviderPolicy) HasProvider(provider string) bool { return p[provider] != nil }
func (p scopedProviderPolicy) SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool {
	return p[provider][scope]
}

type defaultScopedProviderPolicy struct {
	scopedProviderPolicy
	provider service.Provider
}

func (p defaultScopedProviderPolicy) DefaultProvider(harnessmodule.ExecutionScope) service.Provider {
	return p.provider
}

func TestCreateUsesConfiguredProviderCatalog(t *testing.T) {
	repo := &forkRepository{}
	svc := service.New(
		repo,
		nil,
		nil,
		service.WithProviderPolicy(forkProviderPolicy{"future-agent": true}),
	)
	created, err := svc.Create(permission.ContextWithSystemActor(context.Background()), service.CreateInput{Provider: "future-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if created.Provider != "future-agent" {
		t.Fatalf("created provider = %q", created.Provider)
	}
	if _, err := svc.Create(permission.ContextWithSystemActor(context.Background()), service.CreateInput{Provider: chat.ProviderCodex}); err != chat.ErrInvalidProvider {
		t.Fatalf("unconfigured provider error = %v, want ErrInvalidProvider", err)
	}
}

func TestCreateUsesCatalogDefaultAndRejectsUnsafeExplicitProvider(t *testing.T) {
	repo := &forkRepository{}
	policy := defaultScopedProviderPolicy{
		scopedProviderPolicy: scopedProviderPolicy{
			"future-agent": {harnessmodule.ScopeHost: true},
		},
		provider: "future-agent",
	}
	svc := service.New(repo, nil, nil, service.WithProviderPolicy(policy))
	created, err := svc.Create(permission.ContextWithSystemActor(context.Background()), service.CreateInput{})
	if err != nil {
		t.Fatal(err)
	}
	if created.Provider != "future-agent" {
		t.Fatalf("default provider = %q, want future-agent", created.Provider)
	}
	if _, err := svc.Create(permission.ContextWithSystemActor(context.Background()), service.CreateInput{Provider: "bad provider"}); err != chat.ErrInvalidProvider {
		t.Fatalf("unsafe provider error = %v, want ErrInvalidProvider", err)
	}
}

func TestCreateAndUpdateEnforceProviderExecutionScope(t *testing.T) {
	policy := scopedProviderPolicy{
		"host-agent":    {harnessmodule.ScopeHost: true},
		"project-agent": {harnessmodule.ScopeProject: true},
	}
	svc := service.New(&forkRepository{}, nil, nil, service.WithProviderPolicy(policy))
	if _, err := svc.Create(permission.ContextWithSystemActor(context.Background()), service.CreateInput{Provider: "host-agent", ProjectID: "abcd"}); err != chat.ErrInvalidProvider {
		t.Fatalf("project chat with host agent error = %v", err)
	}
	if _, err := svc.Create(permission.ContextWithSystemActor(context.Background()), service.CreateInput{Provider: "project-agent"}); err != chat.ErrInvalidProvider {
		t.Fatalf("host chat with project agent error = %v", err)
	}

	repo := &forkRepository{source: service.Meta{ID: "deadbeef", Provider: "project-agent", ProjectID: "abcd"}}
	svc = service.New(repo, nil, nil, service.WithProviderPolicy(policy))
	hostAgent := service.Provider("host-agent")
	if _, err := svc.Update(permission.ContextWithSystemActor(context.Background()), "deadbeef", service.UpdateInput{Provider: &hostAgent}); err != chat.ErrInvalidProvider {
		t.Fatalf("project update to host agent error = %v", err)
	}
}

func (r *forkRepository) Get(context.Context, service.ID) (service.Meta, error) {
	if r.source.ID != "" {
		return r.source, nil
	}
	return service.Meta{ID: "deadbeef", Title: "Source", Provider: "codex"}, nil
}

func (r *forkRepository) ReadEvents(context.Context, service.ID) ([]service.Event, error) {
	return append([]service.Event(nil), r.events...), nil
}

func (r *forkRepository) Create(_ context.Context, meta service.Meta) (service.Meta, error) {
	meta.ID = "fadecafe"
	r.created = meta
	return meta, nil
}

func (r *forkRepository) Update(_ context.Context, _ service.ID, mutate func(*service.Meta)) (service.Meta, error) {
	meta := r.source
	if meta.ID == "" {
		meta = service.Meta{ID: "deadbeef", Provider: chat.ProviderCodex}
	}
	mutate(&meta)
	r.source = meta
	return meta, nil
}

func TestForkClearsSessionForProviderWithoutNativeFork(t *testing.T) {
	repo := &forkRepository{source: service.Meta{
		ID:       "deadbeef",
		Title:    "Source",
		Provider: chat.ProviderAntigravity,
		Sessions: service.SessionIDs{
			chat.ProviderAntigravity: "agy-session",
			"future-agent":           "future-session",
		},
	}}
	svc := service.New(repo, nil, nil, service.WithSessionPolicy(forkSessionPolicy{}))

	forked, err := svc.Fork(permission.ContextWithSystemActor(context.Background()), "deadbeef")
	if err != nil {
		t.Fatal(err)
	}
	if forked.ForkPending || forked.SessionID(chat.ProviderAntigravity) != "" ||
		forked.SessionID("future-agent") != "future-session" {
		t.Fatalf("forked session state = %#v", forked)
	}
	if forked.AntigravitySessionID != "" {
		t.Fatalf("legacy Antigravity session = %q", forked.AntigravitySessionID)
	}
}

func TestForkRetainsSessionOnlyForNativeForkProvider(t *testing.T) {
	repo := &forkRepository{source: service.Meta{
		ID:       "deadbeef",
		Title:    "Source",
		Provider: chat.ProviderCodex,
		Sessions: service.SessionIDs{chat.ProviderCodex: "codex-session"},
	}}
	svc := service.New(repo, nil, nil, service.WithSessionPolicy(forkSessionPolicy{string(chat.ProviderCodex): true}))

	forked, err := svc.Fork(permission.ContextWithSystemActor(context.Background()), "deadbeef")
	if err != nil {
		t.Fatal(err)
	}
	if !forked.ForkPending || forked.SessionID(chat.ProviderCodex) != "codex-session" ||
		forked.CodexSessionID != "codex-session" {
		t.Fatalf("native fork session state = %#v", forked)
	}
}

func TestUpdateAccountStartsAFreshProviderSession(t *testing.T) {
	repo := &forkRepository{source: service.Meta{
		ID:          "deadbeef",
		Provider:    chat.ProviderCodex,
		Sessions:    service.SessionIDs{chat.ProviderCodex: "codex-session", chat.ProviderClaude: "claude-session"},
		ForkPending: true,
	}}
	svc := service.New(repo, nil, nil)
	work := "work"

	updated, err := svc.Update(permission.ContextWithSystemActor(context.Background()), "deadbeef", service.UpdateInput{AccountID: &work})
	if err != nil {
		t.Fatal(err)
	}
	if updated.AccountID != "work" || updated.SessionID(chat.ProviderCodex) != "" || updated.ForkPending {
		t.Fatalf("updated account/session state = %#v", updated)
	}
	if updated.SessionID(chat.ProviderClaude) != "claude-session" {
		t.Fatalf("unrelated provider session was cleared: %#v", updated.Sessions)
	}
}

func (r *forkRepository) AppendEvent(_ context.Context, _ service.ID, event service.Event) (service.Event, error) {
	return event, nil
}

func (r *forkRepository) AppendCopiedEvent(_ context.Context, _ service.ID, event service.Event) (service.Event, error) {
	r.copied = append(r.copied, event)
	return event, nil
}

func TestForkAppendsEveryHistoryEventThroughTheCopiedEventPort(t *testing.T) {
	repo := &forkRepository{events: []service.Event{
		{Seq: 1, Type: "tool_use_start", Name: "AskUserQuestion"},
		{Seq: 2, Type: "complete"},
		{Seq: 3, Type: "error", Message: "old failure"},
	}}
	svc := service.New(repo, nil, nil, service.WithCopiedEventAppender(repo))

	if _, err := svc.Fork(permission.ContextWithSystemActor(context.Background()), "deadbeef"); err != nil {
		t.Fatal(err)
	}
	if len(repo.copied) != len(repo.events) {
		t.Fatalf("copied %d events, want %d", len(repo.copied), len(repo.events))
	}
	for index, event := range repo.copied {
		if event.Seq != 0 {
			t.Fatalf("copied event %d retained sequence %d", index, event.Seq)
		}
	}
}
