package compaction

import "errors"

var errUnmeasured = errors.New("exact handoff token budget unavailable")

var errNoHistoryFits = errors.New("cannot continue this handoff because none of the retained history fits in the receiver's available context")
