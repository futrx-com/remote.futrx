// Package transport is the HTTP plumbing the features and the server share:
// who is calling, reading a JSON request body, and writing JSON responses;
// the HTTP server, the WebSocket upgrader, and the static frontend; the
// hostnames of application origins; and safe sign-in redirects. It holds no
// feature's rules.
package transport

import (
	"context"
	"net/http"

	"github.com/futrx-com/remote.futrx.com/internal/core/access"
)

// callerKey is the context key the caller is stored under.
type callerKey struct{}

// WithCaller returns ctx carrying caller. Only code that has authenticated
// the request itself, such as the auth middleware, may call it.
func WithCaller(ctx context.Context, caller access.Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, caller)
}

// CallerFrom returns the caller attached to ctx, or false when the request
// was not authenticated.
func CallerFrom(ctx context.Context) (access.Caller, bool) {
	caller, ok := ctx.Value(callerKey{}).(access.Caller)
	return caller, ok
}

// RequireCaller returns who sent r, or answers 401 "authentication required"
// and reports false when the request is not signed in. Handlers pass the
// caller to their service, which decides what it may do.
func RequireCaller(w http.ResponseWriter, r *http.Request) (access.Caller, bool) {
	caller, ok := CallerFrom(r.Context())
	if !ok || caller.Email == "" {
		SendErr(w, http.StatusUnauthorized, "authentication required")
		return access.Caller{}, false
	}
	return caller, true
}
