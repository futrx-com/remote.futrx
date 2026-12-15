package service

import (
	"fmt"
)

// Registry owns the configured harness implementations, keyed by their stable
// provider identifier. Harnesses are registered once at the composition root and
// looked up by application services at run time.
type Registry struct {
	providers map[ProviderID]Provider
	order     []ProviderID
}

// NewRegistry returns an empty Registry ready for Register calls.
func NewRegistry() *Registry {
	return &Registry{providers: make(map[ProviderID]Provider)}
}

// Register adds provider under its ID and records registration order. It
// returns an error wrapping ErrInvalidProvider when provider is nil, its ID is
// empty, or the ID is already registered. It does no locking, so call it only
// during composition, before lookups start.
func (r *Registry) Register(provider Provider) error {
	if provider == nil {
		return fmt.Errorf("%w: provider is nil", ErrInvalidProvider)
	}
	id := provider.ID()
	if id == "" {
		return fmt.Errorf("%w: provider ID is empty", ErrInvalidProvider)
	}
	if r.providers == nil {
		r.providers = make(map[ProviderID]Provider)
	}
	if _, exists := r.providers[id]; exists {
		return fmt.Errorf("%w: provider %q is already registered", ErrInvalidProvider, id)
	}
	r.providers[id] = provider
	r.order = append(r.order, id)
	return nil
}

// Lookup returns the provider registered under id, or nil when there is none
// or r is nil.
func (r *Registry) Lookup(id ProviderID) Provider {
	if r == nil {
		return nil
	}
	return r.providers[id]
}

// CapabilityProviders returns registered providers in composition order using
// only the capability-discovery contract needed by catalog consumers.
func (r *Registry) CapabilityProviders() []CapabilityProvider {
	if r == nil {
		return nil
	}
	providers := make([]CapabilityProvider, 0, len(r.order))
	for _, id := range r.order {
		if provider := r.providers[id]; provider != nil {
			providers = append(providers, provider)
		}
	}
	return providers
}

// PlanUsageReaders returns, in composition order, the registered providers
// that can read their accounts' plan limits on demand.
func (r *Registry) PlanUsageReaders() []PlanUsageReader {
	if r == nil {
		return nil
	}
	var readers []PlanUsageReader
	for _, id := range r.order {
		if reader, ok := r.providers[id].(PlanUsageReader); ok {
			readers = append(readers, reader)
		}
	}
	return readers
}
