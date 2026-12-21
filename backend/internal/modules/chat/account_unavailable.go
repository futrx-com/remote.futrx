package chat

import "fmt"

// AccountUnavailableError refuses a chat whose agent has no account the
// caller may use. Administrators assign provider accounts per user, so this
// is the usual refusal for an agent that is signed in but not assigned to
// the caller, or not signed in at all. It wraps the permission denial, so
// callers that only check for a denial still see one.
type AccountUnavailableError struct {
	// Provider is the agent the chat asked for.
	Provider Provider
	// Err is the underlying permission denial.
	Err error
}

// Error tells the user what is missing and how to continue.
func (e *AccountUnavailableError) Error() string {
	return fmt.Sprintf("no %s account is assigned to you; connect one in Settings or choose another agent", e.Provider)
}

// Unwrap returns the permission denial.
func (e *AccountUnavailableError) Unwrap() error { return e.Err }
