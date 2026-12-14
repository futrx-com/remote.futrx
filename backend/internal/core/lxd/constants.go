package lxd

import "time"

const (
	// binary is the LXD command-line client looked up on PATH.
	binary = "lxc"
	// queryTimeout bounds each marker or destination read while publishing.
	queryTimeout = 10 * time.Second
	// publishTimeout bounds pushing every destination and the hash marker.
	publishTimeout = 30 * time.Second
)
