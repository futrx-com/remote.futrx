package network

import "time"

const (
	queryTimeout = 10 * time.Second
	// requestTimeout is longer than the ten seconds curl itself may take.
	requestTimeout = 20 * time.Second
	// requestOutputLimit bounds what is kept of the command's output.
	requestOutputLimit = 1 << 10
)
