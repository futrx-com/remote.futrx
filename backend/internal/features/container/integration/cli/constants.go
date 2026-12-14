package cli

import "time"

// queryTimeout bounds a quick probe, such as which or pgrep, and
// versionTimeout a CLI's version query: a Node CLI can take several seconds
// to start, more the first time after an install, and a version query that
// times out reads as a missing CLI, which is installed again.
const (
	queryTimeout   = 10 * time.Second
	versionTimeout = 30 * time.Second
)
