// Package service is the usersettings feature's business logic: each user's
// appearance theme and default chat settings for host and project chats.
//
// The feature's constants and errors are in the usersettings package one
// folder up. Code outside the feature imports this package as
// usersettingsservice.
package service

import (
	"context"
	"errors"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/usersettings"
	"strings"
	"time"
)

// Service reads and changes users' settings. Callers such as the HTTP handler
// use only Get and Update. The fields are the service's dependencies, not
// settings: settings are loaded from and saved to repo on every call.
type Service struct {
	repo      Repository
	providers ProviderCatalog
}

// Repository stores each user's settings. storage.Store implements it.
type Repository interface {
	Get(ctx context.Context, key Key) (Settings, error)
	Save(ctx context.Context, key Key, settings Settings) (Settings, error)
}

// ProviderCatalog reports which chat providers are installed, where they run,
// and which one each scope uses by default.
type ProviderCatalog interface {
	HasProvider(provider string) bool
	SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool
	DefaultProvider(scope harnessmodule.ExecutionScope) harnessservice.ProviderID
}

// New returns a Service that keeps settings in repo and checks chat providers
// against providers.
func New(repo Repository, providers ProviderCatalog) *Service {
	return &Service{repo: repo, providers: providers}
}

// Get returns the user's settings. Settings never saved come back as the
// defaults, and stored values that are no longer allowed fall back to theirs.
func (s *Service) Get(ctx context.Context, key Key) (Settings, error) {
	if strings.TrimSpace(string(key)) == "" {
		return Settings{}, usersettings.ErrInvalidIdentity
	}

	stored, err := s.repo.Get(ctx, key)
	if errors.Is(err, usersettings.ErrNotFound) {
		return s.defaults(), nil
	}
	if err != nil {
		return Settings{}, err
	}
	return s.repair(stored), nil
}

// Update changes only the fields present in input and saves the result. A
// value that is not allowed is rejected with its field's error.
func (s *Service) Update(ctx context.Context, key Key, input UpdateInput) (Settings, error) {
	settings, err := s.Get(ctx, key)
	if err != nil {
		return Settings{}, err
	}
	settings, err = s.apply(settings, input)
	if err != nil {
		return Settings{}, err
	}

	settings.UpdatedAt = time.Now().UnixMilli()
	return s.repo.Save(ctx, key, settings)
}

// repair returns stored settings with every value that is no longer allowed,
// such as a provider that has since been uninstalled, replaced by its
// default, so old settings never fail a request.
func (s *Service) repair(settings Settings) Settings {
	defaults := s.defaults()

	// Settings written before projectChat existed used chat for both scopes.
	// Keep that choice when its provider can also run in a project.
	if harnessservice.NormalizeProviderID(string(settings.ProjectChat.Provider)) == "" &&
		s.providerAllowed(settings.Chat.Provider, harnessmodule.ScopeProject) {
		settings.ProjectChat = settings.Chat
	}

	settings.Appearance = settings.Appearance.repaired(defaults.Appearance)
	settings.Chat = s.repairChat(settings.Chat, defaults.Chat, harnessmodule.ScopeHost)
	settings.ProjectChat = s.repairChat(settings.ProjectChat, defaults.ProjectChat, harnessmodule.ScopeProject)
	return settings
}

// repairChat is Chat.repaired plus the provider: one that is no longer
// installed or cannot run in scope falls back to the default, with no account.
func (s *Service) repairChat(chat, defaults Chat, scope harnessmodule.ExecutionScope) Chat {
	chat.Provider = harnessservice.NormalizeProviderID(string(chat.Provider))
	if !s.providerAllowed(chat.Provider, scope) {
		chat.Provider = defaults.Provider
		chat.AccountID = defaults.AccountID
	}
	return chat.repaired(defaults)
}

// apply returns settings with the fields present in input changed, or the
// error of the first value that is not allowed.
func (s *Service) apply(settings Settings, input UpdateInput) (Settings, error) {
	var err error
	if input.Appearance != nil {
		if settings.Appearance, err = settings.Appearance.applied(*input.Appearance); err != nil {
			return Settings{}, err
		}
	}
	if input.Chat != nil {
		if settings.Chat, err = s.applyChat(settings.Chat, *input.Chat, harnessmodule.ScopeHost); err != nil {
			return Settings{}, err
		}
	}
	if input.ProjectChat != nil {
		if settings.ProjectChat, err = s.applyChat(settings.ProjectChat, *input.ProjectChat, harnessmodule.ScopeProject); err != nil {
			return Settings{}, err
		}
	}
	return settings, nil
}

// applyChat is Chat.applied plus the provider, which must be installed and
// able to run in scope.
func (s *Service) applyChat(chat Chat, update ChatUpdate, scope harnessmodule.ExecutionScope) (Chat, error) {
	if update.Provider != nil {
		provider := harnessservice.NormalizeProviderID(string(*update.Provider))
		if !s.providerAllowed(provider, scope) {
			return chat, usersettings.ErrInvalidChatProvider
		}
		if provider != chat.Provider && update.AccountID == nil {
			// An account ID belongs to one provider. Older clients that change
			// only the provider must not carry the previous provider's account.
			chat.AccountID = ""
		}
		chat.Provider = provider
	}
	return chat.applied(update)
}

// defaults are DefaultSettings with each scope's default provider from the
// catalog.
func (s *Service) defaults() Settings {
	settings := DefaultSettings()
	if provider := s.providers.DefaultProvider(harnessmodule.ScopeHost); provider != "" {
		settings.Chat.Provider = provider
	}
	if provider := s.providers.DefaultProvider(harnessmodule.ScopeProject); provider != "" {
		settings.ProjectChat.Provider = provider
	}
	return settings
}

// providerAllowed reports whether a provider is installed and can run chats
// in scope.
func (s *Service) providerAllowed(provider ChatProvider, scope harnessmodule.ExecutionScope) bool {
	return harnessservice.ValidProviderID(provider) &&
		s.providers.HasProvider(string(provider)) &&
		s.providers.SupportsScope(string(provider), scope)
}
