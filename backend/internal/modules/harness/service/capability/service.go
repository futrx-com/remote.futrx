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
	"slices"
	"strings"
	"sync"
	"time"

	authservice "github.com/futrx-com/remote.futrx.com/internal/modules/auth/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/modules/project/service"
)

// ProjectCatalog looks up a project and checks whether a user's email has
// access to it. List uses it to find a project's container and authorize the caller.
type ProjectCatalog interface {
	Get(ctx context.Context, id project.ID) (project.Meta, error)
	HasAccess(ctx context.Context, id project.ID, email string) (bool, error)
}

// Authorizer resolves the signed-in session from a session cookie and reports
// whether an email belongs to an administrator.
type Authorizer interface {
	CurrentSession(ctx context.Context, cookieValue string) (*authservice.Session, error)
	IsAdmin(ctx context.Context, email string) (bool, error)
}

// CapabilityRegistry supplies the registered harness providers that can report
// a capability catalog.
type CapabilityRegistry interface {
	CapabilityProviders() []service.CapabilityProvider
}

// ScopePolicy reports whether a provider may run in an execution scope (host or
// project). Only providers allowed in the requested scope are probed.
type ScopePolicy interface {
	SupportsScope(provider string, scope module.ExecutionScope) bool
}

// DescriptorPolicy returns a provider's declared module descriptor, whose label,
// authentication and feature metadata are copied into its catalog.
type DescriptorPolicy interface {
	Descriptor(provider string) (module.Descriptor, bool)
}

// ContainerStates reports a project container's runtime state. With it, a
// project's catalogs discovered while its container was not running, such
// as while an update replaces it, are kept only for the transient TTL,
// not the degraded one, so the next look reads the CLIs again.
type ContainerStates interface {
	State(ctx context.Context, containerName string) (projectservice.ContainerState, error)
}

// ListQuery selects the catalogs to list: the host when ProjectID is empty,
// otherwise that project's container. SessionCookie identifies the caller for
// project authorization, and Refresh bypasses a cached result.
type ListQuery struct {
	ProjectID     string
	SessionCookie string
	Refresh       bool
}

// Service discovers, caches and serves the capability catalogs of the
// registered harness providers for the host or a project container. It is safe
// for concurrent use.
type Service struct {
	accountScope      func(context.Context) string
	agents            CapabilityRegistry
	projects          ProjectCatalog
	auth              Authorizer
	capabilityTimeout time.Duration
	scopes            ScopePolicy
	descriptors       DescriptorPolicy
	states            ContainerStates
	transientTTL      time.Duration
	cache             *catalogCache
	flights           *catalogFlights
}

// Settings are cross-provider discovery policies supplied by the application
// composition root. Provider-specific probe behavior remains in each adapter.
type Settings struct {
	CapabilityTimeout          time.Duration
	CapabilityCacheTTL         time.Duration
	DegradedCapabilityCacheTTL time.Duration
	// TransientCacheTTL keeps catalogs read while a project's container was
	// not running (see ContainerStates) or by a probe that ran out of time,
	// such as on a host busy after a deploy: failures that the next read
	// is likely not to repeat.
	TransientCacheTTL time.Duration
}

// ModulePolicy provides both scope filtering and provider descriptors from one
// set of module declarations. See WithModulePolicy.
type ModulePolicy interface {
	ScopePolicy
	DescriptorPolicy
}

// Option sets an optional policy on the Service built by New.
type Option func(*Service)

// WithAccountScope separates cached catalogs and concurrent discoveries by
// signed-in user and grant revision, including when the project is shared.
func WithAccountScope(scope func(context.Context) string) Option {
	return func(c *Service) { c.accountScope = scope }
}

// WithScopePolicy limits discovery to the providers that policy allows in the
// requested scope. Unlike WithModulePolicy it sets no descriptor policy.
func WithScopePolicy(policy ScopePolicy) Option {
	return func(catalog *Service) {
		catalog.scopes = policy
	}
}

// WithModulePolicy applies the same validated module declarations to scope
// filtering and public capability metadata.
func WithModulePolicy(policy ModulePolicy) Option {
	return func(target *Service) {
		target.scopes = policy
		target.descriptors = policy
	}
}

// WithContainerStates keeps a project's catalogs discovered while its
// container was not running, as states reports it, only for the transient
// TTL.
func WithContainerStates(states ContainerStates) Option {
	return func(target *Service) {
		target.states = states
	}
}

