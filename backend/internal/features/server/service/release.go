package service

import (
	"strconv"
	"strings"

	coreversion "github.com/futrx-com/remote.futrx.com/internal/core/version"
	"github.com/futrx-com/remote.futrx.com/internal/features/server"
)

// UpdateKind selects the smallest safe deployment path for a release:
// server.UpdateKindApplication or UpdateKindInfrastructure.
type UpdateKind string

// ReleaseNotes is the body of a release's tagged commit.
type ReleaseNotes struct {
	Tag  string `json:"tag"`
	Body string `json:"body,omitempty"`
}

// parseReleaseTag parses "0.1", "v0.2.3" and similar numeric release tags
// into version segments. Anything else — branch-like names, "dev", bare
// commit hashes — is not a release tag.
func parseReleaseTag(tag string) ([]int, bool) {
	trimmed := strings.TrimPrefix(tag, "v")
	if trimmed == "" {
		return nil, false
	}
	parts := strings.Split(trimmed, ".")
	segments := make([]int, len(parts))
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, false
		}
		segments[i] = n
	}
	return segments, true
}

// compareVersions orders two parsed release tags, as coreversion.Release does.
func compareVersions(a, b []int) int {
	return coreversion.Release(a).Compare(b)
}

// classifyUpdate is conservative for legacy or malformed versions. Only
// releases with a major, minor, and patch component in the same release line
// can use the application-only deployment path.
func classifyUpdate(currentVersion, targetTag string) UpdateKind {
	current, currentOK := parseReleaseTag(describeBase(currentVersion))
	target, targetOK := parseReleaseTag(targetTag)
	if !currentOK || !targetOK || len(current) < 3 || len(target) < 3 {
		return server.UpdateKindInfrastructure
	}
	if current[0] == target[0] && current[1] == target[1] {
		return server.UpdateKindApplication
	}
	return server.UpdateKindInfrastructure
}

// latestReleaseTag picks the highest version-shaped tag.
func latestReleaseTag(tags []string) (string, []int) {
	var best string
	var bestSegments []int
	for _, tag := range tags {
		segments, ok := parseReleaseTag(tag)
		if !ok {
			continue
		}
		if best == "" || compareVersions(segments, bestSegments) > 0 {
			best, bestSegments = tag, segments
		}
	}
	return best, bestSegments
}

// containsTag reports whether tags holds tag exactly.
func containsTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

// describeBase extracts the release tag a git-describe string is based on:
// "0.1-12-gdb01776" → "0.1", "v0.2" → "v0.2", "dev" → "dev".
func describeBase(describe string) string {
	base, _, _ := strings.Cut(describe, "-")
	return base
}

// isCommitHash reports whether value looks like a full or abbreviated
// hexadecimal commit hash.
func isCommitHash(value string) bool {
	if len(value) < 7 || len(value) > 64 {
		return false
	}
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// parseQACandidateVersion recognizes immutable QA stamps. New candidates carry
// their release baseline; the commit-only shape remains supported for builds
// produced before baseline stamping was introduced.
func parseQACandidateVersion(version string) (release, commit string, ok bool) {
	stamp, ok := strings.CutPrefix(version, "qa-")
	if !ok {
		return "", "", false
	}
	if isCommitHash(stamp) {
		return "", stamp, true
	}
	release, commit, ok = strings.Cut(stamp, "-")
	if !ok || !isCommitHash(commit) {
		return "", "", false
	}
	if _, ok := parseReleaseTag(release); !ok {
		return "", "", false
	}
	return release, commit, true
}

// commitFromVersion extracts a commit identity from version stamps that carry
// one. Local QA versions include additional metadata and deliberately cannot
// be associated with a release tag.
func commitFromVersion(version string) (string, bool) {
	if isCommitHash(version) {
		return version, true
	}
	_, commit, ok := parseQACandidateVersion(version)
	return commit, ok
}
