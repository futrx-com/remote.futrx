// Package service is the usersettings module's business logic: each user's
// appearance theme and default chat settings for host and project chats.
//
// The module's constants and errors are in the usersettings package one
// folder up. Code outside the module imports this package as
// usersettingsservice.
package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usersettings/storage"
)

// Service reads and changes users' settings. Callers such as the HTTP handler
// use only Get and Update. The fields are the service's dependencies, not
// settings: settings are loaded from and saved to repo on every call.
type Service struct {
	repo      Repository
	providers ProviderCatalog
	projects  ProjectDirectory
}

// Repository stores each user's settings. storage.Store implements it.
type Repository interface {
	Get(ctx context.Context, key usersettings.Key) (usersettings.Settings, error)
	Save(ctx context.Context, key usersettings.Key, settings usersettings.Settings) (usersettings.Settings, error)
}

// ProviderCatalog reports which chat providers are installed, where they run,
// and which one each scope uses by default.
type ProviderCatalog interface {
	HasProvider(provider string) bool
	SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool
	DefaultProvider(scope harnessmodule.ExecutionScope) harnessservice.ProviderID
}

// ProjectDirectory lists every project that exists, whether or not the caller
// may see it: losing access to a project for a while must not lose the choice
// made there. The project service implements it.
type ProjectDirectory interface {
	List(ctx context.Context) ([]project.Meta, error)
}

// Option configures an optional collaborator of the service.
type Option func(*Service)

var _ Repository = (*storage.Store)(nil)

// Open returns a Service over the settings files in dataDir that checks chat
// providers against providers. The wiring calls it; tests use New.
func Open(dataDir string, providers ProviderCatalog, options ...Option) (*Service, error) {
	store, err := storage.New(dataDir)
	if err != nil {
		return nil, err
	}
	return New(store, providers, options...), nil
}

// New returns a Service that keeps settings in repo and checks chat providers
// against providers.
func New(repo Repository, providers ProviderCatalog, options ...Option) *Service {
	service := &Service{repo: repo, providers: providers}
	for _, option := range options {
		option(service)
	}
	return service
}

// WithProjects lets the service forget the choices of deleted projects.
// Without it they are kept.
func WithProjects(projects ProjectDirectory) Option {
	return func(s *Service) { s.projects = projects }
}

// Get returns the user's settings. Settings never saved come back as the
// defaults, and stored values that are no longer allowed fall back to theirs.
func (s *Service) Get(ctx context.Context, key usersettings.Key) (usersettings.Settings, error) {
	if strings.TrimSpace(string(key)) == "" {
		return usersettings.Settings{}, usersettings.ErrInvalidIdentity
	}

	stored, err := s.repo.Get(ctx, key)
	if errors.Is(err, usersettings.ErrNotFound) {
		return s.defaults(), nil
	}
	if err != nil {
		return usersettings.Settings{}, err
	}
	return s.repair(stored), nil
}

// Update changes only the fields present in input and saves the result. A
// value that is not allowed is rejected with its field's error.
func (s *Service) Update(ctx context.Context, key usersettings.Key, input UpdateInput) (usersettings.Settings, error) {
	settings, err := s.Get(ctx, key)
	if err != nil {
		return usersettings.Settings{}, err
	}
	settings, err = s.apply(settings, input)
	if err != nil {
		return usersettings.Settings{}, err
	}

	if len(input.ProjectChats) > 0 {
		settings.ProjectChats = s.withoutDeletedProjects(ctx, settings.ProjectChats)
	}

	settings.UpdatedAt = time.Now().UnixMilli()
	return s.repo.Save(ctx, key, settings)
}

// repair returns stored settings with every value that is no longer allowed,
// such as a provider that has since been uninstalled, replaced by its
// default, so old settings never fail a request.
func (s *Service) repair(settings usersettings.Settings) usersettings.Settings {
	defaults := s.defaults()

	// Settings written before projectChat existed used chat for both scopes.
	// Keep that choice when its provider can also run in a project.
	if harnessservice.NormalizeProviderID(string(settings.ProjectChat.Provider)) == "" &&
		s.providerAllowed(settings.Chat.Provider, harnessmodule.ScopeProject) {
		settings.ProjectChat = settings.Chat
	}

	settings.Appearance = settings.Appearance.Repaired(defaults.Appearance)
	settings.Chat = s.repairChat(settings.Chat, defaults.Chat, harnessmodule.ScopeHost)
	settings.ProjectChat = s.repairChat(settings.ProjectChat, defaults.ProjectChat, harnessmodule.ScopeProject)
	if len(settings.ProjectChats) > 0 {
		chats := make(map[project.ID]usersettings.Chat, len(settings.ProjectChats))
		for id, chat := range settings.ProjectChats {
			chats[id] = s.repairChat(chat, settings.ProjectChat, harnessmodule.ScopeProject)
		}
		settings.ProjectChats = chats
	}
	return settings
}

