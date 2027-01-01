package service

import "errors"

var ErrPromptTransportLimit = errors.New("prompt exceeds the harness input transport limit")

var ErrCompactionUnavailable = errors.New("native compaction unavailable")

var ErrCompactionQuota = errors.New("native compaction quota exhausted")

var ErrRunFailed = errors.New("agent run failed")

var ErrSessionNotFound = errors.New("agent session not found")

// ErrNativeCheckpointUnavailable means native branching failed before the
// current prompt was delivered. Callers may reconstruct a fresh session.
var ErrNativeCheckpointUnavailable = errors.New("native checkpoint unavailable")

var ErrContextLimit = errors.New("recipient rejected the handoff because its context window is full")

var ErrInvalidProvider = errors.New("invalid agent provider")

// ErrLimitResetsUnsupported means Remote cannot use usage-limit resets with
// this harness.
var ErrLimitResetsUnsupported = errors.New("this harness does not let Remote use limit resets")

// ErrLimitResetBusy means a run or sign-in is using the account, so its login
// cannot be used for a reset now.
var ErrLimitResetBusy = errors.New("this account is in use; try again when its chats finish")
