package access

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
)

var errNilDefinitions = errors.New("no definitions")

// ApplicationKeyPrefix is the reserved key namespace of permissions declared by
// installed applications. Code-owned definitions never use it, and the only
// definitions that may use it are those supplied through
// ReplaceApplicationDefinitions.
const ApplicationKeyPrefix = "app."

// applicationOverlay is one immutable snapshot of the application-declared
// definitions. It is replaced whole, never edited.
type applicationOverlay struct {
	definitions map[Key]Definition
	keys        []Key
}

// Registry is the catalog of permission definitions. The code-owned part is
// immutable; the application overlay is replaced atomically as a whole by
// ReplaceApplicationDefinitions. It stores no assignments and decides no
// access; the Evaluator does that.
type Registry struct {
	definitions map[Key]Definition
	keys        []Key
	overlay     atomic.Pointer[applicationOverlay]
}

// IsApplicationKey reports whether key lies in the application namespace.
func IsApplicationKey(key Key) bool {
	return strings.HasPrefix(string(key), ApplicationKeyPrefix)
}

// NewRegistry validates the definition groups and freezes them into a
// registry. A group is what one owning service exports from its
// PermissionDefinitions function.
func NewRegistry(groups ...[]Definition) (*Registry, error) {
	registry := &Registry{definitions: make(map[Key]Definition)}
	for _, group := range groups {
		for _, definition := range group {
			if definition.Baseline == "" {
				definition.Baseline = BaselineNone
			}
			if err := definition.Validate(); err != nil {
				return nil, err
			}
			if IsApplicationKey(definition.Key) {
				return nil, fmt.Errorf("%w: key %q uses the reserved %q namespace, which only installed applications may declare",
					ErrInvalidDefinition, definition.Key, ApplicationKeyPrefix)
			}
			if _, dup := registry.definitions[definition.Key]; dup {
				return nil, fmt.Errorf("%w: duplicate key %q", ErrInvalidDefinition, definition.Key)
			}
			definition.Scopes = slices.Clone(definition.Scopes)
			registry.definitions[definition.Key] = definition
			registry.keys = append(registry.keys, definition.Key)
		}
	}
	if len(registry.keys) == 0 {
		return nil, fmt.Errorf("%w: %w", ErrInvalidDefinition, errNilDefinitions)
	}
	slices.Sort(registry.keys)
	return registry, nil
}

// MustRegistry is NewRegistry for the composition root, where an invalid
// catalog is a programming error that must stop startup.
func MustRegistry(groups ...[]Definition) *Registry {
	registry, err := NewRegistry(groups...)
	if err != nil {
		panic(err)
	}
	return registry
}

// ReplaceApplicationDefinitions replaces the whole application overlay with
// defs. Every definition must be in the application namespace, valid,
// non-delegable, limited to project and platform scope, and unique; on any
// error the current overlay is left untouched. Nil or empty defs clear it.
//
// The swap is atomic: concurrent readers see either the previous overlay or
// the new one, never a mixture. It is a composition-time operation, not an
// operator or request-path one.
func (r *Registry) ReplaceApplicationDefinitions(defs []Definition) error {
	next := &applicationOverlay{definitions: make(map[Key]Definition, len(defs))}
	for _, definition := range defs {
		if definition.Baseline == "" {
			definition.Baseline = BaselineNone
		}
		if err := definition.Validate(); err != nil {
			return err
		}
		if !IsApplicationKey(definition.Key) {
			return fmt.Errorf("%w: key %q is outside the %q namespace", ErrInvalidDefinition, definition.Key, ApplicationKeyPrefix)
		}
		if definition.Delegable {
			return fmt.Errorf("%w: application permission %q cannot be delegable", ErrInvalidDefinition, definition.Key)
		}
		for _, kind := range definition.Scopes {
			if kind != ScopeProject && kind != ScopePlatform {
				return fmt.Errorf("%w: application permission %q cannot apply at %s scope", ErrInvalidDefinition, definition.Key, kind)
			}
		}
		if _, dup := next.definitions[definition.Key]; dup {
			return fmt.Errorf("%w: duplicate key %q", ErrInvalidDefinition, definition.Key)
		}
		if _, clash := r.definitions[definition.Key]; clash {
			return fmt.Errorf("%w: key %q is already code-owned", ErrInvalidDefinition, definition.Key)
		}
		definition.Scopes = slices.Clone(definition.Scopes)
		next.definitions[definition.Key] = definition
		next.keys = append(next.keys, definition.Key)
	}
	slices.Sort(next.keys)
	r.overlay.Store(next)
	return nil
}

// Lookup returns the definition registered for key.
func (r *Registry) Lookup(key Key) (Definition, bool) {
	return r.lookup(key, r.overlay.Load())
}

// lookup resolves key against the code-owned catalog and one overlay snapshot,
// so callers that need several consistent reads load the overlay once.
func (r *Registry) lookup(key Key, overlay *applicationOverlay) (Definition, bool) {
	definition, ok := r.definitions[key]
	if !ok && overlay != nil {
		definition, ok = overlay.definitions[key]
	}
	if ok {
		definition.Scopes = slices.Clone(definition.Scopes)
	}
	return definition, ok
}

// Definitions returns every definition, code-owned and application, sorted by
// key, from one consistent snapshot.
func (r *Registry) Definitions() []Definition {
	overlay := r.overlay.Load()
	keys := slices.Clone(r.keys)
	if overlay != nil {
		keys = append(keys, overlay.keys...)
		slices.Sort(keys)
	}
	out := make([]Definition, 0, len(keys))
	for _, key := range keys {
		definition, _ := r.lookup(key, overlay)
		out = append(out, definition)
	}
	return out
}

// resolve validates a check against the catalog: the key must be registered
// and the scope well formed and supported by that definition.
func (r *Registry) resolve(check Check) (Definition, error) {
	definition, ok := r.Lookup(check.Permission)
	if !ok {
		return Definition{}, fmt.Errorf("%w: %q", ErrUnknownPermission, check.Permission)
	}
	if err := check.Scope.Validate(); err != nil {
		return Definition{}, err
	}
	if err := requireScopeSupport(definition, check.Scope.Kind); err != nil {
		return Definition{}, err
	}
	return definition, nil
}

// requireRulesSupportScope keeps a project role from becoming platform-wide:
// every rule's permission must be declared for the binding's scope kind.
// Two cases are inert and tolerated: an application rule whose key is no
// longer registered, and a rule in carried (already stored, unchanged) whose
// application key no longer supports the scope. A registered application key
// is otherwise checked like a code-owned one.
func (r *Registry) requireRulesSupportScope(rules []RoleRule, kind ScopeKind, carried []RoleRule) error {
	for _, rule := range rules {
		definition, ok := r.Lookup(rule.Permission)
		if !ok {
			if IsApplicationKey(rule.Permission) {
				continue
			}
			return fmt.Errorf("%w: %q", ErrUnknownPermission, rule.Permission)
		}
		if err := requireScopeSupport(definition, kind); err != nil {
			if IsApplicationKey(rule.Permission) && slices.Contains(carried, rule) {
				continue
			}
			return err
		}
	}
	return nil
}

// requireScopeSupport is shared by individual checks and role binding rules.
func requireScopeSupport(definition Definition, kind ScopeKind) error {
	if !definition.SupportsScope(kind) {
		return fmt.Errorf("%w: %s does not apply to %s scope", ErrInvalidScope, definition.Key, kind)
	}
	return nil
}
