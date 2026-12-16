package options

import "errors"

// ErrSecretInValues means a secret option was given as a plain value; it
// goes through SetSecret.
var ErrSecretInValues = errors.New("a secret option's value goes through SetSecret")

// ErrNotSecret means SetSecret named an option that is not a secret.
var ErrNotSecret = errors.New("option is not a secret")

// ErrUnknownHarness identifies an unregistered provider.
var ErrUnknownHarness = errors.New("unknown harness")
