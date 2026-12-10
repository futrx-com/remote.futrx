package auth

import (
	"fmt"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

// Registry owns the auth callers configured by the harness module catalog.
// Bindings retain catalog order so route registration and diagnostics are
// deterministic.
type Registry struct {
	bindings []Binding
	byID     map[service.ProviderID]int
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{byID: make(map[service.ProviderID]int)}
}

// Register adds binding under its provider ID. It returns ErrInvalidBinding for
// a nil registry, an empty ID, an unknown flow, or a provider that is already
// registered.
func (r *Registry) Register(binding Binding) error {
	if r == nil {
		return fmt.Errorf("%w: registry is nil", ErrInvalidBinding)
	}
	if binding.ID() == "" {
		return fmt.Errorf("%w: provider ID is empty", ErrInvalidBinding)
	}
	if binding.Flow() != FlowCode && binding.Flow() != FlowDevice && binding.Flow() != FlowAPIKey &&
		binding.Flow() != FlowExternal {
		return fmt.Errorf("%w: provider %q has unknown flow %q", ErrInvalidBinding, binding.ID(), binding.Flow())
	}
	if r.byID == nil {
		r.byID = make(map[service.ProviderID]int)
	}
	if _, exists := r.byID[binding.ID()]; exists {
		return fmt.Errorf("%w: provider %q is already registered", ErrInvalidBinding, binding.ID())
	}
	r.byID[binding.ID()] = len(r.bindings)
	r.bindings = append(r.bindings, binding)
	return nil
}

// Lookup returns the binding registered for provider id, and false when there
// is none.
func (r *Registry) Lookup(id service.ProviderID) (Binding, bool) {
	if r == nil {
		return Binding{}, false
	}
	index, ok := r.byID[id]
	if !ok {
		return Binding{}, false
	}
	return r.bindings[index], true
}

// Bindings returns a copy of the registered bindings in registration order.
func (r *Registry) Bindings() []Binding {
	if r == nil {
		return nil
	}
	return append([]Binding(nil), r.bindings...)
}

// AnyAuthenticated reports whether at least one registered binding has a
// usable host-side login. Module runtime readiness additionally applies each
// descriptor's access-gate policy.
func (r *Registry) AnyAuthenticated() bool {
	if r == nil {
		return false
	}
	for _, binding := range r.bindings {
		if binding.Authenticated() {
			return true
		}
	}
	return false
}
