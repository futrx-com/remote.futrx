package access

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Service is the permission application service: it evaluates checks for
// owning services and applies audited policy mutations under the delegation
// rules. It holds no policy itself; the Repository does.
type Service struct {
	registry  *Registry
	repo      Repository
	identity  IdentityDirectory
	evaluator *Evaluator
	now       func() time.Time
	newID     func() (string, error)
	seedAdmin bool

	seedMember  bool
	memberExtra []Key
}

// Option customizes a Service, chiefly for deterministic tests.
type Option func(*Service)

// WithClock replaces the time source recorded in policy and audit records.
func WithClock(now func() time.Time) Option {
	return func(service *Service) { service.now = now }
}

// WithBuiltinAdminRole offers the built-in admin role once at startup.
func WithBuiltinAdminRole() Option {
	return func(service *Service) { service.seedAdmin = true }
}

// WithIDGenerator replaces the record ID source.
func WithIDGenerator(newID func() (string, error)) Option {
	return func(service *Service) { service.newID = newID }
}

// OpenService opens the permission policy file in dataDir and returns the
// service over it, validated as NewService does. The wiring calls it; tests
// may use NewService.
func OpenService(
	ctx context.Context,
	dataDir string,
	registry *Registry,
	identity IdentityDirectory,
	members ProjectMembership,
	options ...Option,
) (*Service, error) {
	repo, err := NewFileStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("init permissions store: %w", err)
	}
	return NewService(ctx, registry, repo, identity, members, options...)
}

// NewService validates the stored policy against the registry and returns the
// service. Stored policy that names an unregistered permission fails startup
// with an actionable error instead of being silently discarded.
func NewService(
	ctx context.Context,
	registry *Registry,
	repo Repository,
	identity IdentityDirectory,
	members ProjectMembership,
	options ...Option,
) (*Service, error) {
	if registry == nil {
		return nil, errors.New("permission registry is required")
	}
	if repo == nil {
		return nil, errors.New("permission repository is required")
	}
	if identity == nil {
		return nil, errors.New("permission identity directory is required")
	}
	state, err := repo.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load permission policy: %w", err)
	}
	if err := ValidateAgainst(state, registry); err != nil {
		return nil, err
	}
	service := &Service{
		registry:  registry,
		repo:      repo,
		identity:  identity,
		evaluator: NewEvaluator(registry, repo, identity, members),
		now:       time.Now,
		newID:     randomID,
	}
	for _, option := range options {
		option(service)
	}
	if service.seedAdmin {
		if err := seedAdminRole(ctx, registry, repo, state, service.now); err != nil {
			return nil, err
		}
	}
	if service.seedMember && !state.MemberRoleSeeded {
		if err := seedMemberRole(ctx, registry, repo, service.memberExtra, service.now); err != nil {
			return nil, err
		}
	}
	return service, nil
}

// randomID returns a new record ID: 16 random bytes, hex encoded.
func randomID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

// ReplaceApplicationDefinitions replaces the application-declared permission
// definitions (keys under "app.") with defs; nil or empty clears them. It
// takes no actor because it is not an operator action: only the composition
// root and the owning applications service call it, and it can never touch
// code-owned definitions. On error nothing changes. See
// Registry.ReplaceApplicationDefinitions.
func (s *Service) ReplaceApplicationDefinitions(defs []Definition) error {
	return s.registry.ReplaceApplicationDefinitions(defs)
}

// Evaluate, Can, and Require expose the evaluator so the composition root can
// hand owning services a narrow authorizer.
func (s *Service) Evaluate(ctx context.Context, check Check) (Decision, error) {
	return s.evaluator.Evaluate(ctx, check)
}

// Can reports whether the actor carried by ctx may satisfy check.
func (s *Service) Can(ctx context.Context, check Check) (bool, error) {
	return s.evaluator.Can(ctx, check)
}

// Require returns nil when the check passes for the actor carried by ctx and
// ErrDenied when it does not.
func (s *Service) Require(ctx context.Context, check Check) error {
	return s.evaluator.Require(ctx, check)
}

// mutate runs change inside Repository.Mutate. Authorization performed by
// change therefore sees exactly the state it is about to modify.
func (s *Service) mutate(ctx context.Context, change func(*mutation) error) error {
	actor, ok := ActorFromContext(ctx)
	if !ok {
		return ErrActorRequired
	}
	return s.repo.Mutate(ctx, func(state State) (State, []AuditEvent, error) {
		m := &mutation{
			registry: s.registry, identity: s.identity, evaluator: s.evaluator,
			now: s.now, newID: s.newID,
			ctx: ctx, actor: actor, state: state,
		}
		if err := change(m); err != nil {
			return State{}, nil, err
		}
		return m.state, m.events, nil
	})
}

