package user

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// User is one registered email. AddedAt is unix millis; AddedBy is the
// email of the admin who added them (empty for the bootstrap admin). Name is
// what the user chose to be shown as, or empty.
type User struct {
	Email   string `json:"email"`
	Name    string `json:"name,omitempty"`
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
	case RoleAdmin:
		return RoleAdmin
	case "", RoleMember:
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

// NormalizeName trims a display name and joins its words with single spaces,
// so it stays on one line. It returns ErrInvalidName for a name that is too
// long or holds characters that do not print. An empty name is allowed: it
// means the user is shown by email.
func NormalizeName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > MaxNameLength {
		return "", ErrInvalidName
	}
	for _, r := range name {
		// Cf holds invisible characters, such as the marks that reverse text.
		// The joiners are needed to write some scripts and emoji.
		if !unicode.IsPrint(r) && r != '\u200c' && r != '\u200d' {
			return "", ErrInvalidName
		}
	}
	return name, nil
}

// Valid reports whether r is a role a user may hold.
func (r Role) Valid() bool {
	return r == RoleAdmin || r == ""
}
