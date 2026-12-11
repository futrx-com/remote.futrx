package module

import (
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// Catalog is the immutable composition source for all configured harnesss.
// Order is intentional and is preserved in provisioning, runtime, auth, and
// capability views.
type Catalog struct {
	factories []Factory
	byID      map[service.ProviderID]int
}

// Runtime is the single validated view of configured harnesss. It owns the
// provider and authentication registries so callers cannot combine runtime
// components built from different catalogs.
type Runtime struct {
	catalog   *Catalog
	providers *service.Registry
	auth      *auth.Registry
}

// NewCatalog returns a Catalog of the given factories in order. It fails with
// ErrInvalidCatalog when there are none, or when any descriptor is invalid,
// has no builder, repeats a provider ID, is a second default, or shares a
// persistent-state device, host directory, or overlapping container path with
// another provider.
func NewCatalog(factories ...Factory) (*Catalog, error) {
	catalog := &Catalog{
		factories: append([]Factory(nil), factories...),
		byID:      make(map[service.ProviderID]int, len(factories)),
	}
	if len(catalog.factories) == 0 {
		return nil, fmt.Errorf("%w: no factories", ErrInvalidCatalog)
	}
	stateDevices := make(map[string]service.ProviderID)
	stateHosts := make(map[string]service.ProviderID)
	stateTargets := make(map[string]service.ProviderID)
	var defaultProvider service.ProviderID
	for index, factory := range catalog.factories {
		descriptor := factory.Descriptor()
		if err := validateDescriptor(descriptor, factory.profile); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidCatalog, err)
		}
		if factory.build == nil {
			return nil, fmt.Errorf("%w: provider %q has no builder", ErrInvalidCatalog, descriptor.ID)
		}
		if _, exists := catalog.byID[descriptor.ID]; exists {
			return nil, fmt.Errorf("%w: provider %q is duplicated", ErrInvalidCatalog, descriptor.ID)
		}
		if descriptor.Default {
			if defaultProvider != "" {
				return nil, fmt.Errorf(
					"%w: providers %q and %q are both defaults",
					ErrInvalidCatalog,
					defaultProvider,
					descriptor.ID,
				)
			}
			defaultProvider = descriptor.ID
		}
		if factory.profile != nil {
			for _, state := range factory.profile.PersistentState {
				if owner, exists := stateDevices[state.Device]; exists {
					return nil, duplicateStateMountError(descriptor.ID, owner, "device", state.Device)
				}
				if owner, exists := stateHosts[state.HostDirectory]; exists {
					return nil, duplicateStateMountError(descriptor.ID, owner, "host directory", state.HostDirectory)
				}
				for target, owner := range stateTargets {
					if statePathsOverlap(target, state.ContainerPath) {
						return nil, duplicateStateMountError(descriptor.ID, owner, "container path", state.ContainerPath)
					}
				}
				stateDevices[state.Device] = descriptor.ID
				stateHosts[state.HostDirectory] = descriptor.ID
				stateTargets[state.ContainerPath] = descriptor.ID
			}
		}
		catalog.byID[descriptor.ID] = index
	}
	return catalog, nil
}

// statePathsOverlap reports whether two container paths are equal or one lies
// inside the other.
func statePathsOverlap(left, right string) bool {
	return left == right || strings.HasPrefix(left, right+"/") || strings.HasPrefix(right, left+"/")
}

// duplicateStateMountError returns an ErrInvalidCatalog error saying that
// provider and owner share the persistent-state field with the given value.
func duplicateStateMountError(provider, owner service.ProviderID, field, value string) error {
	return fmt.Errorf(
		"%w: providers %q and %q share persistent-state %s %q",
		ErrInvalidCatalog,
		owner,
		provider,
		field,
		value,
	)
}

// Descriptors returns copies of every provider's descriptor in catalog order,
// or nil for a nil Catalog.
func (c *Catalog) Descriptors() []Descriptor {
	if c == nil {
		return nil
	}
	descriptors := make([]Descriptor, len(c.factories))
	for index, factory := range c.factories {
		descriptors[index] = factory.Descriptor()
	}
	return descriptors
}

// Descriptor returns a copy of the named provider's descriptor, and false when
// the provider is not in the catalog.
func (c *Catalog) Descriptor(provider string) (Descriptor, bool) {
	if c == nil {
		return Descriptor{}, false
	}
	index, ok := c.byID[service.ProviderID(provider)]
	if !ok {
		return Descriptor{}, false
	}
	return c.factories[index].Descriptor(), true
}

