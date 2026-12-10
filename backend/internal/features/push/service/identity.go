package service

import "strings"

// NormalizeEmail is the identity form used as the subscription store key, for
// presence claims, and for matching against project access lists.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
