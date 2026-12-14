package git

import (
	"errors"
	"fmt"
	"regexp"
)

// Error is a git command that failed. Its text never contains a credential:
// URL user info is replaced before it is built.
type Error struct {
	// Command is the git command line, redacted.
	Command string
	// Code is git's exit status, or -1 when git did not run to completion.
	Code int
	// Detail is the tail of git's standard error, or the reason git could not
	// run, redacted.
	Detail string
	// cause is the context error when the command was cancelled, so callers
	// can still match context.Canceled and context.DeadlineExceeded.
	cause error
}

var (
	// ErrRefNotFound means a ref, tag or commit does not resolve in the
	// checkout.
	ErrRefNotFound = errors.New("git: ref not found")
	// ErrNoTag means no tag matching the requested patterns is reachable.
	ErrNoTag = errors.New("git: no matching tag is reachable")
)

// userInfoPattern matches the user info of a URL (scheme://user:secret@), the
// place a GitHub token sits in a clone URL.
var userInfoPattern = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/@\s]+@`)

// redacted replaces a credential in text.
const redacted = "***"

// Error describes the failed command, its exit status and git's message.
func (e *Error) Error() string {
	message := e.Command
	if e.Code >= 0 {
		message += fmt.Sprintf(": exit status %d", e.Code)
	}
	if e.Detail != "" {
		message += ": " + e.Detail
	}
	return message
}

// Unwrap returns the context error of a cancelled command, or nil.
func (e *Error) Unwrap() error {
	return e.cause
}

// exited reports whether err is a git failure with exit status code.
func exited(err error, code int) bool {
	var failure *Error
	return errors.As(err, &failure) && failure.Code == code
}

// redact removes URL user info from text. A checkout cloned with a token
// keeps it in origin's URL, which git can echo in a failed fetch.
func redact(text string) string {
	return userInfoPattern.ReplaceAllString(text, "${1}"+redacted+"@")
}
