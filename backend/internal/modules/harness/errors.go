package harness

import "errors"

// ErrUnverifiedSession is returned when a saved conversation cannot be
// verified for the account a run uses.
var ErrUnverifiedSession = errors.New("could not verify the saved conversation for this account; select its original account or start a new chat")
