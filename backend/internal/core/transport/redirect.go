package transport

import (
	"net/url"
	"strings"
)

// IsSafeReturnTo reports whether rawURL may be redirected to after signing
// in: an https URL on base's host or one of its subdomains, at most 2048
// characters, so a link cannot send a signed-in user to another site.
func IsSafeReturnTo(rawURL, base string) bool {
	if rawURL == "" || len(rawURL) > 2048 {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return false
	}
	bu, err := url.Parse(base)
	if err != nil || bu.Host == "" {
		return false
	}
	return u.Host == bu.Host || strings.HasSuffix(u.Host, "."+bu.Host)
}
