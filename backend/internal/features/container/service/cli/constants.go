package cli

import "time"

// failedInstallWaitTimeout is how long Ensure waits, after an install,
// for the CLI to answer with the required version: a failed install may
// have raced one that succeeded, and a CLI that has just been installed may
// be slow to start the first time. readyPollInterval is how often it asks.
const (
	failedInstallWaitTimeout = 90 * time.Second
	readyPollInterval        = 2 * time.Second
)