// withoutDeletedProjects returns chats without those of projects that no
// longer exist. It keeps them all when the projects cannot be listed.
func (s *Service) withoutDeletedProjects(ctx context.Context, chats map[project.ID]usersettings.Chat) map[project.ID]usersettings.Chat {
	if s.projects == nil {
		return chats
	}
	existing, err := s.projects.List(ctx)
	if err != nil {
		return chats
	}
	kept := make(map[project.ID]usersettings.Chat, len(chats))
	for _, meta := range existing {
		if chat, ok := chats[meta.ID]; ok {
			kept[meta.ID] = chat
		}
	}
	return kept
}

// repairChat is Chat.repaired plus the provider: one that is no longer
// installed or cannot run in scope falls back to the default, with no account.
func (s *Service) repairChat(chat, defaults usersettings.Chat, scope harnessmodule.ExecutionScope) usersettings.Chat {
	chat.Provider = harnessservice.NormalizeProviderID(string(chat.Provider))
	if !s.providerAllowed(chat.Provider, scope) {
		chat.Provider = defaults.Provider
		chat.AccountID = defaults.AccountID
	}
	return chat.Repaired(defaults)
}

// apply returns settings with the fields present in input changed, or the
// error of the first value that is not allowed.
func (s *Service) apply(settings usersettings.Settings, input UpdateInput) (usersettings.Settings, error) {
	var err error
	if input.Appearance != nil {
		if settings.Appearance, err = settings.Appearance.Applied(*input.Appearance); err != nil {
			return usersettings.Settings{}, err
		}
	}
	if input.Chat != nil {
		if settings.Chat, err = s.applyChat(settings.Chat, *input.Chat, harnessmodule.ScopeHost); err != nil {
			return usersettings.Settings{}, err
		}
	}
	if input.ProjectChat != nil {
		if settings.ProjectChat, err = s.applyChat(settings.ProjectChat, *input.ProjectChat, harnessmodule.ScopeProject); err != nil {
			return usersettings.Settings{}, err
		}
	}
	return s.applyProjectChats(settings, input.ProjectChats)
}

// applyProjectChats returns settings with the chats of the projects in updates
// changed. A project without its own starts from ProjectChat, which becomes
// the result, so that the next new project starts with the latest choice.
func (s *Service) applyProjectChats(settings usersettings.Settings, updates map[project.ID]usersettings.ChatUpdate) (usersettings.Settings, error) {
	if len(updates) == 0 {
		return settings, nil
	}
	chats := maps.Clone(settings.ProjectChats)
	if chats == nil {
		chats = make(map[project.ID]usersettings.Chat, len(updates))
	}
	fallback := settings.ProjectChat
	for _, id := range slices.Sorted(maps.Keys(updates)) {
		if !project.ValidID(id) {
			return usersettings.Settings{}, usersettings.ErrInvalidProject
		}
		chat, ok := chats[id]
		if !ok {
			chat = fallback
		}
		chat, err := s.applyChat(chat, updates[id], harnessmodule.ScopeProject)
		if err != nil {
			return usersettings.Settings{}, err
		}
		chats[id] = chat
		settings.ProjectChat = chat
	}
	settings.ProjectChats = chats
	return settings, nil
}

// applyChat is Chat.applied plus the provider, which must be installed and
// able to run in scope.
func (s *Service) applyChat(chat usersettings.Chat, update usersettings.ChatUpdate, scope harnessmodule.ExecutionScope) (usersettings.Chat, error) {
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
	return chat.Applied(update)
}

// defaults are DefaultSettings with each scope's default provider from the
// catalog.
func (s *Service) defaults() usersettings.Settings {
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
func (s *Service) providerAllowed(provider usersettings.ChatProvider, scope harnessmodule.ExecutionScope) bool {
	return harnessservice.ValidProviderID(provider) &&
		s.providers.HasProvider(string(provider)) &&
		s.providers.SupportsScope(string(provider), scope)
}
