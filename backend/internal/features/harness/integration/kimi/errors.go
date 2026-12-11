package kimi

import "errors"

// ErrHeadlessPlanMode is returned by Provider.Run for a Plan mode request:
// Kimi offers Plan mode only in its interactive terminal, not in the print
// mode Remote runs. It is exported so callers and tests can recognize it.
var ErrHeadlessPlanMode = errors.New("Kimi Plan mode requires an interactive terminal. Select Default for Remote chat or use Kimi in the workspace terminal")

var ErrKimiNotFound = errors.New("kimi CLI not found on PATH - install it first")
