package auth

import "errors"

var (
	ErrAssignmentConflict   = errors.New("the account list changed or an account is already assigned. Reload and try again")
	ErrDuplicateLogin       = errors.New("this provider account is already saved. Reconnect the existing account instead")
	ErrAssignmentBusy       = errors.New("a previous turn is stopping. Retry after it finishes")
	ErrAccountLabelRequired = errors.New("account label is required")
	ErrAccountLabelInvalid  = errors.New("account label is invalid")
	ErrAccountLabelConflict = errors.New("account label already exists")
	ErrAccountNotFound      = errors.New("agent account not found")
	ErrRenewalRequired      = errors.New("could not renew the saved login. Retry or reconnect this account in Settings")
	ErrAccountInUse         = errors.New("cannot switch accounts while the agent is running")
	ErrActiveAccountDelete  = errors.New("the active account cannot be removed")
	// ErrAccountLoginInProgress reports an account login that has not
	// finished yet.
	ErrAccountLoginInProgress = errors.New("account login is already in progress")
	// ErrAccountIdentityMismatch reports a credential that signs in as a
	// different provider account than the saved account it was meant for.
	ErrAccountIdentityMismatch = errors.New("credential belongs to a different account")
	// ErrAccountNotApplied reports a committed account selection whose
	// credential could not be written to the host yet.
	ErrAccountNotApplied = errors.New("its credential could not be written to the host")
)

var (
	ErrInvalidImport          = errors.New("use provider:key or one supported auth.json entry")
	ErrAPIKeyRequired         = errors.New("API key is required")
	ErrAPIKeyRejected         = errors.New("API key is invalid or unauthorized")
	ErrAPIKeyStoreUnavailable = errors.New("API key store is unavailable")
)

var (
	ErrLoginInput = errors.New("expected a single authorization code for the current sign-in")
	ErrLoginPlan  = errors.New("select an available plan for the current sign-in")
)

var ErrUnsupportedFlow = errors.New("operation is not supported by this agent auth flow")

var ErrInvalidBinding = errors.New("invalid agent auth binding")
