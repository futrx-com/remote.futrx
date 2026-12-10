// Package transport is the HTTP plumbing every feature's transport layer
// shares: who is calling, reading a JSON request body, and writing JSON
// responses. It holds no feature's rules.
package transport

import "context"

// Caller is the signed-in user a request comes from. The auth middleware
// attaches it once it has verified the session and that the user is
// registered; it is never read from anything the client sent.
type Caller struct {
	// Email is lower-cased and trimmed.
	Email string
	// Sub is the session subject, or empty when the sign-in has none.
	Sub     string
	IsAdmin bool
}

// callerKey is the context key the Caller is stored under.
type callerKey struct{}

// WithCaller returns ctx carrying caller. Only code that has authenticated
// the request itself, such as the auth middleware, may call it.
func WithCaller(ctx context.Context, caller Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, caller)
}

// CallerFrom returns the caller attached to ctx, or false when the request
// was not authenticated.
func CallerFrom(ctx context.Context) (Caller, bool) {
	caller, ok := ctx.Value(callerKey{}).(Caller)
	return caller, ok
}
