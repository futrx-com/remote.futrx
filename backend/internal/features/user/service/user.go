package service

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/user"
)

// User is one registered email. AddedAt is unix millis; AddedBy is the
// email of the admin who added them (empty for the bootstrap admin).
type User struct {
	Email   string `json:"email"`
	Role    Role   `json:"role"`
	AddedAt int64  `json:"addedAt"`
	AddedBy string `json:"addedBy,omitempty"`
}

// Role is a user's base role: user.RoleAdmin, or empty for a user whose
// access comes from custom permission roles.
type Role string

// NormalizeRole maps input to a Role. Unknown values are returned as-is so
// Role.Valid rejects them; the legacy "member" value maps to the zero Role.
func NormalizeRole(r string) Role {
	s := strings.ToLower(strings.TrimSpace(r))
	switch s {
	case user.RoleAdmin:
		return user.RoleAdmin
	case "", user.RoleMember:
		return ""
	default:
		return Role(s)
	}
}

// NormalizeEmail lowercases + trims. Used everywhere to compare emails
// case-insensitively; OAuth gives us lowercase but humans typing into the
// admin UI may not.
func NormalizeEmail(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// Valid reports whether r is a role a user may hold.
func (r Role) Valid() bool {
	return r == user.RoleAdmin || r == ""
}
