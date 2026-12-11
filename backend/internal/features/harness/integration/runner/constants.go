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

// defaultLoginTimeout bounds a whole sign-in when the method sets no limit.
const defaultLoginTimeout = 10 * time.Minute

// defaultLoginReadyTimeout bounds the wait for a sign-in link when the
// method sets no limit.
const defaultLoginReadyTimeout = 30 * time.Second

// loginExitTimeout is how long a login command may take to save its login
// after the user's code.
const loginExitTimeout = time.Minute

// credentialFileMode is the mode of a login file copied into a container.
const credentialFileMode = "600"

// loginErrorBytes is how much of a failed device-code login's error the
// sign-in status shows.
const loginErrorBytes = 300

// contextLimitSubtype marks a failure because the context window is full,
// so the platform can tell it from other failures.
const contextLimitSubtype = "context_limit"
