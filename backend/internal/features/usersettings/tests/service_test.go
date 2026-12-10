package tests

import (
	"context"
	"errors"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings/service"
	"testing"
)

func TestDefaultSettingsUseCodexChatDefaults(t *testing.T) {
	settings := service.DefaultSettings()
	if settings.Chat.Provider != harnessservice.ProviderCodex {
		t.Fatalf("expected codex default provider, got %q", settings.Chat.Provider)
	}
	if settings.ProjectChat.Provider != harnessservice.ProviderCodex {
		t.Fatalf("expected codex project default provider, got %q", settings.ProjectChat.Provider)
	}
	if settings.Chat.Mode != usersettings.ChatModeDefault {
		t.Fatalf("expected provider default mode, got %q", settings.Chat.Mode)
	}
	if settings.Chat.AccountID != "" || settings.Chat.Model != "" || settings.Chat.ReasoningEffort != "" {
		t.Fatalf("expected auto model and reasoning effort, got %+v", settings.Chat)
	}
	if settings.Chat.ApprovalPolicy != "on-request" || settings.Chat.SandboxPolicy != "workspaceWrite" {
		t.Fatalf("expected default execution policies, got %+v", settings.Chat)
	}
}

func TestUpdatePersistsProjectOnlyProviderAsProjectPreference(t *testing.T) {
	repo := &memoryRepo{}
	svc := service.New(repo, scopedTestProviderCatalog{
		"codex":   {harnessmodule.ScopeHost: true, harnessmodule.ScopeProject: true},
		"minimax": {harnessmodule.ScopeProject: true},
	})
	provider := harnessservice.ProviderMiniMax
	accountID := "minimax-work"
	model := "MiniMax-M3"
	approvalPolicy := service.ApprovalPolicy("never")
	sandboxPolicy := service.SandboxPolicy("readOnly")

	settings, err := svc.Update(context.Background(), "sub:user", service.UpdateInput{
		ProjectChat: &service.ChatUpdate{
			Provider:       &provider,
			AccountID:      &accountID,
			Model:          &model,
			ApprovalPolicy: &approvalPolicy,
			SandboxPolicy:  &sandboxPolicy,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if settings.ProjectChat.Provider != harnessservice.ProviderMiniMax ||
		settings.ProjectChat.AccountID != accountID || settings.ProjectChat.Model != model {
		t.Fatalf("unexpected project chat settings: %+v", settings.ProjectChat)
	}
	if settings.ProjectChat.ApprovalPolicy != approvalPolicy ||
		settings.ProjectChat.SandboxPolicy != sandboxPolicy {
		t.Fatalf("unexpected project execution policy: %+v", settings.ProjectChat)
	}
	if settings.Chat.Provider != harnessservice.ProviderCodex {
		t.Fatalf("host chat provider = %q, want codex", settings.Chat.Provider)
	}

	_, err = svc.Update(context.Background(), "sub:user", service.UpdateInput{
		Chat: &service.ChatUpdate{Provider: &provider},
	})
	if !errors.Is(err, usersettings.ErrInvalidChatProvider) {
		t.Fatalf("host Update error = %v, want ErrInvalidChatProvider", err)
	}
}

func TestGetMigratesLegacyChatPreferenceToProjectScope(t *testing.T) {
	legacy := service.DefaultSettings()
	legacy.Chat.Provider = harnessservice.ProviderKimi
	legacy.Chat.AccountID = "kimi-personal"
	legacy.Chat.Model = "kimi-model"
	legacy.ProjectChat = service.Chat{}
	repo := &memoryRepo{settings: legacy, exists: true}
	svc := service.New(repo, scopedTestProviderCatalog{
		"codex": {harnessmodule.ScopeHost: true, harnessmodule.ScopeProject: true},
		"kimi":  {harnessmodule.ScopeHost: true, harnessmodule.ScopeProject: true},
	})

	settings, err := svc.Get(context.Background(), "sub:user")
	if err != nil {
		t.Fatal(err)
	}
	if settings.ProjectChat.Provider != harnessservice.ProviderKimi ||
		settings.ProjectChat.AccountID != "kimi-personal" || settings.ProjectChat.Model != "kimi-model" {
		t.Fatalf("legacy project preference was not preserved: %+v", settings.ProjectChat)
	}
}

func TestUpdatePersistsChatPreferences(t *testing.T) {
	repo := &memoryRepo{}
	svc := service.New(repo, everyProvider{})
	provider := harnessservice.ProviderClaude
	accountID := " claude-work "
	model := " sonnet "
	mode := service.ChatMode(usersettings.ChatModePlan)
	effort := service.ReasoningEffort("high")

	settings, err := svc.Update(context.Background(), "sub:user", service.UpdateInput{
		Chat: &service.ChatUpdate{
			Provider:        &provider,
			AccountID:       &accountID,
			Model:           &model,
			Mode:            &mode,
			ReasoningEffort: &effort,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if settings.Chat.Provider != harnessservice.ProviderClaude || settings.Chat.AccountID != "claude-work" ||
		settings.Chat.Model != "sonnet" || settings.Chat.Mode != usersettings.ChatModePlan ||
		settings.Chat.ReasoningEffort != service.ReasoningEffort("high") {
		t.Fatalf("unexpected chat settings: %+v", settings.Chat)
	}
	if !repo.saved {
		t.Fatal("expected settings to be saved")
	}
}

func TestUpdateClearsAnOldProvidersAccountWhenAnOlderClientChangesProvider(t *testing.T) {
	stored := service.DefaultSettings()
	stored.Chat.AccountID = "codex-work"
	repo := &memoryRepo{settings: stored, exists: true}
	provider := harnessservice.ProviderClaude

	settings, err := service.New(repo, everyProvider{}).Update(context.Background(), "sub:user", service.UpdateInput{
		Chat: &service.ChatUpdate{Provider: &provider},
	})
	if err != nil {
		t.Fatal(err)
	}
	if settings.Chat.Provider != harnessservice.ProviderClaude || settings.Chat.AccountID != "" {
		t.Fatalf("provider-only update retained another provider's account: %+v", settings.Chat)
	}
}

func TestUpdatePreservesProviderDefinedCapabilityValues(t *testing.T) {
	repo := &memoryRepo{}
	effort := service.ReasoningEffort(" Future.V2 ")
	tier := service.ServiceTier(" Burst_2 ")

	settings, err := service.New(repo, everyProvider{}).Update(context.Background(), "sub:user", service.UpdateInput{
		Chat: &service.ChatUpdate{ReasoningEffort: &effort, ServiceTier: &tier},
	})
	if err != nil {
		t.Fatal(err)
	}
	if settings.Chat.ReasoningEffort != "Future.V2" || settings.Chat.ServiceTier != "Burst_2" {
		t.Fatalf("provider capability values were changed: %+v", settings.Chat)
	}
}

func TestUpdateAcceptsFutureProviderIdentifiers(t *testing.T) {
	provider := service.ChatProvider("future-agent")
	settings, err := service.New(&memoryRepo{}, everyProvider{}).Update(context.Background(), "sub:user", service.UpdateInput{
		Chat: &service.ChatUpdate{Provider: &provider},
	})
	if err != nil {
		t.Fatal(err)
	}
	if settings.Chat.Provider != provider {
		t.Fatalf("provider = %q, want %q", settings.Chat.Provider, provider)
	}
}

func TestUpdateRejectsInvalidChatPreferences(t *testing.T) {
	tests := []struct {
		name string
		in   service.UpdateInput
		want error
	}{
		{
			name: "provider",
			in: service.UpdateInput{Chat: &service.ChatUpdate{
				Provider: ptr(service.ChatProvider("bad provider")),
			}},
			want: usersettings.ErrInvalidChatProvider,
		},
		{
			name: "mode",
			in: service.UpdateInput{Chat: &service.ChatUpdate{
				Mode: ptr(service.ChatMode("bad")),
			}},
			want: usersettings.ErrInvalidChatMode,
		},
		{
			name: "reasoning effort",
			in: service.UpdateInput{Chat: &service.ChatUpdate{
				ReasoningEffort: ptr(service.ReasoningEffort("bad value")),
			}},
			want: usersettings.ErrInvalidReasoningEffort,
		},
		{
			name: "approval policy",
			in: service.UpdateInput{Chat: &service.ChatUpdate{
				ApprovalPolicy: ptr(service.ApprovalPolicy("bad")),
			}},
			want: usersettings.ErrInvalidApprovalPolicy,
		},
		{
			name: "sandbox policy",
			in: service.UpdateInput{Chat: &service.ChatUpdate{
				SandboxPolicy: ptr(service.SandboxPolicy("bad")),
			}},
			want: usersettings.ErrInvalidSandboxPolicy,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.New(&memoryRepo{}, everyProvider{}).Update(context.Background(), "sub:user", tt.in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("expected %v, got %v", tt.want, err)
			}
		})
	}
}

type testProviderCatalog map[string]bool

func (c testProviderCatalog) HasProvider(provider string) bool { return c[provider] }
func (c testProviderCatalog) SupportsScope(provider string, _ harnessmodule.ExecutionScope) bool {
	return c[provider]
}
func (testProviderCatalog) DefaultProvider(harnessmodule.ExecutionScope) harnessservice.ProviderID {
	return ""
}

type scopedTestProviderCatalog map[string]map[harnessmodule.ExecutionScope]bool

func (c scopedTestProviderCatalog) HasProvider(provider string) bool {
	_, ok := c[provider]
	return ok
}

func (c scopedTestProviderCatalog) SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool {
	return c[provider][scope]
}

func (scopedTestProviderCatalog) DefaultProvider(harnessmodule.ExecutionScope) harnessservice.ProviderID {
	return ""
}

type defaultTestProviderCatalog struct {
	testProviderCatalog
	provider service.ChatProvider
}

func (c defaultTestProviderCatalog) DefaultProvider(harnessmodule.ExecutionScope) service.ChatProvider {
	return c.provider
}

func TestGetUsesConfiguredDefaultProvider(t *testing.T) {
	svc := service.New(
		&memoryRepo{},
		defaultTestProviderCatalog{
			testProviderCatalog: testProviderCatalog{"future-agent": true},
			provider:            "future-agent",
		},
	)
	settings, err := svc.Get(context.Background(), "sub:user")
	if err != nil {
		t.Fatal(err)
	}
	if settings.Chat.Provider != "future-agent" {
		t.Fatalf("default provider = %q, want future-agent", settings.Chat.Provider)
	}
}

func TestUpdateRejectsProviderMissingFromConfiguredCatalog(t *testing.T) {
	provider := service.ChatProvider("future-agent")
	_, err := service.New(
		&memoryRepo{},
		testProviderCatalog{"codex": true},
	).Update(context.Background(), "sub:user", service.UpdateInput{Chat: &service.ChatUpdate{Provider: &provider}})
	if !errors.Is(err, usersettings.ErrInvalidChatProvider) {
		t.Fatalf("Update error = %v, want ErrInvalidChatProvider", err)
	}
}

func ptr[T any](v T) *T {
	return &v
}

func TestKeyFromSessionPrefersTheSubjectThenTheEmail(t *testing.T) {
	for _, tc := range []struct {
		email, sub string
		want       service.Key
	}{
		{" Jane@Example.com ", " sub-1 ", "sub:sub-1"},
		{" Jane@Example.com ", "", "email:jane@example.com"},
		{"", "sub-2", "sub:sub-2"},
	} {
		got, err := service.KeyFromSession(tc.email, tc.sub)
		if err != nil || got != tc.want {
			t.Errorf("KeyFromSession(%q, %q) = %q, %v; want %q", tc.email, tc.sub, got, err, tc.want)
		}
	}
	for _, blank := range [][2]string{{"", ""}, {"  ", "  "}} {
		if _, err := service.KeyFromSession(blank[0], blank[1]); !errors.Is(err, usersettings.ErrInvalidIdentity) {
			t.Errorf("KeyFromSession(%q, %q) err = %v, want ErrInvalidIdentity", blank[0], blank[1], err)
		}
	}
}
