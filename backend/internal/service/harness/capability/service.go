// Package capability aggregates the provider-specific capability catalogs
// exposed by the registered harness CLIs.
//
// Capability discovery may start several comparatively expensive CLI probes (for
// example, Codex app-server and provider model-list commands). Simultaneous
// requests for the same host or project container share one in-flight probe.
// Completed catalogs are cached per execution environment using the healthy
// and degraded TTLs supplied by application configuration. A manual refresh
// bypasses a completed cache entry and starts or joins one discovery flight
// whose result replaces it. A backend restart clears every entry.
package capability

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	serviceauth "github.com/futrx-com/remote.futrx.com/internal/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/service/harness/module"
	serviceproject "github.com/futrx-com/remote.futrx.com/internal/service/project"
)

var (
	ErrProjectLookupUnavailable = errors.New("project lookup unavailable")
	ErrProjectNotFound          = errors.New("project not found")
	ErrAuthenticationRequired   = errors.New("authentication required")
	ErrProjectAccessDenied      = errors.New("project access denied")
)

type ProjectCatalog interface {
	Get(ctx context.Context, id serviceproject.ID) (serviceproject.Meta, error)
	HasAccess(ctx context.Context, id serviceproject.ID, email string) (bool, error)
}

type Authorizer interface {
	CurrentSession(ctx context.Context, cookieValue string) (*serviceauth.Session, error)
	IsAdmin(ctx context.Context, email string) (bool, error)
}

type CapabilityRegistry interface {
	CapabilityProviders() []harness.CapabilityProvider
}

type ScopePolicy interface {
	SupportsScope(provider string, scope harnessmodule.ExecutionScope) bool
}

type DescriptorPolicy interface {
	Descriptor(provider string) (harnessmodule.Descriptor, bool)
}

type ListQuery struct {
	ProjectID     serviceproject.ID
	SessionCookie string
	Refresh       bool
}

type Service struct {
	agents            CapabilityRegistry
	projects          ProjectCatalog
	auth              Authorizer
	capabilityTimeout time.Duration
	scopes            ScopePolicy
	descriptors       DescriptorPolicy
	cache             *catalogCache
	flights           *catalogFlights
}

// Settings are cross-provider discovery policies supplied by the application
// composition root. Provider-specific probe behavior remains in each adapter.
type Settings struct {
	CapabilityTimeout          time.Duration
	CapabilityCacheTTL         time.Duration
	DegradedCapabilityCacheTTL time.Duration
}

func WithScopePolicy(policy ScopePolicy) Option {
	return func(catalog *Service) {
		catalog.scopes = policy
	}
}

type ModulePolicy interface {
	ScopePolicy
	DescriptorPolicy
}

// WithModulePolicy applies the same validated module declarations to scope
// filtering and public capability metadata.
func WithModulePolicy(policy ModulePolicy) Option {
	return func(target *Service) {
		target.scopes = policy
		target.descriptors = policy
	}
}

type Option func(*Service)

func New(
	agents CapabilityRegistry,
	projects ProjectCatalog,
	auth Authorizer,
	settings Settings,
	options ...Option,
) *Service {
	catalog := &Service{
		agents:            agents,
		projects:          projects,
		auth:              auth,
		capabilityTimeout: settings.CapabilityTimeout,
		cache: newCatalogCache(
			settings.CapabilityCacheTTL,
			settings.DegradedCapabilityCacheTTL,
		),
		flights: newCatalogFlights(),
	}
	for _, option := range options {
		if option != nil {
			option(catalog)
		}
	}
	return catalog
}

func (c *Service) List(ctx context.Context, query ListQuery) ([]harness.Capabilities, error) {
	containerName := ""
	flightKey := "host"
	scope := harnessmodule.ScopeHost
	if query.ProjectID != "" {
		if c.projects == nil {
			return nil, ErrProjectLookupUnavailable
		}
		project, err := c.projects.Get(ctx, query.ProjectID)
		if err != nil {
			if errors.Is(err, serviceproject.ErrNotFound) {
				return nil, ErrProjectNotFound
			}
			return nil, err
		}
		if err := c.authorize(ctx, project.ID, query.SessionCookie); err != nil {
			return nil, err
		}
		containerName = project.ContainerName
		flightKey = "project:" + string(project.ID) + ":" + containerName
		scope = harnessmodule.ScopeProject
	}

	return c.listScope(ctx, containerName, flightKey, scope, query.Refresh)
}

// HandoffBudget reads the same cached catalog as the model selector. The
// runner has already authorized the chat and resolves its container itself.
func (c *Service) HandoffBudget(ctx context.Context, projectID, container string, provider harness.ProviderID, model string) (int, error) {
	scope, key := harnessmodule.ScopeHost, "host"
	if projectID != "" {
		if container == "" {
			return 0, errors.New("project container unavailable for model discovery")
		}
		scope, key = harnessmodule.ScopeProject, "project:"+projectID+":"+container
	}
	catalogs, err := c.listScope(ctx, container, key, scope, false)
	if err != nil {
		return 0, err
	}
	for _, caps := range catalogs {
		if caps.Provider == provider {
			for _, m := range caps.Models {
				if m.ID == model {
					return m.HandoffInputBytes, nil
				}
			}
		}
	}
	return harness.HandoffBudgetBytes(provider, 0), nil
}

