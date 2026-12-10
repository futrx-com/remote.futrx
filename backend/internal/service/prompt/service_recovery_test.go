package prompt

import (
	"context"
	"strings"
	"testing"
	"time"

	harness "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/runhub"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

type recoveryProvider struct {
	requests  []harness.RunRequest
	failFirst bool
}

func (*recoveryProvider) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	return harness.PromptWithHistory(history, prompt)
}

func (p *recoveryProvider) ID() harness.ProviderID                       { return harness.ProviderCodex }
func (p *recoveryProvider) Parser(harness.RunRequest) harness.LineParser { return nil }
func (p *recoveryProvider) Capabilities(context.Context, harness.CapabilityRequest) (harness.Capabilities, error) {
	return harness.Capabilities{Provider: harness.ProviderCodex}, nil
}
func (p *recoveryProvider) Run(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
	p.requests = append(p.requests, req)
	if p.failFirst && len(p.requests) == 1 {
		return harness.ErrSessionNotFound
	}
	emit(harness.Event{
		T: time.Now().UnixMilli(), Type: harness.EventSessionUpdated,
		Provider: harness.ProviderCodex, SessionID: "new-thread",
	})
	emit(harness.Event{T: time.Now().UnixMilli(), Type: harness.EventAssistantTextDelta, Text: "recovered"})
	emit(harness.Event{T: time.Now().UnixMilli(), Type: harness.EventRunCompleted})
	return nil
}

func TestRunPromptRecoversMissingCodexSessionFromVisibleTranscript(t *testing.T) {
	ctx := context.Background()
	store, err := sqlitechat.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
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

	// A resumable SQLite session requires a completed, accepted prior run.
	prior, err := store.PrepareRun(ctx, servicechat.RunPreparation{
		ChatID: meta.ID, RunID: "prior-run", Provider: servicechat.ProviderCodex,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordRunInput(ctx, prior.RunReference, harness.PromptContextDelivery); err != nil {
		t.Fatal(err)
	}
	if err := store.AcceptRunInput(ctx, prior.RunReference, servicechat.InputAcceptance{
		NativeSessionID: "missing-thread", Evidence: "test_native_ack",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.FinishRun(ctx, prior.RunReference, servicechat.RunOutcome{Status: "completed"}); err != nil {
		t.Fatal(err)
	}

	provider := &recoveryProvider{failFirst: true}
	registry := harness.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	service := New(store, nil, nil, runhub.New(store), registry)
	emit := func(event ChatEvent) {
		if _, err := store.AppendEvent(ctx, meta.ID, event); err != nil {
			t.Fatal(err)
		}
	}
	service.runPrompt(ctx, meta.ID, "current question", emit, emit)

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
	store, err := sqlitechat.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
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
	registry := harness.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	policy := testHarnessPolicy{"codex": {
		ID: harness.ProviderCodex, Label: "Codex",
		ExecutionScopes: []harnessmodule.ExecutionScope{harnessmodule.ScopeHost},
		Features:        harnessmodule.Features{Skills: harnessmodule.SkillsNone},
	}}
	service := New(store, nil, nil, runhub.New(store), registry, WithHarnessPolicy(policy))
	service.runPrompt(ctx, meta.ID, "continue", func(ChatEvent) {}, func(ChatEvent) {})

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
	store, err := sqlitechat.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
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
	registry := harness.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	policy := testHarnessPolicy{"codex": {
		ID:              harness.ProviderCodex,
		Label:           "Codex",
		ExecutionScopes: []harnessmodule.ExecutionScope{harnessmodule.ScopeProject},
	}}
	service := New(store, nil, nil, runhub.New(store), registry, WithHarnessPolicy(policy))
	service.SetBrowserViewerResolver(browserViewerResolverFunc(func(_ context.Context, projectID, email, device string) (string, error) {
		if projectID != "project-1" || email != "sender@example.com" || device != "sender-device" {
			t.Fatalf("unexpected Browser identity: %q %q %q", projectID, email, device)
		}
		return "sender-viewer", nil
	}))
	input := StartInput{
		ChatID: meta.ID, Prompt: "use the browser", BrowserDevice: "sender-device",
		Actor: Actor{Email: "sender@example.com"},
	}
	if err := service.runPromptAs(ctx, input, newLedgerRunID(), nil, func(ChatEvent) {}, func(ChatEvent) {}); err != nil {
		t.Fatal(err)
	}

	if len(provider.requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(provider.requests))
	}
	if got := provider.requests[0].RuntimeEnv["REMOTE_BROWSER_VIEWER_ID"]; got != "sender-viewer" {
		t.Fatalf("agent Browser context = %q, want sender-viewer", got)
	}
	if got := provider.requests[0].Cwd; got != harness.ProjectWorkspacePath {
		t.Fatalf("project run cwd = %q, want %q", got, harness.ProjectWorkspacePath)
	}
}

func TestClearSessionIDForProvider(t *testing.T) {
	meta := &ChatMeta{
		Sessions:        servicechat.SessionIDs{"future-agent": "future", servicechat.ProviderCodex: "o"},
		ClaudeSessionID: "c",
		CodexSessionID:  "o",
		KimiSessionID:   "k",
	}
	clearSessionIDForProvider(meta, harness.ProviderCodex)
	if meta.CodexSessionID != "" || meta.ClaudeSessionID != "c" || meta.KimiSessionID != "k" || meta.Sessions["future-agent"] != "future" {
		t.Fatalf("wrong provider session cleared: %#v", meta)
	}
}

func TestRunPromptRejectsProviderOutsideChatScope(t *testing.T) {
	ctx := context.Background()
	store, err := sqlitechat.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	meta, err := store.Create(ctx, servicechat.Meta{
		ID: "abcdef123456", Provider: servicechat.ProviderCodex, ProjectID: "abcd", Cwd: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &recoveryProvider{}
	registry := harness.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	policy := testHarnessPolicy{"codex": {
		ID: harness.ProviderCodex, Label: "Codex", ExecutionScopes: []harnessmodule.ExecutionScope{harnessmodule.ScopeHost},
	}}
	service := New(store, nil, nil, runhub.New(store), registry, WithHarnessPolicy(policy))
	err = service.runPrompt(ctx, meta.ID, "do work", func(ChatEvent) {}, func(ChatEvent) {})
	if err != ErrUnsupportedHarnessScope {
		t.Fatalf("runPrompt error = %v, want ErrUnsupportedHarnessScope", err)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("provider ran outside its scope: %#v", provider.requests)
	}
}
