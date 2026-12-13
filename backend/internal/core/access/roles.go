package access

import "strings"

const (
	maxRoleNameLength        = 80
	maxRoleDescriptionLength = 500
)

// RoleInput is the editable content of a custom role.
type RoleInput struct {
	Name        string
	Description string
	Rules       []RoleRule
}

// DeleteRoleOptions controls deletion of a role that still has bindings.
type DeleteRoleOptions struct {
	// Unbind atomically removes every binding along with the role. Without
	// it, deleting a bound role fails with ErrRoleInUse.
	Unbind bool
}

// describeRole is the audit detail for a role: its name followed by each
// rule's effect and permission.
func describeRole(role Role) string {
	parts := make([]string, 0, len(role.Rules))
	for _, rule := range role.Rules {
		parts = append(parts, string(rule.Effect)+" "+string(rule.Permission))
	}
	return role.Name + ": " + strings.Join(parts, ", ")
}
