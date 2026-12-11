package runner

import "errors"

// ErrLineTooLong means the CLI printed a line longer than the runner reads;
// the line was skipped.
var ErrLineTooLong = errors.New("harness output line is too long")