// New returns a Service that discovers catalogs through agents, resolves and
// authorizes projects through projects and auth, and applies the timeout and
// cache TTLs in settings. Nil options are skipped. A nil auth disables project
// authorization; a nil projects makes project queries fail.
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
		transientTTL:      settings.TransientCacheTTL,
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

// List returns one catalog per provider for the host, or for the project's
// container when query.ProjectID is set, from the cache unless query.Refresh is
// set. A project query fails with ErrProjectLookupUnavailable, ErrProjectNotFound,
// ErrAuthenticationRequired or ErrProjectAccessDenied. A provider whose probe
// fails gets a fallback entry with a warning instead of failing the call.
func (c *Service) List(ctx context.Context, query ListQuery) ([]service.Capabilities, error) {
	containerName := ""
	flightKey := "host"
	scope := module.ScopeHost
	if query.ProjectID != "" {
		if c.projects == nil {
			return nil, ErrProjectLookupUnavailable
		}
		meta, err := c.projects.Get(ctx, project.ID(query.ProjectID))
		if err != nil {
			if errors.Is(err, project.ErrNotFound) {
				return nil, ErrProjectNotFound
			}
			return nil, err
		}
		if err := c.authorize(ctx, meta.ID, query.SessionCookie); err != nil {
			return nil, err
		}
		containerName = meta.ContainerName
		flightKey = "project:" + string(meta.ID) + ":" + containerName
		scope = module.ScopeProject
	}

	return c.listScope(ctx, containerName, flightKey, scope, query.Refresh)
}

// ContextWindow returns the context window in tokens that provider's catalog
// reports for model on the host, or in container when projectID is set. It
// returns 0 and no error when the provider or model is not listed. It does not
// authorize the caller and may run discovery when no catalog is cached.
func (c *Service) ContextWindow(ctx context.Context, projectID, container string, provider service.ProviderID, model string) (int, error) {
	scope, key := module.ScopeHost, "host"
	if projectID != "" {
		if container == "" {
			return 0, errors.New("project container unavailable for model discovery")
		}
		scope, key = module.ScopeProject, "project:"+projectID+":"+container
	}
	catalogs, err := c.listScope(ctx, container, key, scope, false)
	if err != nil {
		return 0, err
	}
	for _, caps := range catalogs {
		if caps.Provider == provider {
			for _, m := range caps.Models {
				if m.ID == model {
					return m.ContextWindowTokens, nil
				}
			}
		}
	}
	return 0, nil
}

// listScope returns the catalogs cached under flightKey, or (always when
// refresh is set) probes every provider allowed in scope in parallel, each
// bounded by the capability timeout, normalizes and caches the results:
// for the transient TTL when the project's container was not running
// before or after the probes, or a probe ran out of time. Concurrent calls
// for one key share a discovery. Provider failures become warnings; only an ended ctx makes it
// return an error.
func (c *Service) listScope(ctx context.Context, containerName, flightKey string, scope module.ExecutionScope, refresh bool) ([]service.Capabilities, error) {
	if c.accountScope != nil {
		flightKey += ":" + c.accountScope(ctx)
	}
	if !refresh {
		if cached, ok := c.cache.load(flightKey); ok {
			return cached.result, nil
		}
	}

	return c.flights.do(ctx, flightKey, func(discoveryCtx context.Context) ([]service.Capabilities, error) {
		// A catalog may have completed between the optimistic cache check and
		// this caller becoming the flight leader.
		var cached catalogCacheEntry
		if !refresh {
			var complete bool
			cached, complete = c.cache.load(flightKey)
			if complete {
				return cached.result, nil
			}
		}
		running := c.containerRunning(discoveryCtx, scope, containerName)
		providers := c.capabilityProviders(scope)
		result := make([]service.Capabilities, len(providers))
		timedOut := make([]bool, len(providers))
		var wait sync.WaitGroup
		for index, provider := range providers {
			if index < len(cached.result) {
				prior := cached.result[index]
				if prior.Provider == provider.ID() && !prior.RefreshPending {
					result[index] = prior
					continue
				}
			}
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
					service.CapabilityRequest{ContainerName: containerName},
				)
				timedOut[index] = probeCtx.Err() != nil
				caps.Provider = provider.ID()
				c.decorate(&caps)
				if caps.Source == "" {
					caps.Source = service.CapabilitySourceFallback
				}
				if err != nil && caps.Warning == "" {
					caps.Warning = "Provider capabilities are temporarily unavailable"
				}
				if caps.Models == nil {
					caps.Models = []service.ModelCapability{}
				}
				if caps.Modes == nil {
					caps.Modes = []service.CapabilityOption{}
				}
				result[index] = caps
			}()
		}
		wait.Wait()
		ttl := c.cache.ttl(result)
		if !running || slices.Contains(timedOut, true) || !c.containerRunning(discoveryCtx, scope, containerName) {
			ttl = c.transientTTL
		}
		c.cache.store(flightKey, result, ttl, cached.expiresAt)
		return result, nil
	})
}

