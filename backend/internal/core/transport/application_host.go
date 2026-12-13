package transport

import (
	"net"
	"regexp"
	"strings"
)

// applicationLabel is a DNS label: lowercase letters, digits, and inner
// hyphens, at most 63 characters. It is the applications feature's rule for a
// manifest's web subdomain and a project slug, which core may not import.
var applicationLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// ApplicationHost returns the origin of an application's web UI in a
// project: <subdomain>--<identity>.<publicHost>, where subdomain is the
// manifest's label and identity the project slug. It is empty when either
// label is invalid or the two do not fit one DNS label.
func ApplicationHost(identity, subdomain, publicHost string) string {
	if publicHost == "" || !validProjectApplicationLabel(subdomain, identity) {
		return ""
	}
	return subdomain + "--" + identity + "." + publicHost
}

// validProjectApplicationLabel owns the combined app/project DNS-label rules.
func validProjectApplicationLabel(label, slug string) bool {
	return label != "" && slug != "" && len(label)+2+len(slug) <= 63 &&
		validApplicationLabel(label) && validApplicationLabel(slug)
}

// validApplicationLabel reports whether label is a DNS label without the
// "--" that separates an application's label from its project's slug.
func validApplicationLabel(label string) bool {
	return applicationLabel.MatchString(label) && !strings.Contains(label, "--")
}

// requestHostname returns host without its port or trailing dot, lowercased.
func requestHostname(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	// DNS treats a trailing dot as equivalent. Reserve that spelling too so
	// an app hostname can never fall through to the platform path router.
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

// IsApplicationHost also reserves malformed names, so they never fall through
// to the platform API, login pages, or static UI on an application origin.
func IsApplicationHost(host, publicHost string) bool {
	host, base := requestHostname(host), requestHostname(publicHost)
	if base == "" || !strings.HasSuffix(host, "."+base) {
		return false
	}
	prefix := strings.TrimSuffix(host, "."+base)
	labels := strings.Split(prefix, ".")
	// Keep the existing preview namespace with its handler.
	last := labels[len(labels)-1]
	return last != "dev"
}

// ApplicationProject returns the manifest label and project slug of a named host.
func ApplicationProject(host, publicHost string) (string, string, bool) {
	if !IsApplicationHost(host, publicHost) {
		return "", "", false
	}
	name := strings.TrimSuffix(requestHostname(host), "."+requestHostname(publicHost))
	label, slug, found := strings.Cut(name, "--")
	if !found || !validProjectApplicationLabel(label, slug) {
		return "", "", false
	}
	return label, slug, true
}

// MatchesApplicationHost reports whether host is the canonical origin of the
// application labelled subdomain in the project identity.
func MatchesApplicationHost(host, identity, subdomain, publicHost string) bool {
	canonical := ApplicationHost(identity, subdomain, publicHost)
	return canonical != "" && requestHostname(host) == requestHostname(canonical)
}
