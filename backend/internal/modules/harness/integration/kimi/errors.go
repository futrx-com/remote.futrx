package kimi

import "errors"

// ErrReported means Kimi failed with a diagnostic of its own that names no
// failure the platform handles, such as a provider error. The run shows
// Kimi's message.
var ErrReported = errors.New("Kimi reported an error")

// ErrNoSourceSession means a context export named no current, completed
// Kimi session to read.
var ErrNoSourceSession = errors.New("Kimi native context requires a current, completed source session")

// ErrNoMachine means a call needed the Kimi CLI but the platform gave the
// adapter nowhere to run it.
var ErrNoMachine = errors.New("nowhere to run kimi")

// ErrNotKimiLogin means a saved account's login is not a Kimi Code login:
// it holds no credentials file with a Kimi token.
var ErrNotKimiLogin = errors.New("not a Kimi Code login")
