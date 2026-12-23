package middleware

import (
	"net/http"
	"net/url"
	"strings"

	coretransport "github.com/futrx-com/remote.futrx.com/internal/core/transport"
)

// BrowserProtection separates browser origins even when sibling subdomains
// share a SameSite cookie. It also covers GET APIs and WebSocket handshakes;
// protecting only unsafe HTTP verbs would leave those entry points exposed.
type BrowserProtection struct {
	scheme string
	host   string
}

// NewBrowserProtection returns browser protection for the platform at
// baseURL.
func NewBrowserProtection(baseURL string) *BrowserProtection {
	base, _ := url.Parse(baseURL)
	if base == nil {
		base = &url.URL{}
	}
	return &BrowserProtection{scheme: base.Scheme, host: base.Host}
}

// Wrap refuses a cross-origin request with 403 and sets the isolation
// headers; on the platform's own host it also forbids framing and openers.
func (p *BrowserProtection) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		w.Header().Add("Vary", "Sec-Fetch-Site")
		if !p.allowed(r) {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, "cross-origin request forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Origin-Agent-Cluster", "?1")
		if strings.EqualFold(r.Host, p.host) {
			// Prevent an application from embedding the platform as a same-site
			// clickjacking target or retaining a privileged opener window.
			w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		}
		next.ServeHTTP(w, r)
	})
}

// allowed reports whether r may pass: its Origin, when it sends one, is the
// request's own host on the platform scheme, and its Fetch Metadata marks it
// same-origin or is absent, as from a non-browser client. A cross-site
// browser request passes only as a top-level GET navigation: to an
// application host, /auth/verify, the workspace shell, Google sign-in, or an
// application launch under /apps/.
func (p *BrowserProtection) allowed(r *http.Request) bool {
	// Apple returns the authorization code in a cross-site form POST.
	// The callback independently verifies its state cookie and token nonce.
	if p.scheme == "https" && strings.EqualFold(r.Host, p.host) &&
		r.Method == http.MethodPost && r.URL.Path == "/auth/apple/callback" &&
		r.Header.Get("Sec-Fetch-Mode") == "navigate" && r.Header.Get("Sec-Fetch-Dest") == "document" {
		origins := r.Header.Values("Origin")
		return len(origins) == 1 && (origins[0] == "https://appleid.apple.com" || origins[0] == "null")
	}
	if origins := r.Header.Values("Origin"); len(origins) != 0 {
		if len(origins) != 1 {
			return false
		}
		origin, err := url.Parse(origins[0])
		if err != nil || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" ||
			origin.Path != "" || !strings.EqualFold(origin.Host, r.Host) {
			return false
		}
		scheme := p.scheme
		if scheme == "" {
			scheme = "http"
			if r.TLS != nil {
				scheme = "https"
			}
		}
		if origin.Scheme != scheme {
			return false
		}
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "none", "same-origin":
		// Non-browser clients need not supply Origin or Fetch Metadata.
		return true
	default:
		// Browser links/login redirects can navigate to the platform shell or
		// an app. Cross-origin fetches, forms, embeds and socket upgrades cannot
		// reach platform APIs. OAuth callbacks still verify their state cookie.
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return false
		}
		if r.Header.Get("Upgrade") != "" || r.Header.Get("Sec-Fetch-Mode") != "navigate" {
			return false
		}
		if coretransport.IsApplicationHost(r.Host, p.host) {
			return true
		}
		// Caddy's forward_auth request inherits the original navigation's
		// metadata.
		if r.URL.Path == "/auth/verify" {
			return true
		}
		if r.Header.Get("Sec-Fetch-Dest") != "document" {
			return false
		}
		return coretransport.IsWorkspaceShellRoute(r.URL.Path) || r.URL.Path == "/auth/google/login" ||
			r.URL.Path == "/auth/google/callback" || r.URL.Path == "/auth/apple/login" || strings.HasPrefix(r.URL.Path, "/apps/")
	}
}