// requireRead admits actors who hold either management permission. Policy is
// sensitive, so listing it is not open to every registered user.
func (s *Service) requireRead(ctx context.Context) (State, error) {
	actor, ok := ActorFromContext(ctx)
	if !ok {
		return State{}, ErrActorRequired
	}
	state, err := s.repo.Load(ctx)
	if err != nil {
		return State{}, err
	}
	for _, key := range []Key{PermissionAssignmentsManage, PermissionRolesManage} {
		decision, err := s.evaluator.evaluate(ctx, state, actor, true, Check{Permission: key, Scope: PlatformScope()})
		if err != nil {
			return State{}, err
		}
		if decision.Allowed {
			return state, nil
		}
	}
	return State{}, ErrDenied
}

// Assignments lists every direct assignment.
func (s *Service) Assignments(ctx context.Context) ([]Assignment, error) {
	state, err := s.requireRead(ctx)
	return state.Assignments, err
}

// Roles lists every custom role.
func (s *Service) Roles(ctx context.Context) ([]Role, error) {
	state, err := s.requireRead(ctx)
	return state.Roles, err
}

// Bindings lists every role binding.
func (s *Service) Bindings(ctx context.Context) ([]RoleBinding, error) {
	state, err := s.requireRead(ctx)
	return state.Bindings, err
}

// Definitions lists every registered permission. The registry is code-owned,
// so this is read-only; it is gated like the other policy reads.
func (s *Service) Definitions(ctx context.Context) ([]Definition, error) {
	if _, err := s.requireRead(ctx); err != nil {
		return nil, err
	}
	return s.registry.Definitions(), nil
}

// Policy returns one authorized snapshot so the UI cannot combine records from
// different revisions. Definitions are code-owned and returned as copies.
func (s *Service) Policy(ctx context.Context) (State, []Definition, error) {
	state, err := s.requireRead(ctx)
	if err != nil {
		return State{}, nil, err
	}
	return state, s.registry.Definitions(), nil
}

