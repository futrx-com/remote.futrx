// Package version parses and orders release tags: the numeric
// MAJOR.MINOR.PATCH tags (an optional v prefix, and legacy fourth components)
// that infra publishes and the server, its features, and the data migrations
// compare. The running binary's own version is stamped into cmd/remote
// (main.buildVersion) and handed to the features through the wiring.
package version

import (
	"cmp"
	"strconv"
	"strings"
)

// Release contains the numeric components of an infrastructure release tag.
type Release []int

// ParseRelease accepts the same complete numeric release tags as infra,
// including an optional v prefix and legacy fourth components.
func ParseRelease(tag string) (Release, bool) {
	parts := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	if len(parts) < 3 {
		return nil, false
	}
	var release Release
	for _, part := range parts {
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return nil, false
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, false
		}
		release = append(release, n)
	}
	return release, true
}

// String formats the release as its dotted components, without a v prefix.
func (r Release) String() string {
	parts := make([]string, len(r))
	for i, n := range r {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ".")
}

// Compare treats missing trailing components as zero.
func (r Release) Compare(other Release) int {
	for i := 0; i < max(len(r), len(other)); i++ {
		var a, b int
		if i < len(r) {
			a = r[i]
		}
		if i < len(other) {
			b = other[i]
		}
		if a != b {
			return cmp.Compare(a, b)
		}
	}
	return 0
}
