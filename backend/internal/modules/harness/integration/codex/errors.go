package codex

import "errors"

// ErrCodexAPIKeyAuth means the login is an API key, which would bill the key
// instead of the ChatGPT subscription.
var ErrCodexAPIKeyAuth = errors.New("Codex is logged in with an API key; run codex login with ChatGPT to use subscription limits")

// ErrNoMachine means the platform gave the adapter nowhere to run Codex.
var ErrNoMachine = errors.New("codex: no machine to run the CLI on")

// ErrNotALogin means a saved login is not a Codex auth.json.
var ErrNotALogin = errors.New("saved Codex credential is not valid JSON")

// ErrNotASubscription means a login is not a ChatGPT subscription login.
var ErrNotASubscription = errors.New("saved Codex account is not a ChatGPT subscription login")

// ErrNoChatGPTAccount means the app server did not recognize the login as
// a ChatGPT account.
var ErrNoChatGPTAccount = errors.New("Codex did not recognize a ChatGPT account")

// ErrUnknownResetOutcome means the app server answered a limit reset with an
// outcome Remote does not know.
var ErrUnknownResetOutcome = errors.New("Codex answered the limit reset in a way Remote does not know")

// ErrExchangeUnanswered means the app server ended an Exchange without
// answering one of its calls.
var ErrExchangeUnanswered = errors.New("Codex app-server closed before answering")
