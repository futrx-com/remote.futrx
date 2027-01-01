package quota

import "time"

// readErrorLimit bounds the provider error text kept for one account.
const readErrorLimit = 300

const (
	// RefreshInterval is how long plan limits read from the providers stay
	// current. Usage requests within it share the last answer instead of
	// asking every provider account again. It is exported so tests can step
	// a NewWithClock clock across it.
	RefreshInterval = time.Minute
	// ResetCheckInterval is how old an answer the background check for new
	// limit resets accepts. Resets arrive days apart, and every read starts
	// the providers' CLIs.
	ResetCheckInterval = time.Hour
	// readTimeout bounds one read of every provider account.
	readTimeout = 30 * time.Second
)
