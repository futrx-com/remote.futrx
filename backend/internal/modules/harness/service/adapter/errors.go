package adapter

import "errors"

// ErrInvalidManifest means a manifest or launch spec breaks the contract.
var ErrInvalidManifest = errors.New("invalid harness adapter manifest")

// ErrInvalidOption means chosen option values do not fit the options the
// manifest declares: an unknown option, the wrong type, or a value out of
// range or not among the choices.
var ErrInvalidOption = errors.New("invalid harness option value")

// ErrInvalidInput means a user message is empty, malformed, or holds a part
// the CLI does not take.
var ErrInvalidInput = errors.New("invalid harness input")

// ErrInvalidMCPServer means an MCP server given to a run breaks the rules,
// or uses a transport the CLI does not support.
var ErrInvalidMCPServer = errors.New("invalid MCP server")

// ErrFeatureMismatch means a manifest and its adapter's optional interfaces
// disagree: a claimed feature lacks its interface, or an interface serves a
// feature the manifest does not claim.
var ErrFeatureMismatch = errors.New("harness adapter features and interfaces disagree")

// ErrInputUnsupported means the CLI cannot take this input. For an interrupt,
// the platform falls back to signalling the process.
var ErrInputUnsupported = errors.New("harness does not accept this input")

// ErrTurnInProgress means a new user turn was sent while one is running.
var ErrTurnInProgress = errors.New("a harness turn is already in progress")

// ErrNoActiveTurn means steering or an interrupt was sent with no turn running.
var ErrNoActiveTurn = errors.New("no harness turn is in progress")

// ErrUnknownInteraction means an answer names no pending interaction.
var ErrUnknownInteraction = errors.New("unknown harness interaction")

// ErrSessionClosed means the process already exited.
var ErrSessionClosed = errors.New("harness process has exited")

// ErrInvalidEvent means a decoded event lacks the fields its kind requires.
var ErrInvalidEvent = errors.New("invalid harness event")

// ErrUnexpectedEvent means a decoded event contradicts the turn in progress.
var ErrUnexpectedEvent = errors.New("unexpected harness event")

// ErrTurnIncomplete means the process exited before its turn completed.
var ErrTurnIncomplete = errors.New("harness exited before its turn completed")

// ErrNotSignedIn means the CLI reported, or its files show, a missing or
// expired login.
var ErrNotSignedIn = errors.New("harness is not signed in")

// ErrRateLimited means the CLI reported a usage or rate limit.
var ErrRateLimited = errors.New("harness usage limit reached")

// ErrFetchNotLocal means a Machine fetch named a URL that is not http on
// the machine's own loopback.
var ErrFetchNotLocal = errors.New("fetch takes an http URL on the machine's loopback")

// ErrOutsideHome means a Machine file path resolves outside the CLI home and
// the run's temporary folder.
var ErrOutsideHome = errors.New("path is outside the harness home")
