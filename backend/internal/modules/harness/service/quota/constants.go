package quota

import "time"

// readErrorLimit bounds the provider error text kept for one account.
const readErrorLimit = 300

// historyLimit bounds retained run intervals per account.
const historyLimit = 256

const (
	// RefreshInterval is how long plan limits read from the providers stay
	// current. Usage requests within it share the last answer instead of
	// asking every provider account again. It is exported so tests can step
	// a NewWithClock clock across it.
	RefreshInterval = time.Minute
	// readTimeout bounds one read of every provider account.
	readTimeout = 30 * time.Second
)