// HasProvider reports whether the named provider is in the catalog.
func (c *Catalog) HasProvider(provider string) bool {
	if c == nil {
		return false
	}
	_, ok := c.byID[service.ProviderID(provider)]
	return ok
}

// SupportsScope reports whether a configured provider may execute in the
// requested environment. Membership alone is insufficient: a host-only
// adapter must never be launched for a project chat, and vice versa.
func (c *Catalog) SupportsScope(provider string, scope ExecutionScope) bool {
	descriptor, ok := c.Descriptor(provider)
	if !ok {
		return false
	}
	for _, configured := range descriptor.ExecutionScopes {
		if configured == scope {
			return true
		}
	}
	return false
}

// DefaultProvider returns the explicitly preferred provider for a scope, or
// the first compatible module when no preference is declared. Catalog order
// is deterministic, so this fallback is stable.
func (c *Catalog) DefaultProvider(scope ExecutionScope) service.ProviderID {
	if c == nil {
		return ""
	}
	var first service.ProviderID
	for _, factory := range c.factories {
		descriptor := factory.Descriptor()
		if !c.SupportsScope(string(descriptor.ID), scope) {
			continue
		}
		if first == "" {
			first = descriptor.ID
		}
		if descriptor.Default {
			return descriptor.ID
		}
	}
	return first
}

// accessReady reports whether any module declared as an onboarding gate can
// run. No-auth modules are immediately ready; managed flows require a live
// authenticated binding. External flows cannot be gate providers because the
// platform has no authoritative status signal for them.
func (c *Catalog) accessReady(bindings *auth.Registry) bool {
	if c == nil {
		return false
	}
	for _, factory := range c.factories {
		descriptor := factory.Descriptor()
		if !descriptor.SatisfiesAccessGate {
			continue
		}
		if descriptor.Auth == AuthNone {
			return true
		}
		binding, ok := bindings.Lookup(descriptor.ID)
		if ok && binding.Authenticated() {
			return true
		}
	}
	return false
}

// ValidateAccessGate rejects a catalog that would leave an authenticated
// deployment permanently behind the provider-onboarding gate. Auth-disabled
// consumers do not need to call this validation.
func (c *Catalog) ValidateAccessGate() error {
	if c != nil {
		for _, factory := range c.factories {
			if factory.Descriptor().SatisfiesAccessGate {
				return nil
			}
		}
	}
	return ErrNoAccessGate
}

// LegacySkillRoots returns a copy of the provider-specific host folders to scan
// for user skills, or nil when the provider is unknown.
func (c *Catalog) LegacySkillRoots(provider string) []string {
	descriptor, ok := c.Descriptor(provider)
	if !ok {
		return nil
	}
	return append([]string(nil), descriptor.LegacySkillRoots...)
}

// workspaceSkillHome returns the provider's project compatibility directory
// for skills from its provisioning profile, or "" when the provider is
// unknown or its profile declares none.
func (c *Catalog) workspaceSkillHome(provider string) string {
	if c == nil {
		return ""
	}
	index, ok := c.byID[service.ProviderID(provider)]
	if !ok {
		return ""
	}
	profile := c.factories[index].profile
	if profile == nil || profile.WorkspaceSkills == nil {
		return ""
	}
	return profile.WorkspaceSkills.WorkspaceHome
}

// SupportsNativeFork lets orchestration decide whether a copied chat may send
// the provider's session ID back with a native fork request.
func (c *Catalog) SupportsNativeFork(provider string) bool {
	descriptor, ok := c.Descriptor(provider)
	return ok && descriptor.Features.Sessions.Fork
}

// Profiles returns copies of the provisioning profiles of providers that run in
// project containers, in catalog order. The container stack provisions
// project containers from them.
func (c *Catalog) Profiles() []provisioning.Profile {
	if c == nil {
		return nil
	}
	profiles := make([]provisioning.Profile, 0, len(c.factories))
	for _, factory := range c.factories {
		descriptor := factory.Descriptor()
		if profile := factory.profile; profile != nil && c.SupportsScope(string(descriptor.ID), ScopeProject) {
			profiles = append(profiles, profile.Clone())
		}
	}
	return profiles
}

// HostProfiles returns local CLI policies in module order. Host-only remote
// integrations may omit a profile and therefore require no host installation.
func (c *Catalog) HostProfiles() []provisioning.Profile {
	if c == nil {
		return nil
	}
	profiles := make([]provisioning.Profile, 0, len(c.factories))
	for _, factory := range c.factories {
		descriptor := factory.Descriptor()
		if profile := factory.profile; profile != nil && c.SupportsScope(string(descriptor.ID), ScopeHost) {
			profiles = append(profiles, profile.Clone())
		}
	}
	return profiles
}

