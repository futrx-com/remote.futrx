package codexharness

import "errors"

// ErrExchangeUnanswered means the app server ended an Exchange without
// answering one of its calls.
var ErrExchangeUnanswered = errors.New("Codex app-server closed before answering")
