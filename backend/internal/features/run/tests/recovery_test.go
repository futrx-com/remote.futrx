package tests

import (
	"context"
	"strings"
	"testing"
	"time"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	service "github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

type recoveryProvider struct {
	requests  []harnessservice.RunRequest
	failFirst bool
}

func (*recoveryProvider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return harnessservice.PromptWithHistory(history, prompt)
}

func (p *recoveryProvider) ID() harnessservice.ProviderID                              { return harnessservice.ProviderCodex }
func (p *recoveryProvider) Parser(harnessservice.RunRequest) harnessservice.LineParser { return nil }
func (p *recoveryProvider) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{Provider: harnessservice.ProviderCodex}, nil
}
func (p *recoveryProvider) Run(_ context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	p.requests = append(p.requests, req)
	if p.failFirst && len(p.requests) == 1 {
		return harnessservice.ErrSessionNotFound
	}
	emit(harnessservice.Event{
		T: time.Now().UnixMilli(), Type: harnessservice.EventSessionUpdated,
		Provider: harnessservice.ProviderCodex, SessionID: "new-thread",
	})
	emit(harnessservice.Event{T: time.Now().UnixMilli(), Type: harnessservice.EventAssistantTextDelta, Text: "recovered"})
	emit(harnessservice.Event{T: time.Now().UnixMilli(), Type: harnessservice.EventRunCompleted})
	return nil
}

