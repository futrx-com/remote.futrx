package quota

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// AccountQuota is every window one provider account has reported,
// harness.AccountQuota. It lives in the module root because storage writes
// it.
type AccountQuota = harness.AccountQuota

// AccountView is one account's plan as the Usage tab reads it.
type AccountView struct {
	AccountQuota
	// Error says why the provider could not be asked for this account's
	// limits just now. Any windows are the last ones it reported.
	Error string `json:"error,omitempty"`
}

// AccountResets is the limit resets saved up on one account's plan.
type AccountResets struct {
	Provider string `json:"provider"`
	// AccountID is the saved account, or empty for the provider's host login.
	AccountID string `json:"accountId,omitempty"`
	service.LimitResets
}

// accountKey names one provider account's plan.
type accountKey struct {
	provider string
	account  string
}

// keyOf returns the map key that identifies reading's provider account.
func keyOf(reading AccountQuota) accountKey {
	return accountKey{provider: reading.Provider, account: reading.AccountID}
}
