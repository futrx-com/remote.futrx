package codexharness

import (
	"errors"
	"fmt"
	"time"
)

// ErrExchangeUnanswered means the app server ended an Exchange without
// answering one of its calls.
var ErrExchangeUnanswered = errors.New("Codex app-server closed before answering")

var errAppServerInterruptTimeout = fmt.Errorf(
	"app-server did not complete turn/interrupt within %d seconds",
	CodexHarnessInterruptTimeout/time.Second,
)
