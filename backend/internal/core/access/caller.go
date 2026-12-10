// Package access is what features share to decide who may do what: who is
// calling. It holds no feature's rules; each service decides what its
// callers may do.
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
