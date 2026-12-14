package lifecycle

import "time"

const (
	// Image unpacking and the first boot on slow disks can take several minutes.
	defaultLaunchTimeout = 10 * time.Minute
	migrateTimeout       = 5 * time.Minute
	startVerifyTimeout   = 30 * time.Second
	stopTimeout          = 30 * time.Second
	restartTimeout       = 60 * time.Second
	deleteTimeout        = 5 * time.Minute
	queryTimeout         = 10 * time.Second
	// stateTimeout bounds each `lxc info` that reads a container's state, and
	// stateAttempts is how many reads State makes before it reports a failure.
	stateTimeout  = 15 * time.Second
	stateAttempts = 2

	// initFailureOutputBytes bounds the `lxc init` output kept in an error.
	// That error becomes the project's status message, and a failed unpack
	// prints the real cause after hundreds of lines of progress.
	initFailureOutputBytes = 2000
)
