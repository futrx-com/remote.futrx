package marketplace

import (
	"encoding/json"
	"log"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
)

// blockedReleases reads the payload's block list one entry at a time, so a
// malformed entry never disables the others. An entry errs towards blocking:
// one whose versions cannot be read blocks every version of its application,
// and an unusable reason is dropped. Only an entry without a valid id is
// skipped, because it names nothing that could be blocked.
func blockedReleases(raw []json.RawMessage) []applications.BlockedRelease {
	releases := make([]applications.BlockedRelease, 0, len(raw))
	for n, item := range raw {
		var entry struct {
			ID               string
			Versions, Reason json.RawMessage
		}
		if err := json.Unmarshal(item, &entry); err != nil || !applications.ValidApplicationID(entry.ID) {
			log.Printf("applications: marketplace block list: skipped entry %d: invalid application id", n)
			continue
		}
		versions, ok := blockedVersions(entry.Versions)
		if !ok {
			log.Printf("applications: marketplace block list: invalid versions for %s, blocking every version", entry.ID)
		}
		releases = append(releases, applications.BlockedRelease{ID: entry.ID, Versions: versions, Reason: blockedReason(entry.Reason)})
	}
	return releases
}

// blockedVersions reads an entry's versions, sorted and unique. None means
// every version, which is also the answer when they are malformed.
func blockedVersions(raw json.RawMessage) ([]string, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	var versions []string
	if err := json.Unmarshal(raw, &versions); err != nil {
		return nil, false
	}
	for _, version := range versions {
		if !catalogVersion.MatchString(version) {
			return nil, false
		}
	}
	slices.Sort(versions)
	return slices.Compact(versions), true
}

// blockedReason reads an entry's reason: one line of at most
// applications.MaxBlockReasonRunes, or none.
func blockedReason(raw json.RawMessage) string {
	var reason string
	if len(raw) == 0 || json.Unmarshal(raw, &reason) != nil {
		return ""
	}
	reason = strings.TrimSpace(reason)
	if utf8.RuneCountInString(reason) > applications.MaxBlockReasonRunes || strings.ContainsFunc(reason, unicode.IsControl) {
		return ""
	}
	return reason
}
