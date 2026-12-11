package policy

import (
	"fmt"
	"slices"
	"strings"
)

// Assignment is one direct allow or deny of a permission to a user at a scope.
type Assignment struct {
	ID         string `json:"id"`
	UserEmail  string `json:"userEmail"`
	Permission Key    `json:"permission"`
	Effect     Effect `json:"effect"`
	Scope      Scope  `json:"scope"`
	CreatedBy  string `json:"createdBy"`
	CreatedAt  int64  `json:"createdAt"`
}

// RoleRule is one permission a role contributes when bound. The binding, not
// the rule, supplies the concrete scope.
type RoleRule struct {
	Permission Key    `json:"permission"`
	Effect     Effect `json:"effect"`
}

// Role is a reusable bundle of rules. It is independent of the user
// directory's fixed admin/member roles.
type Role struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Rules       []RoleRule `json:"rules"`
	CreatedBy   string     `json:"createdBy"`
	CreatedAt   int64      `json:"createdAt"`
	UpdatedAt   int64      `json:"updatedAt"`
}

// RoleBinding attaches a role to a user at a concrete scope.
type RoleBinding struct {
	ID        string `json:"id"`
	RoleID    string `json:"roleId"`
	UserEmail string `json:"userEmail"`
	Scope     Scope  `json:"scope"`
	CreatedBy string `json:"createdBy"`
	CreatedAt int64  `json:"createdAt"`
}

// State is the complete persisted policy. The zero value is an empty policy,
// which is exactly the state of an installation that has never assigned
// anything.
type State struct {
	Assignments []Assignment
	Roles       []Role
	Bindings    []RoleBinding
	// AdminRoleSeeded records that the built-in admin role was offered once, so
	// deleting it is permanent and a restart does not recreate it.
	AdminRoleSeeded bool
	// MemberRoleSeeded is the same one-time record for the built-in member role.
	MemberRoleSeeded bool
}

// MemberRoleID is the stable ID of the built-in member role. It is never
// bound: it applies to every registered non-administrator who holds no other
// platform role, at whichever scope a check names.
const MemberRoleID = "member"

// DefaultRole returns the member role when it applies to email: the role
// exists and the user holds no other role at platform scope.
func (s State) DefaultRole(email string) (Role, bool) {
	for _, b := range s.Bindings {
		if b.UserEmail == email && b.Scope.Kind == ScopePlatform && b.RoleID != MemberRoleID {
			return Role{}, false
		}
	}
	return s.Role(MemberRoleID)
}

// NormalizeEmail is the one canonical form of a user reference.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Clone returns a deep copy, so callers can edit a snapshot freely.
func (s State) Clone() State {
	out := State{
		Assignments: slices.Clone(s.Assignments),
		Roles:       make([]Role, len(s.Roles)),
		Bindings:    slices.Clone(s.Bindings),

		AdminRoleSeeded:  s.AdminRoleSeeded,
		MemberRoleSeeded: s.MemberRoleSeeded,
	}
	for i, role := range s.Roles {
		role.Rules = slices.Clone(role.Rules)
		out.Roles[i] = role
	}
	return out
}

// Role returns the role with id, and whether the state holds one.
func (s State) Role(id string) (Role, bool) {
	for _, role := range s.Roles {
		if role.ID == id {
			return role, true
		}
	}
	return Role{}, false
}

// ValidateStructure checks everything that does not need the registry:
// unique record IDs, well-formed scopes, effects, and emails, no duplicated
// natural keys, and no binding that references a missing role.
func (s State) ValidateStructure() error {
	ids := make(map[string]string)
	claim := func(kind, id string) error {
		if id == "" {
			return fmt.Errorf("%w: %s has an empty id", ErrInvalidState, kind)
		}
		if previous, dup := ids[id]; dup {
			return fmt.Errorf("%w: id %q is used by both a %s and a %s", ErrInvalidState, id, previous, kind)
		}
		ids[id] = kind
		return nil
	}

	assigned := make(map[string]struct{})
	for _, a := range s.Assignments {
		if err := claim("assignment", a.ID); err != nil {
			return err
		}
		if a.UserEmail == "" || a.UserEmail != NormalizeEmail(a.UserEmail) {
			return fmt.Errorf("%w: assignment %s has a malformed user", ErrInvalidState, a.ID)
		}
		if !a.Effect.Valid() {
			return fmt.Errorf("%w: assignment %s has effect %q", ErrInvalidState, a.ID, a.Effect)
		}
		if err := a.Scope.Validate(); err != nil {
			return fmt.Errorf("%w: assignment %s: %w", ErrInvalidState, a.ID, err)
		}
		natural := strings.Join([]string{a.UserEmail, string(a.Permission), a.Scope.String()}, "\x00")
		if _, dup := assigned[natural]; dup {
			return fmt.Errorf("%w: assignment %s duplicates another for %s", ErrInvalidState, a.ID, a.UserEmail)
		}
		assigned[natural] = struct{}{}
	}

	for _, role := range s.Roles {
		if err := claim("role", role.ID); err != nil {
			return err
		}
		if strings.TrimSpace(role.Name) == "" {
			return fmt.Errorf("%w: role %s has no name", ErrInvalidState, role.ID)
		}
		for _, rule := range role.Rules {
			if !rule.Effect.Valid() {
				return fmt.Errorf("%w: role %s has effect %q", ErrInvalidState, role.ID, rule.Effect)
			}
		}
	}

	bound := make(map[string]struct{})
	for _, b := range s.Bindings {
		if err := claim("binding", b.ID); err != nil {
			return err
		}
		if b.UserEmail == "" || b.UserEmail != NormalizeEmail(b.UserEmail) {
			return fmt.Errorf("%w: binding %s has a malformed user", ErrInvalidState, b.ID)
		}
		if err := b.Scope.Validate(); err != nil {
			return fmt.Errorf("%w: binding %s: %w", ErrInvalidState, b.ID, err)
		}
		if _, ok := s.Role(b.RoleID); !ok {
			return fmt.Errorf("%w: binding %s references unknown role %q; restore the role or remove the binding from permissions.json",
				ErrInvalidState, b.ID, b.RoleID)
		}
		natural := strings.Join([]string{b.UserEmail, b.RoleID, b.Scope.String()}, "\x00")
		if _, dup := bound[natural]; dup {
			return fmt.Errorf("%w: binding %s duplicates another for %s", ErrInvalidState, b.ID, b.UserEmail)
		}
		bound[natural] = struct{}{}
	}
	return nil
}
