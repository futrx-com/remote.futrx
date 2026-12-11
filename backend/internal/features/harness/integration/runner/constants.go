package runner

import "time"

// maxLineBytes is the longest stdout line a Session hands to a Protocol.
const maxLineBytes = 64 << 20

// stderrTailBytes is how much of the end of stderr a Session keeps for
// failure classification.
const stderrTailBytes = 16 << 10

// converseGrace is how long a Machine lets a CLI exit by itself after its
// input closes before stopping it.
const converseGrace = 2 * time.Second

// containerUserHome is HOME inside a project container.
const containerUserHome = "/root"

// runTempPrefix starts the name of a run's private folder under /tmp.
const runTempPrefix = "/tmp/remote-run-"
