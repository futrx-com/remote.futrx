package claude

import "errors"

// ErrNoMachine means a call needed the Claude CLI but the platform gave the
// adapter nowhere to run it.
var ErrNoMachine = errors.New("nowhere to run claude")

// ErrCheckpointNeedsFork means a run named a native checkpoint without
// forking a source session.
var ErrCheckpointNeedsFork = errors.New("Claude native checkpoint requires a source session and fork")

// ErrNoSourceSession means a context export named no retained session to
// fork.
var ErrNoSourceSession = errors.New("Claude native context requires a retained session and fork")

// ErrInvalidSourceSession means a context read named a session that is not
// a Claude session ID.
var ErrInvalidSourceSession = errors.New("invalid Claude source session")

// ErrNotSubscriptionLogin means a login holds no Claude subscription
// tokens.
var ErrNotSubscriptionLogin = errors.New("saved Claude credential is not a Claude subscription login")

// ErrLoginExpired means a login's access token expired and it has no
// refresh token.
var ErrLoginExpired = errors.New("saved Claude login has expired; reconnect this account")

// ErrNotRecognized means `claude auth status` did not take a login as a
// subscription login.
var ErrNotRecognized = errors.New("Claude did not recognize a Claude subscription login")

// ErrNoUsageReport means Claude exited before answering a plan-usage read.
var ErrNoUsageReport = errors.New("Claude exited before reporting usage")

// ErrNoCompactBoundary means a compaction ended without the fresh compact
// boundary it should have written.
var ErrNoCompactBoundary = errors.New("Claude did not complete a fresh native compact boundary")
