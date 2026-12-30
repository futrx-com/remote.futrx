// Package identity makes the ids of saved things, and accepts ones a device made.
//
// A device makes the id itself when it adds something, so sending the same thing again after a lost answer never saves it twice.
package identity

import (
	"crypto/rand"
	"regexp"

	"app/internal/core/problem"
)

var valid = regexp.MustCompile(`^[A-Z2-7]{26}$`)

// New makes an id nobody can guess.
func New() string { return rand.Text() }

// From gives back the id a device made, or a new one if it made none.
func From(id string) (string, error) {
	if id == "" {
		return New(), nil
	}
	if !valid.MatchString(id) {
		return "", problem.Invalid("The app sent something the server couldn't read. Reload it and try again.")
	}
	return id, nil
}