// Effective returns only the current actor's decisions at an exact scope.
// It never exposes policy records or another user's decisions.
func (s *Service) Effective(ctx context.Context, scope Scope) (map[Key]bool, error) {
	actor, ok := ActorFromContext(ctx)
	if !ok {
		return nil, ErrActorRequired
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	state, err := s.repo.Load(ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[Key]bool)
	for _, definition := range s.registry.Definitions() {
		if !definition.SupportsScope(scope.Kind) {
			continue
		}
		decision, err := s.evaluator.evaluate(ctx, state, actor, true, Check{Permission: definition.Key, Scope: scope})
		if err != nil {
			if skipStaleApplicationKey(definition.Key, err) {
				// The overlay changed after the definitions were listed.
				continue
			}
			return nil, err
		}
		result[definition.Key] = decision.Allowed
	}
	return result, nil
}

// skipStaleApplicationKey reports whether err only means that an application
// permission left the overlay (or lost the scope) while it was being listed.
func skipStaleApplicationKey(key Key, err error) bool {
	return IsApplicationKey(key) && (errors.Is(err, ErrUnknownPermission) || errors.Is(err, ErrInvalidScope))
}

// SetAssignment creates or replaces the direct assignment for the input's
// (user, permission, scope). Re-applying the same effect is a no-op.
func (s *Service) SetAssignment(ctx context.Context, in AssignmentInput) (Assignment, error) {
	email := NormalizeEmail(in.UserEmail)
	if email == "" {
		return Assignment{}, fmt.Errorf("%w: user is required", ErrUserNotRegistered)
	}
	if !in.Effect.Valid() {
		return Assignment{}, fmt.Errorf("%w: %q", ErrInvalidEffect, in.Effect)
	}
	if _, err := s.registry.resolve(Check{Permission: in.Permission, Scope: in.Scope}); err != nil {
		return Assignment{}, err
	}

	var result Assignment
	err := s.mutate(ctx, func(m *mutation) error {
		by, err := m.requireManagement(PermissionAssignmentsManage)
		if err != nil {
			return err
		}
		if err := m.requireDelegable(by, in.Permission, in.Scope); err != nil {
			return err
		}
		if err := m.requireRegistered(email); err != nil {
			return err
		}

		for i, existing := range m.state.Assignments {
			if existing.UserEmail != email || existing.Permission != in.Permission || existing.Scope != in.Scope {
				continue
			}
			result = existing
			if existing.Effect == in.Effect {
				return nil
			}
			m.state.Assignments[i].Effect = in.Effect
			result = m.state.Assignments[i]
			m.record(AuditEvent{
				Operation: AuditAssignmentSet, TargetUser: email, Permission: in.Permission,
				Scope: in.Scope, OldEffect: existing.Effect, NewEffect: in.Effect,
			})
			return nil
		}

		id, err := m.newID()
		if err != nil {
			return err
		}
		result = Assignment{
			ID: id, UserEmail: email, Permission: in.Permission, Effect: in.Effect, Scope: in.Scope,
			CreatedBy: m.actor.Name(), CreatedAt: m.now().UnixMilli(),
		}
		m.state.Assignments = append(m.state.Assignments, result)
		m.record(AuditEvent{
			Operation: AuditAssignmentSet, TargetUser: email, Permission: in.Permission,
			Scope: in.Scope, NewEffect: in.Effect,
		})
		return nil
	})
	if err != nil {
		return Assignment{}, err
	}
	return result, nil
}

// RemoveAssignment deletes a direct assignment. Removing one that does not
// exist is a no-op, but the caller is still authorized first.
func (s *Service) RemoveAssignment(ctx context.Context, target AssignmentTarget) error {
	email := NormalizeEmail(target.UserEmail)
	if _, err := s.registry.resolve(Check{Permission: target.Permission, Scope: target.Scope}); err != nil {
		// A stale application assignment must stay removable.
		if !IsApplicationKey(target.Permission) || !errors.Is(err, ErrUnknownPermission) && !errors.Is(err, ErrInvalidScope) {
			return err
		}
		if err := target.Scope.Validate(); err != nil {
			return err
		}
	}
	return s.mutate(ctx, func(m *mutation) error {
		by, err := m.requireManagement(PermissionAssignmentsManage)
		if err != nil {
			return err
		}
		if err := m.requireDelegable(by, target.Permission, target.Scope); err != nil {
			return err
		}
		for i, existing := range m.state.Assignments {
			if existing.UserEmail != email || existing.Permission != target.Permission || existing.Scope != target.Scope {
				continue
			}
			m.state.Assignments = append(m.state.Assignments[:i], m.state.Assignments[i+1:]...)
			m.record(AuditEvent{
				Operation: AuditAssignmentRemoved, TargetUser: email, Permission: target.Permission,
				Scope: target.Scope, OldEffect: existing.Effect,
			})
			return nil
		}
		return nil
	})
}

// BindRole attaches a role to a user at a concrete scope. Binding the same
// (user, role, scope) twice is a no-op.
func (s *Service) BindRole(ctx context.Context, in BindingInput) (RoleBinding, error) {
	email := NormalizeEmail(in.UserEmail)
	if email == "" {
		return RoleBinding{}, fmt.Errorf("%w: user is required", ErrUserNotRegistered)
	}
	if err := in.Scope.Validate(); err != nil {
		return RoleBinding{}, err
	}

	var result RoleBinding
	err := s.mutate(ctx, func(m *mutation) error {
		by, err := m.requireManagement(PermissionAssignmentsManage)
		if err != nil {
			return err
		}
		role, ok := m.state.Role(in.RoleID)
		if !ok {
			return ErrRoleNotFound
		}
		if role.ID == MemberRoleID {
			return fmt.Errorf("%w: the member role applies automatically to users without another platform role and cannot be bound", ErrInvalidRole)
		}
		if err := m.registry.requireRulesSupportScope(role.Rules, in.Scope.Kind, nil); err != nil {
			return err
		}
		if err := m.requireDelegableRules(by, role.Rules, in.Scope); err != nil {
			return err
		}
		if err := m.requireRegistered(email); err != nil {
			return err
		}

		for _, existing := range m.state.Bindings {
			if existing.RoleID == in.RoleID && existing.UserEmail == email && existing.Scope == in.Scope {
				result = existing
				return nil
			}
		}
		id, err := m.newID()
		if err != nil {
			return err
		}
		result = RoleBinding{
			ID: id, RoleID: in.RoleID, UserEmail: email, Scope: in.Scope,
			CreatedBy: m.actor.Name(), CreatedAt: m.now().UnixMilli(),
		}
		m.state.Bindings = append(m.state.Bindings, result)
		m.record(AuditEvent{
			Operation: AuditRoleBound, TargetUser: email, RoleID: in.RoleID, Scope: in.Scope, Detail: role.Name,
		})
		return nil
	})
	if err != nil {
		return RoleBinding{}, err
	}
	return result, nil
}

// UnbindRole removes a role binding. Removing a missing binding is a no-op.
func (s *Service) UnbindRole(ctx context.Context, in BindingInput) error {
	email := NormalizeEmail(in.UserEmail)
	if err := in.Scope.Validate(); err != nil {
		return err
	}
	return s.mutate(ctx, func(m *mutation) error {
		by, err := m.requireManagement(PermissionAssignmentsManage)
		if err != nil {
			return err
		}
		role, ok := m.state.Role(in.RoleID)
		if !ok {
			return nil
		}
		if err := m.requireDelegableRules(by, role.Rules, in.Scope); err != nil {
			return err
		}
		for i, existing := range m.state.Bindings {
			if existing.RoleID != in.RoleID || existing.UserEmail != email || existing.Scope != in.Scope {
				continue
			}
			m.state.Bindings = append(m.state.Bindings[:i], m.state.Bindings[i+1:]...)
			m.record(AuditEvent{
				Operation: AuditRoleUnbound, TargetUser: email, RoleID: in.RoleID, Scope: in.Scope, Detail: role.Name,
			})
			return nil
		}
		return nil
	})
}

// RemoveUserPolicy deletes every direct assignment and role binding for a
// removed user, keeping role definitions. It is the trusted cleanup hook for
// user removal, not an operator entry point, so it performs no delegation
// check; the audit events name the system as the actor. It is idempotent.
func (s *Service) RemoveUserPolicy(ctx context.Context, email string) error {
	email = NormalizeEmail(email)
	if email == "" {
		return nil
	}
	return s.mutate(ContextWithSystemActor(ctx), func(m *mutation) error {
		keptAssignments := m.state.Assignments[:0:0]
		for _, existing := range m.state.Assignments {
			if existing.UserEmail != email {
				keptAssignments = append(keptAssignments, existing)
				continue
			}
			m.record(AuditEvent{
				Operation: AuditAssignmentRemoved, TargetUser: email, Permission: existing.Permission,
				Scope: existing.Scope, OldEffect: existing.Effect, Detail: "user removed",
			})
		}
		keptBindings := m.state.Bindings[:0:0]
		for _, existing := range m.state.Bindings {
			if existing.UserEmail != email {
				keptBindings = append(keptBindings, existing)
				continue
			}
			m.record(AuditEvent{
				Operation: AuditRoleUnbound, TargetUser: email, RoleID: existing.RoleID,
				Scope: existing.Scope, Detail: "user removed",
			})
		}
		m.state.Assignments = keptAssignments
		m.state.Bindings = keptBindings
		return nil
	})
}

// validateRole normalizes and validates role content against the registry.
//
// carried holds the rules of the role being updated. An unregistered
// application rule is accepted only when it is carried over unchanged, so
// stale rules stay editable around but cannot be newly added.
func (s *Service) validateRole(state State, selfID string, in RoleInput, carried []RoleRule) (RoleInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if in.Name == "" || len(in.Name) > maxRoleNameLength {
		return RoleInput{}, fmt.Errorf("%w: name must be 1-%d characters", ErrInvalidRole, maxRoleNameLength)
	}
	if len(in.Description) > maxRoleDescriptionLength {
		return RoleInput{}, fmt.Errorf("%w: description exceeds %d characters", ErrInvalidRole, maxRoleDescriptionLength)
	}
	for _, other := range state.Roles {
		if other.ID != selfID && strings.EqualFold(other.Name, in.Name) {
			return RoleInput{}, fmt.Errorf("%w: name %q is already in use", ErrInvalidRole, in.Name)
		}
	}
	if len(in.Rules) == 0 {
		return RoleInput{}, fmt.Errorf("%w: at least one rule is required", ErrInvalidRole)
	}
	seen := make(map[Key]struct{}, len(in.Rules))
	for _, rule := range in.Rules {
		if _, ok := s.registry.Lookup(rule.Permission); !ok &&
			!(IsApplicationKey(rule.Permission) && slices.Contains(carried, rule)) {
			return RoleInput{}, fmt.Errorf("%w: %q", ErrUnknownPermission, rule.Permission)
		}
		if !rule.Effect.Valid() {
			return RoleInput{}, fmt.Errorf("%w: %q", ErrInvalidEffect, rule.Effect)
		}
		if _, dup := seen[rule.Permission]; dup {
			return RoleInput{}, fmt.Errorf("%w: %s appears more than once", ErrInvalidRole, rule.Permission)
		}
		seen[rule.Permission] = struct{}{}
	}
	in.Rules = append([]RoleRule(nil), in.Rules...)
	return in, nil
}

// CreateRole adds a custom role.
func (s *Service) CreateRole(ctx context.Context, in RoleInput) (Role, error) {
	var result Role
	err := s.mutate(ctx, func(m *mutation) error {
		by, err := m.requireManagement(PermissionRolesManage)
		if err != nil {
			return err
		}
		valid, err := s.validateRole(m.state, "", in, nil)
		if err != nil {
			return err
		}
		if err := m.requireRoleContentHeld(by, valid.Rules); err != nil {
			return err
		}
		if err := requireApplicationRulesRoot(by, valid.Rules, nil); err != nil {
			return err
		}
		id, err := m.newID()
		if err != nil {
			return err
		}
		now := m.now().UnixMilli()
		result = Role{
			ID: id, Name: valid.Name, Description: valid.Description, Rules: valid.Rules,
			CreatedBy: m.actor.Name(), CreatedAt: now, UpdatedAt: now,
		}
		m.state.Roles = append(m.state.Roles, result)
		m.record(AuditEvent{Operation: AuditRoleCreated, RoleID: id, Detail: describeRole(result)})
		return nil
	})
	if err != nil {
		return Role{}, err
	}
	return result, nil
}

// UpdateRole replaces a role's content. Bindings follow the role, so a change
// reaches every bound user without rewriting them. Because it can therefore
// widen what others hold, a non-administrator must be able to delegate every
// old and new rule at each existing binding's scope.
func (s *Service) UpdateRole(ctx context.Context, id string, in RoleInput) (Role, error) {
	var result Role
	err := s.mutate(ctx, func(m *mutation) error {
		by, err := m.requireManagement(PermissionRolesManage)
		if err != nil {
			return err
		}
		index := -1
		for i, role := range m.state.Roles {
			if role.ID == id {
				index = i
			}
		}
		if index < 0 {
			return ErrRoleNotFound
		}
		existing := m.state.Roles[index]
		valid, err := s.validateRole(m.state, id, in, existing.Rules)
		if err != nil {
			return err
		}
		if err := m.requireRoleContentHeld(by, valid.Rules); err != nil {
			return err
		}
		if err := requireApplicationRulesRoot(by, valid.Rules, existing.Rules); err != nil {
			return err
		}
		for _, binding := range m.state.Bindings {
			if binding.RoleID != id {
				continue
			}
			if err := m.registry.requireRulesSupportScope(valid.Rules, binding.Scope.Kind, existing.Rules); err != nil {
				return err
			}
			if err := m.requireDelegableRules(by, existing.Rules, binding.Scope); err != nil {
				return err
			}
			if err := m.requireDelegableRules(by, valid.Rules, binding.Scope); err != nil {
				return err
			}
		}
		updated := existing
		updated.Name, updated.Description, updated.Rules = valid.Name, valid.Description, valid.Rules
		updated.UpdatedAt = m.now().UnixMilli()
		m.state.Roles[index] = updated
		m.record(AuditEvent{Operation: AuditRoleUpdated, RoleID: id, Detail: describeRole(updated)})
		result = updated
		return nil
	})
	if err != nil {
		return Role{}, err
	}
	return result, nil
}

// DeleteRole removes a custom role. Deleting a missing role is a no-op.
func (s *Service) DeleteRole(ctx context.Context, id string, options DeleteRoleOptions) error {
	return s.mutate(ctx, func(m *mutation) error {
		by, err := m.requireManagement(PermissionRolesManage)
		if err != nil {
			return err
		}
		role, ok := m.state.Role(id)
		if !ok {
			return nil
		}

		var bound []RoleBinding
		kept := m.state.Bindings[:0:0]
		for _, binding := range m.state.Bindings {
			if binding.RoleID == id {
				bound = append(bound, binding)
			} else {
				kept = append(kept, binding)
			}
		}
		if len(bound) > 0 {
			if !options.Unbind {
				return ErrRoleInUse
			}
			// Unbinding is assignment management, and it takes back what the
			// role granted, so it follows the binding rules.
			if _, err := m.requireManagement(PermissionAssignmentsManage); err != nil {
				return err
			}
			for _, binding := range bound {
				if err := m.requireDelegableRules(by, role.Rules, binding.Scope); err != nil {
					return err
				}
				m.record(AuditEvent{
					Operation: AuditRoleUnbound, TargetUser: binding.UserEmail, RoleID: id,
					Scope: binding.Scope, Detail: role.Name,
				})
			}
			m.state.Bindings = kept
		}

		roles := m.state.Roles[:0:0]
		for _, other := range m.state.Roles {
			if other.ID != id {
				roles = append(roles, other)
			}
		}
		m.state.Roles = roles
		m.record(AuditEvent{Operation: AuditRoleDeleted, RoleID: id, Detail: role.Name})
		return nil
	})
}
