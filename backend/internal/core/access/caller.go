// Package access is what features share to decide who may do what.
//
// Caller is who is calling, as the auth middleware recorded it. The rest is
// the permission mechanism: the Actor a check is made for, carried in a
// context; the code-owned Registry of permission Definitions; the Evaluator,
// which answers a Check against the persisted policy; and the Service, which
// also applies audited changes to roles, assignments, and role bindings under
// the delegation rules. The vocabulary and persisted records live in the
// policy subpackage, and the pure allow/deny decision in evaluator.
//
// It holds no feature's rules: each service declares its own permissions and
// decides what its callers may do.
package access

// Caller is the signed-in user a request comes from. The auth middleware
// records it once it has verified the session and that the user is
// registered; it is never read from anything the client sent. A handler
// passes it to its service unchanged, and the service decides.
type Caller struct {
	// Email is lower-cased and trimmed.
	Email string
	// Sub is the session subject, or empty when the sign-in has none.
	Sub     string
	IsAdmin bool
}
