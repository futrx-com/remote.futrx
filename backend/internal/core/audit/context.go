package audit

import (
	"context"
	"strings"
)

// Caller is the request-scoped identity the audit log stamps onto every entry
// recorded while handling that request. Transport puts it in the context so
// service code can record an action without taking an *http.Request.
type Caller struct {
	Actor     Actor
	IP        string
	UserAgent string
}

// callerContextKey is the context key WithCaller stores the Caller under.
type callerContextKey struct{}

// projectContextKey is the context key WithProject stores the project ID
// under.
type projectContextKey struct{}

// WithCaller always replaces any caller already on ctx.
func WithCaller(ctx context.Context, caller Caller) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	caller.Actor.Email = NormalizeActorEmail(caller.Actor.Email)
	return context.WithValue(ctx, callerContextKey{}, caller)
}

// EnsureCaller attaches caller only when ctx does not already carry one. The
// authentication middleware runs first and resolves the richest identity it
// can; inner layers use this so a coarser guess never overwrites it.
func EnsureCaller(ctx context.Context, caller Caller) context.Context {
	if _, ok := CallerFrom(ctx); ok {
		return ctx
	}
	return WithCaller(ctx, caller)
}

// CallerFrom returns the caller stashed by the transport layer, if any.
func CallerFrom(ctx context.Context) (Caller, bool) {
	if ctx == nil {
		return Caller{}, false
	}
	caller, ok := ctx.Value(callerContextKey{}).(Caller)
	return caller, ok
}

// truncate trims surrounding whitespace from value and cuts the result to at
// most max bytes.
func truncate(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) <= max {
		return value
	}
	return value[:max]
}

// WithProject returns a copy of ctx carrying the project ID id. Record falls
// back to it when an entry names no project itself.
func WithProject(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, projectContextKey{}, id)
}

// ProjectFrom returns the project ID WithProject attached to ctx, or "" when
// there is none.
func ProjectFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(projectContextKey{}).(string)
	return id
}