func (c *Service) listScope(ctx context.Context, containerName, flightKey string, scope harnessmodule.ExecutionScope, refresh bool) ([]harness.Capabilities, error) {
	if !refresh {
		if cached, ok := c.cache.load(flightKey); ok {
			return cached, nil
		}
	}

	return c.flights.do(ctx, flightKey, func(discoveryCtx context.Context) ([]harness.Capabilities, error) {
		// A catalog may have completed between the optimistic cache check and
		// this caller becoming the flight leader.
		if !refresh {
			if cached, ok := c.cache.load(flightKey); ok {
				return cached, nil
			}
		}
		providers := c.capabilityProviders(scope)
		result := make([]harness.Capabilities, len(providers))
		var wait sync.WaitGroup
		for index, provider := range providers {
			wait.Add(1)
			go func() {
				defer wait.Done()
				probeCtx := discoveryCtx
				cancel := func() {}
				if c.capabilityTimeout > 0 {
					probeCtx, cancel = context.WithTimeout(discoveryCtx, c.capabilityTimeout)
				}
				defer cancel()
				caps, err := provider.Capabilities(
					probeCtx,
					harness.CapabilityRequest{ContainerName: containerName},
				)
				caps.Provider = provider.ID()
				c.decorate(&caps)
				for i, m := range caps.Models {
					caps.Models[i].HandoffInputBytes = harness.HandoffBudgetBytes(caps.Provider, m.ContextWindowTokens)
				}
				if caps.Source == "" {
					caps.Source = harness.CapabilitySourceFallback
				}
				if err != nil && caps.Warning == "" {
					caps.Warning = "Provider capabilities are temporarily unavailable"
				}
				if caps.Models == nil {
					caps.Models = []harness.ModelCapability{}
				}
				if caps.Modes == nil {
					caps.Modes = []harness.CapabilityOption{}
				}
				result[index] = caps
			}()
		}
		wait.Wait()
		c.cache.store(flightKey, result)
		return result, nil
	})
}

func (c *Service) decorate(capabilities *harness.Capabilities) {
	if capabilities == nil || c.descriptors == nil {
		return
	}
	descriptor, ok := c.descriptors.Descriptor(string(capabilities.Provider))
	if !ok {
		return
	}
	capabilities.Label = descriptor.Label
	capabilities.Default = descriptor.Default
	capabilities.ExecutionScopes = make([]string, len(descriptor.ExecutionScopes))
	for index, scope := range descriptor.ExecutionScopes {
		capabilities.ExecutionScopes[index] = string(scope)
	}
	var apiKey *harness.CapabilityAPIKeyAuthentication
	if descriptor.APIKeyAuth != nil {
		apiKey = &harness.CapabilityAPIKeyAuthentication{
			CreateURL:       descriptor.APIKeyAuth.CreateURL,
			CreateLabel:     descriptor.APIKeyAuth.CreateLabel,
			CredentialLabel: descriptor.APIKeyAuth.CredentialLabel,
		}
	}
	capabilities.Authentication = harness.CapabilityAuthentication{
		Mode:                string(descriptor.Auth),
		Instructions:        descriptor.AuthInstructions,
		SatisfiesAccessGate: descriptor.SatisfiesAccessGate,
		APIKey:              apiKey,
	}
	capabilities.Features = harness.CapabilityFeatures{
		Sessions: harness.CapabilitySessionSupport{
			Resume: descriptor.Features.Sessions.Resume,
			Fork:   descriptor.Features.Sessions.Fork,
		},
		Skills:                string(descriptor.Features.Skills),
		BrowserTools:          descriptor.Features.BrowserTools,
		ApplicationTools:      descriptor.Features.ApplicationTools,
		ExecutionPolicies:     descriptor.Features.ExecutionPolicies,
		StreamingPresentation: string(descriptor.Features.StreamingPresentation),
	}
	if capabilities.Features.StreamingPresentation == "" {
		capabilities.Features.StreamingPresentation = string(harnessmodule.StreamingTokens)
	}
}

func (c *Service) capabilityProviders(scope harnessmodule.ExecutionScope) []harness.CapabilityProvider {
	providers := c.agents.CapabilityProviders()
	if c.scopes == nil {
		return providers
	}
	filtered := make([]harness.CapabilityProvider, 0, len(providers))
	for _, provider := range providers {
		if c.scopes.SupportsScope(string(provider.ID()), scope) {
			filtered = append(filtered, provider)
		}
	}
	return filtered
}

func (c *Service) authorize(ctx context.Context, projectID serviceproject.ID, cookie string) error {
	if c.auth == nil {
		return nil
	}
	session, err := c.auth.CurrentSession(ctx, cookie)
	if err != nil || session == nil {
		return ErrAuthenticationRequired
	}
	email := strings.ToLower(strings.TrimSpace(session.Email))
	if email == "" {
		return ErrAuthenticationRequired
	}
	isAdmin, _ := c.auth.IsAdmin(ctx, email)
	if isAdmin {
		return nil
	}
	hasAccess, err := c.projects.HasAccess(ctx, projectID, email)
	if err != nil {
		return err
	}
	if !hasAccess {
		return ErrProjectAccessDenied
	}
	return nil
}
