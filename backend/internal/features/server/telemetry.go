package server

import "time"

// ReportAttempt records the last version-report request, whether or not the
// remote collector accepted it.
type ReportAttempt struct {
	Version string
	At      time.Time
}

// Due reports whether version should be reported at now, after this
// attempt: at once for another version or an attempt dated in the future,
// otherwise once VersionReportInterval has passed.
func (a ReportAttempt) Due(version string, now time.Time) bool {
	if a.Version != version {
		return true
	}
	elapsed := now.Sub(a.At)
	return elapsed < 0 || elapsed >= VersionReportInterval
}
