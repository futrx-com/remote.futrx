// Package release chooses deployment paths and build stamps from numeric
// release tags. Checkout selection runs before Go is installed and keeps its
// own tag ordering in infra/lib/release-version.sh; the two must agree.
package release

import (
	"regexp"
	"sort"
	"strings"
)

const (
	// KindApplication is an update within one MAJOR.MINOR train, deployed
	// application-only.
	KindApplication = "application"
	// KindInfrastructure is any other update, which converges the host.
	KindInfrastructure = "infrastructure"
)

// numericPattern matches a complete release: MAJOR.MINOR.PATCH and optional
// legacy components, after one leading "v" is removed.
var numericPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(\.[0-9]+)*$`)

// Train returns MAJOR.MINOR for a version with at least major, minor, and
// patch components. A leading "v" and legacy fourth components are accepted.
func Train(version string) (string, bool) {
	version = strings.TrimPrefix(version, "v")
	if !numericPattern.MatchString(version) {
		return "", false
	}
	parts := strings.SplitN(version, ".", 3)
	return parts[0] + "." + parts[1], true
}

// Numeric reports whether version is a complete numeric release.
func Numeric(version string) bool {
	_, ok := Train(version)
	return ok
}

// Highest returns the highest complete numeric release among tags. The
// optional "v" prefix is ignored for ordering, so mixed prefixed and
// unprefixed tags compare by version; for an equal version the unprefixed
// spelling wins.
func Highest(tags []string) (string, bool) {
	var releases []string
	for _, tag := range tags {
		if Numeric(tag) {
			releases = append(releases, tag)
		}
	}
	if len(releases) == 0 {
		return "", false
	}
	sort.SliceStable(releases, func(i, j int) bool {
		if order := compareVersions(strings.TrimPrefix(releases[i], "v"), strings.TrimPrefix(releases[j], "v")); order != 0 {
			return order > 0
		}
		return releases[i] < releases[j]
	})
	return releases[0], true
}

// UpdateKind returns KindApplication only when both versions are complete
// numeric releases in the same major/minor train. Unknown and legacy
// two-component versions take the conservative infrastructure path.
func UpdateKind(current, target string) string {
	currentTrain, ok := Train(current)
	if !ok {
		return KindInfrastructure
	}
	targetTrain, ok := Train(target)
	if !ok || currentTrain != targetTrain {
		return KindInfrastructure
	}
	return KindApplication
}

// compareVersions orders two dotted numeric versions like `sort -V`: each
// component numerically, then the version with more components is higher.
func compareVersions(a, b string) int {
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(left) && i < len(right); i++ {
		if order := compareDigits(left[i], right[i]); order != 0 {
			return order
		}
	}
	switch {
	case len(left) > len(right):
		return 1
	case len(left) < len(right):
		return -1
	}
	return 0
}

// compareDigits compares two decimal strings of any length numerically.
func compareDigits(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) > len(b) {
			return 1
		}
		return -1
	}
	return strings.Compare(a, b)
}
