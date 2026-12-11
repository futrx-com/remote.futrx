package audit

import (
	"net"
	"net/http"
	"strings"
)

const maxUserAgentBytes = 512

// RequestCaller reads the network half of an audit caller — client IP
// and user agent — off an inbound request. The actor half is filled in by
// whatever resolved the session.
func RequestCaller(r *http.Request) Caller {
	if r == nil {
		return Caller{}
	}
	return Caller{
		IP:        clientIP(r),
		UserAgent: truncateUserAgent(r.Header.Get("User-Agent")),
	}
}

// WithRequestCaller returns r carrying caller in its context, unless an outer
// layer already resolved one. Handlers and sockets use it so an action taken
// deep in the service layer still names the person who asked for it.
func WithRequestCaller(r *http.Request, caller Caller) *http.Request {
	ctx := EnsureCaller(r.Context(), caller)
	if ctx == r.Context() {
		return r
	}
	return r.WithContext(ctx)
}

// clientIP prefers the left-most X-Forwarded-For entry: only Caddy on loopback
// can reach this backend, so that header is trustworthy here.
func clientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		if first := strings.TrimSpace(strings.Split(forwarded, ",")[0]); first != "" {
			return first
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

// truncateUserAgent trims value and cuts it to maxUserAgentBytes.
func truncateUserAgent(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= maxUserAgentBytes {
		return value
	}
	return value[:maxUserAgentBytes]
}
