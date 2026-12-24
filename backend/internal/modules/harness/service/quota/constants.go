package quota

import "time"

// readErrorLimit bounds the provider error text kept for one account.
const readErrorLimit = 300

// historyInterval is how long an unchanged reading is not written to the
// history again.
const historyInterval = 5 * time.Minute

// The page sizes of the reading history.
const (
	defaultHistoryLimit = 500
	maxHistoryLimit     = 5000
)

// The phases of a run a history reading can belong to.
const (
	phaseBefore = "before"
	phaseAfter  = "after"
)

const (
	// RefreshInterval is how long plan limits read from the providers stay
	// current. Usage requests within it share the last answer instead of
	// asking every provider account again. It is exported so tests can step
	// a NewWithClock clock across it.
	RefreshInterval = time.Minute
	// readTimeout bounds one read of every provider account.
	readTimeout = 30 * time.Second
)