// Build calls every factory with deps and registers the resulting providers
// and auth bindings, in catalog order, into a new Runtime. It stops at the
// first build or registration error.
func (c *Catalog) Build(deps BuildDependencies) (*Runtime, error) {
	if c == nil {
		return nil, fmt.Errorf("%w: catalog is nil", ErrInvalidCatalog)
	}
	providers := service.NewRegistry()
	authRegistry := auth.NewRegistry()
	for _, factory := range c.factories {
		components, err := factory.buildComponents(deps)
		if err != nil {
			return nil, err
		}
		if err := providers.Register(components.Provider); err != nil {
			return nil, err
		}
		if components.Auth != nil {
			if err := authRegistry.Register(*components.Auth); err != nil {
				return nil, err
			}
		}
	}
	return &Runtime{catalog: c, providers: providers, auth: authRegistry}, nil
}

// Lookup returns a configured provider by stable ID.
func (r *Runtime) Lookup(id service.ProviderID) service.Provider {
	if r == nil {
		return nil
	}
	return r.providers.Lookup(id)
}

// CapabilityProviders returns providers in validated module order.
func (r *Runtime) CapabilityProviders() []service.CapabilityProvider {
	if r == nil {
		return nil
	}
	return r.providers.CapabilityProviders()
}

// PlanUsageReaders returns the providers that can read their accounts' plan
// limits on demand, in validated module order.
func (r *Runtime) PlanUsageReaders() []service.PlanUsageReader {
	if r == nil {
		return nil
	}
	return r.providers.PlanUsageReaders()
}

// Bindings returns a copy of the list of auth bindings in module order.
func (r *Runtime) Bindings() []auth.Binding {
	if r == nil {
		return nil
	}
	return r.auth.Bindings()
}

// AuthBinding returns the provider's auth binding, and false when it has none.
func (r *Runtime) AuthBinding(id service.ProviderID) (auth.Binding, bool) {
	if r == nil {
		return auth.Binding{}, false
	}
	return r.auth.Lookup(id)
}

// AnyAuthenticated reports whether any provider's auth binding currently has a
// usable login, ignoring access-gate policy (see AccessReady).
func (r *Runtime) AnyAuthenticated() bool {
	return r != nil && r.auth.AnyAuthenticated()
}

// AccessReady reports whether at least one access-gate provider can run now:
// it needs no auth or its managed login is authenticated.
func (r *Runtime) AccessReady() bool {
	return r != nil && r.catalog.accessReady(r.auth)
}

// Descriptors returns copies of every provider's descriptor in module order.
func (r *Runtime) Descriptors() []Descriptor {
	if r == nil {
		return nil
	}
	return r.catalog.Descriptors()
}

// Descriptor returns a copy of the named provider's descriptor, and false when
// the provider is not configured.
func (r *Runtime) Descriptor(provider string) (Descriptor, bool) {
	if r == nil {
		return Descriptor{}, false
	}
	return r.catalog.Descriptor(provider)
}

// HasProvider reports whether the named provider is configured.
func (r *Runtime) HasProvider(provider string) bool {
	return r != nil && r.catalog.HasProvider(provider)
}

// SupportsScope reports whether the named provider may run in scope; see
// Catalog.SupportsScope.
func (r *Runtime) SupportsScope(provider string, scope ExecutionScope) bool {
	return r != nil && r.catalog.SupportsScope(provider, scope)
}

// DefaultProvider returns the default provider for scope, or the first one
// that supports it; see Catalog.DefaultProvider.
func (r *Runtime) DefaultProvider(scope ExecutionScope) service.ProviderID {
	if r == nil {
		return ""
	}
	return r.catalog.DefaultProvider(scope)
}

// LegacySkillRoots returns the provider-specific host folders to scan for
// user skills; see Catalog.LegacySkillRoots.
func (r *Runtime) LegacySkillRoots(provider string) []string {
	if r == nil {
		return nil
	}
	return r.catalog.LegacySkillRoots(provider)
}

// WorkspaceSkillHome returns the provider's project compatibility directory
// from the exact provisioning profile validated for this runtime.
func (r *Runtime) WorkspaceSkillHome(provider string) string {
	if r == nil {
		return ""
	}
	return r.catalog.workspaceSkillHome(provider)
}

// SupportsNativeFork reports whether the provider can fork its own sessions,
// so a copied chat may send the provider's session ID with a fork request.
func (r *Runtime) SupportsNativeFork(provider string) bool {
	return r != nil && r.catalog.SupportsNativeFork(provider)
}
