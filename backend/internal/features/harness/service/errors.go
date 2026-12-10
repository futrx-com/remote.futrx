package service

import "errors"

var ErrPromptTransportLimit = errors.New("prompt exceeds the harness input transport limit")

var ErrCompactionUnavailable = errors.New("native compaction unavailable")

var ErrCompactionQuota = errors.New("native compaction quota exhausted")

var ErrRunFailed = errors.New("agent run failed")

var ErrSessionNotFound = errors.New("agent session not found")

var ErrUnverifiedSession = errors.New("could not verify the saved conversation for this account; select its original account or start a new chat")

// ErrNativeCheckpointUnavailable means native branching failed before the
// current prompt was delivered. Callers may reconstruct a fresh session.
var ErrNativeCheckpointUnavailable = errors.New("native checkpoint unavailable")

var ErrContextLimit = errors.New("recipient rejected the handoff because its context window is full")

var ErrInvalidProvider = errors.New("invalid agent provider")
