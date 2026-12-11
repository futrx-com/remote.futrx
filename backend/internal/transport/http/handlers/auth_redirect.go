package httphandlers

import (
	"net/http"
	"net/url"

	httptransport "github.com/futrx-com/remote.futrx.com/internal/transport/http"
)

// returnToCookieName is the short-lived cookie carrying the post-login redirect
// target through the OAuth round-trip.
const returnToCookieName = "return_to"

func baseHost(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func reconstructOriginalURL(r *http.Request) string {
	host := r.Header.Get("X-Forwarded-Host")
	uri := r.Header.Get("X-Forwarded-Uri")
	if host == "" || uri == "" {
		return ""
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if proto == "" {
		proto = "https"
	}
	return proto + "://" + host + uri
}

// isSafeReturnTo permits the configured origin and its subdomains only.
func isSafeReturnTo(rawURL, base string) bool {
	return httptransport.IsSafeReturnTo(rawURL, base)
}
