package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
)

// LimitResets is the resets a plan has saved up, harness.LimitResets.
type LimitResets = harness.LimitResets

// LimitReset is one available reset, harness.LimitReset.
type LimitReset = harness.LimitReset

// LimitResetter is an optional provider capability: using one of the
// usage-limit resets saved up on an account's plan. A reset is spent for
// good, so it is used only when a person asks. AccountID is the saved
// account, or empty for the provider's host login. It returns
// ErrLimitResetsUnsupported for a CLI without resets, and ErrLimitResetBusy
// while a run uses the account.
type LimitResetter interface {
	ID() ProviderID
	UseLimitReset(ctx context.Context, accountID string, request LimitResetRequest) (LimitResetResult, error)
}

// LimitResetRequest is one decision to use a reset.
type LimitResetRequest struct {
	// ResetID names the reset to use; empty lets the provider choose.
	ResetID string
	// AttemptID identifies the decision. Repeating a request that may
	// already have gone through with the same ID cannot use a second reset.
	AttemptID string
}

// LimitResetResult is what came of a LimitResetRequest.
type LimitResetResult struct {
	Outcome LimitResetOutcome
	// Usage is the account's plan read again after the attempt, including
	// one that failed, or nil when the provider was not asked.
	Usage *AccountPlanUsage
}

// LimitResetOutcome is the provider's answer to using a reset, such as
// LimitResetUsed.
type LimitResetOutcome string

// Valid reports whether o is an outcome Remote knows.
func (o LimitResetOutcome) Valid() bool {
	switch o {
	case LimitResetUsed, LimitResetAlreadyUsed, LimitResetNotNeeded, LimitResetNoneLeft:
		return true
	default:
		return false
	}
}
