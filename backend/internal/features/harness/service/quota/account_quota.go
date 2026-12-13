package quota

import "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"

// AccountQuota is every window one provider account has reported.
type AccountQuota struct {
	Provider string `json:"provider"`
	// AccountID is the saved account whose plan the windows describe. It is
	// empty for the provider's host login, which runs without a pinned
	// account use only while the provider has no active saved account.
	AccountID string `json:"accountId,omitempty"`
	// Session and Weekly are pointers because "not reported" and "reported
	// as empty" are different states and only one of them should render.
	Session *service.Quota `json:"session,omitempty"`
	Weekly  *service.Quota `json:"weekly,omitempty"`
}

// AccountView is one account's plan as the Usage tab reads it.
type AccountView struct {
	AccountQuota
	// Error says why the provider could not be asked for this account's
	// limits just now. Any windows are the last ones it reported.
	Error string `json:"error,omitempty"`
}

// accountKey names one provider account's plan.
type accountKey struct {
	provider string
	account  string
}

// key returns the map key that identifies this reading's provider account.
func (q AccountQuota) key() accountKey {
	return accountKey{provider: q.Provider, account: q.AccountID}
}

// clone returns a copy of q whose Session and Weekly windows share no memory
// with q.
func (q AccountQuota) clone() AccountQuota {
	q.Session = cloneWindow(q.Session)
	q.Weekly = cloneWindow(q.Weekly)
	return q
}

// cloneWindow returns a deep copy of window, including its UsedPercent
// pointer, or nil when window is nil.
func cloneWindow(window *service.Quota) *service.Quota {
	if window == nil {
		return nil
	}
	copy := *window
	if window.UsedPercent != nil {
		used := *window.UsedPercent
		copy.UsedPercent = &used
	}
	return &copy
}