func TestRunPromptRecoversMissingCodexSessionFromVisibleTranscript(t *testing.T) {
	ctx := context.Background()
	store := newMemoryChats()
	meta, err := store.Create(ctx, servicechat.Meta{
		ID: "abcdef123456", Title: "existing", Provider: servicechat.ProviderCodex,
		CodexSessionID: "missing-thread", Cwd: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []servicechat.Event{
		{T: 1, Type: "user", Text: "earlier question"},
		{T: 2, Type: "assistant_text", Text: "earlier answer"},
		{T: 3, Type: "complete"},
	} {
		if _, err := store.AppendEvent(ctx, meta.ID, event); err != nil {
			t.Fatal(err)
		}
	}

	provider := &recoveryProvider{failFirst: true}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	svc := service.New(store, nil, service.NewHub(store), registry)
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "current question"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := awaitIdle(t, handle); result.Err != nil {
		t.Fatal(result.Err)
	}

	if len(provider.requests) != 2 {
		t.Fatalf("requests = %d, want stale resume plus one retry", len(provider.requests))
	}
	if provider.requests[0].ResumeID != "missing-thread" || provider.requests[1].ResumeID != "" {
		t.Fatalf("resume ids = %q, %q", provider.requests[0].ResumeID, provider.requests[1].ResumeID)
	}
	for _, want := range []string{"earlier question", "earlier answer", "Current user request:\ncurrent question"} {
		if !strings.Contains(provider.requests[1].Prompt, want) {
			t.Fatalf("recovery prompt missing %q:\n%s", want, provider.requests[1].Prompt)
		}
	}

	gotMeta, err := store.Get(ctx, meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotMeta.CodexSessionID != "new-thread" {
		t.Fatalf("session id = %q, want new-thread", gotMeta.CodexSessionID)
	}
	events, err := store.ReadEvents(ctx, meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundRecovery, foundAnswer := false, false
	for _, event := range events {
		foundRecovery = foundRecovery || event.Type == "system" && event.Subtype == "session_recovered"
		foundAnswer = foundAnswer || event.Type == "assistant_text" && event.Text == "recovered"
		if event.Type == "error" {
			t.Fatalf("unexpected recovery error: %s", event.Message)
		}
	}
	if !foundRecovery || !foundAnswer {
		t.Fatalf("events missing recovery markers: %#v", events)
	}
}

func TestRunPromptDoesNotResumeWhenModuleDisablesSessions(t *testing.T) {
	ctx := context.Background()
	store := newMemoryChats()
	meta, err := store.Create(ctx, servicechat.Meta{
		ID: "abcdef123456", Provider: servicechat.ProviderCodex,
		CodexSessionID: "old-thread", Cwd: t.TempDir(), ForkPending: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.AppendEvent(ctx, meta.ID, servicechat.Event{
		T: 1, Type: "assistant_text", Text: "visible history",
	}); err != nil {
		t.Fatal(err)
	}

	provider := &recoveryProvider{}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	policy := testHarnessPolicy{"codex": {
		ID: harnessservice.ProviderCodex, Label: "Codex",
		ExecutionScopes: []harnessmodule.ExecutionScope{harnessmodule.ScopeHost},
		Features:        harnessmodule.Features{Skills: harnessmodule.SkillsNone},
	}}
	svc := service.New(store, nil, service.NewHub(store), registry, service.WithHarnessPolicy(policy))
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "continue"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitIdle(t, handle)

	if len(provider.requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(provider.requests))
	}
	request := provider.requests[0]
	if request.ResumeID != "" {
		t.Fatalf("resume ID = %q, want empty", request.ResumeID)
	}
	if request.Fork {
		t.Fatal("fork = true for module that disables native sessions")
	}
	if !strings.Contains(request.Prompt, "visible history") {
		t.Fatalf("fresh prompt does not include visible history: %q", request.Prompt)
	}
}

type browserViewerResolverFunc func(context.Context, string, string, string) (string, error)

func (f browserViewerResolverFunc) BrowserViewer(ctx context.Context, projectID, email, device string) (string, error) {
	return f(ctx, projectID, email, device)
}

func TestProjectRunUsesContainerWorkspaceAndSendersBrowserViewer(t *testing.T) {
	ctx := context.Background()
	store := newMemoryChats()
	meta, err := store.Create(ctx, servicechat.Meta{
		ID:        "abcdef123456",
		Provider:  servicechat.ProviderCodex,
		ProjectID: "project-1",
		Cwd:       "/var/lib/remote/projects/example/workspace",
	})
	if err != nil {
		t.Fatal(err)
	}

	provider := &recoveryProvider{}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	policy := testHarnessPolicy{"codex": {
		ID:              harnessservice.ProviderCodex,
		Label:           "Codex",
		ExecutionScopes: []harnessmodule.ExecutionScope{harnessmodule.ScopeProject},
	}}
	svc := service.New(store, nil, service.NewHub(store), registry, service.WithHarnessPolicy(policy))
	svc.SetBrowserViewerResolver(browserViewerResolverFunc(func(_ context.Context, projectID, email, device string) (string, error) {
		if projectID != "project-1" || email != "sender@example.com" || device != "sender-device" {
			t.Fatalf("unexpected Browser identity: %q %q %q", projectID, email, device)
		}
		return "sender-viewer", nil
	}))
	input := service.StartInput{
		ChatID: meta.ID, Prompt: "use the browser", BrowserDevice: "sender-device",
		Actor: service.Actor{Email: "sender@example.com"},
	}
	handle, err := svc.Start(input, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := awaitIdle(t, handle); result.Err != nil {
		t.Fatal(result.Err)
	}

	if len(provider.requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(provider.requests))
	}
	if got := provider.requests[0].RuntimeEnv["REMOTE_BROWSER_VIEWER_ID"]; got != "sender-viewer" {
		t.Fatalf("agent Browser context = %q, want sender-viewer", got)
	}
	if got := provider.requests[0].Cwd; got != harnessservice.ProjectWorkspacePath {
		t.Fatalf("project run cwd = %q, want %q", got, harnessservice.ProjectWorkspacePath)
	}
}

func TestClearSessionIDForProvider(t *testing.T) {
	ctx := context.Background()
	store := newMemoryChats()
	meta, err := store.Create(ctx, servicechat.Meta{
		ID: "abcdef123456", Provider: servicechat.ProviderCodex, Cwd: t.TempDir(),
		Sessions:        servicechat.SessionIDs{"future-agent": "future", servicechat.ProviderCodex: "o"},
		ClaudeSessionID: "c", CodexSessionID: "o", KimiSessionID: "k",
	})
	if err != nil {
		t.Fatal(err)
	}
	// The codex session is missing, so the run forgets it and starts fresh;
	// the provider reports no new session.
	provider := &scriptedProvider{id: harnessservice.ProviderCodex, err: harnessservice.ErrSessionNotFound}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	handle, err := service.New(store, nil, nil, registry).Start(service.StartInput{ChatID: meta.ID, Prompt: "continue"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitIdle(t, handle)
	got, err := store.Get(ctx, meta.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(provider.requests) != 2 || provider.requests[0].ResumeID != "o" || provider.requests[1].ResumeID != "" {
		t.Fatalf("requests = %+v", provider.requests)
	}
	if got.CodexSessionID != "" || got.ClaudeSessionID != "c" || got.KimiSessionID != "k" || got.Sessions["future-agent"] != "future" {
		t.Fatalf("wrong provider session cleared: %#v", got)
	}
}

func TestRunPromptRejectsProviderOutsideChatScope(t *testing.T) {
	ctx := context.Background()
	store := newMemoryChats()
	meta, err := store.Create(ctx, servicechat.Meta{
		ID: "abcdef123456", Provider: servicechat.ProviderCodex, ProjectID: "abcd", Cwd: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &recoveryProvider{}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	policy := testHarnessPolicy{"codex": {
		ID: harnessservice.ProviderCodex, Label: "Codex", ExecutionScopes: []harnessmodule.ExecutionScope{harnessmodule.ScopeHost},
	}}
	svc := service.New(store, nil, service.NewHub(store), registry, service.WithHarnessPolicy(policy))
	var transient servicechat.Event
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "do work"}, func(event servicechat.Event) { transient = event })
	if err != nil {
		t.Fatal(err)
	}
	if result := awaitIdle(t, handle); result.Err != run.ErrUnsupportedHarnessScope || transient.Message != run.ErrUnsupportedHarnessScope.Error() {
		t.Fatalf("run error = %v, transient = %+v, want ErrUnsupportedHarnessScope", result.Err, transient)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("provider ran outside its scope: %#v", provider.requests)
	}
}
