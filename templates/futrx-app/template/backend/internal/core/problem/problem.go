// Package problem holds the errors a person may see. Any other error is logged and shown as "Something went wrong".
package problem

import (
	"errors"
	"net/http"
)

// Problem is an error with a message written for the person using the app.
type Problem struct {
	Status  int
	Code    string
	Message string
}

func (p *Problem) Error() string { return p.Message }

// Invalid means what was sent cannot be used. Say what to change.
func Invalid(message string) error {
	return &Problem{Status: http.StatusBadRequest, Code: "invalid", Message: message}
}

// NotFound means it does not exist, or not anymore.
func NotFound(message string) error {
	return &Problem{Status: http.StatusNotFound, Code: "not_found", Message: message}
}

// IsNotFound says whether that is what went wrong.
func IsNotFound(err error) bool {
	var known *Problem
	return errors.As(err, &known) && known.Status == http.StatusNotFound
}

// Conflict means it cannot be done in the current state.
func Conflict(message string) error {
	return &Problem{Status: http.StatusConflict, Code: "conflict", Message: message}
}

// Unavailable means something this depends on is not reachable right now.
func Unavailable(message string) error {
	return &Problem{Status: http.StatusServiceUnavailable, Code: "unavailable", Message: message}
}
