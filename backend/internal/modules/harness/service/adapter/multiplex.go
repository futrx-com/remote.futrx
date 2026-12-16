package adapter

// Multiplexer is implemented by CLIs that serve independent sessions over
// the same process. The adapter owns wire IDs and message routing only.
type Multiplexer interface {
	NewRouter() StreamRouter
}

// StreamRouter routes complete lines. Zero denotes the process, positive
// numbers denote individual runs. Calls and deliveries are synchronous and
// serialized. Closing one run must not close any other run.
type StreamRouter interface {
	Route(from uint64, line []byte, send func(uint64, []byte)) error
	// Forget returns cleanup messages for a process still serving siblings.
	Forget(client uint64) [][]byte
}