// containerRunning reports whether the catalogs of scope can be read from
// containerName: always for the host or without ContainerStates, and for a
// project only while its container runs. A state that cannot be read counts
// as not running.
func (c *Service) containerRunning(ctx context.Context, scope module.ExecutionScope, containerName string) bool {
	if scope != module.ScopeProject || c.states == nil || containerName == "" {
		return true
	}
	state, err := c.states.State(ctx, containerName)
	return err == nil && state == project.ContainerStateRunning
}

// decorate copies the provider's declared label, default flag, execution
// scopes, authentication and feature metadata into capabilities, defaulting
// streaming presentation to tokens. Without a descriptor it changes nothing.
func (c *Service) decorate(capabilities *service.Capabilities) {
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
	var apiKey *service.CapabilityAPIKeyAuthentication
	if descriptor.APIKeyAuth != nil {
		apiKey = &service.CapabilityAPIKeyAuthentication{
			CreateURL:       descriptor.APIKeyAuth.CreateURL,
			CreateLabel:     descriptor.APIKeyAuth.CreateLabel,
			CredentialLabel: descriptor.APIKeyAuth.CredentialLabel,
		}
	}
	capabilities.Authentication = service.CapabilityAuthentication{
		Mode:                string(descriptor.Auth),
		Instructions:        descriptor.AuthInstructions,
		SatisfiesAccessGate: descriptor.SatisfiesAccessGate,
		APIKey:              apiKey,
	}
	capabilities.Pairing = nil
	if pairing := descriptor.Pairing; pairing != nil {
		capabilities.Pairing = &service.CapabilityPairing{Family: pairing.Family, FamilyLabel: pairing.FamilyLabel, Vendor: pairing.Vendor}
	}
	capabilities.Features = service.CapabilityFeatures{
		Sessions: service.CapabilitySessionSupport{
			Resume: descriptor.Features.Sessions.Resume,
			Fork:   descriptor.Features.Sessions.Fork,
		},
		Skills:                string(descriptor.Features.Skills),
		ApplicationTools:      descriptor.Features.ApplicationTools,
		ExecutionPolicies:     descriptor.Features.ExecutionPolicies,
		StreamingPresentation: string(descriptor.Features.StreamingPresentation),
	}
	if capabilities.Features.StreamingPresentation == "" {
		capabilities.Features.StreamingPresentation = string(module.StreamingTokens)
	}
}

// capabilityProviders returns the registered providers that the scope policy
// allows in scope, or all of them when no scope policy is set.
func (c *Service) capabilityProviders(scope module.ExecutionScope) []service.CapabilityProvider {
	providers := c.agents.CapabilityProviders()
	if c.scopes == nil {
		return providers
	}
	filtered := make([]service.CapabilityProvider, 0, len(providers))
	for _, provider := range providers {
		if c.scopes.SupportsScope(string(provider.ID()), scope) {
			filtered = append(filtered, provider)
		}
	}
	return filtered
}

// authorize checks that the session identified by cookie may use projectID:
// admins always may, other users need project access. It returns
// ErrAuthenticationRequired without a valid session and ErrProjectAccessDenied
// without access. An admin lookup error counts as not admin. With no
// Authorizer configured it allows every caller.
func (c *Service) authorize(ctx context.Context, projectID project.ID, cookie string) error {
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

// ListAuthorized discovers models after the caller has authorized the chat
// and its project. It uses the same account-scoped cache as browser discovery.
func (c *Service) ListAuthorized(ctx context.Context, projectID string) ([]service.Capabilities, error) {
	if projectID == "" {
		return c.List(ctx, ListQuery{})
	}
	if c.projects == nil {
		return nil, ErrProjectLookupUnavailable
	}
	m, err := c.projects.Get(ctx, project.ID(projectID))
	if err != nil {
		return nil, err
	}
	return c.listScope(ctx, m.ContainerName, "project:"+string(m.ID)+":"+m.ContainerName, module.ScopeProject, false)
}
