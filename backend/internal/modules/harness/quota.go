package harness

// AccountQuota is every window one provider account has reported.
type AccountQuota struct {
	Provider string `json:"provider"`
	// AccountID is the saved account whose plan the windows describe. It is
	// empty for the provider's host login, which runs without a pinned
	// account use only while the provider has no active saved account.
	AccountID string `json:"accountId,omitempty"`
	// Session and Weekly are pointers because "not reported" and "reported
	// as empty" are different states and only one of them should render.
	Session *Quota `json:"session,omitempty"`
	Weekly  *Quota `json:"weekly,omitempty"`
	// Credits is the account's prepaid credit balance, for a provider that
	// reports one. It is a balance, not what any run consumed.
	Credits *Quota `json:"credits,omitempty"`
}

// QuotaWindow names a rolling allowance. The two CLIs use different vocabulary
// for the same two shapes, and this is the platform's.
type QuotaWindow string

// Quota is one window's state at one moment.
type Quota struct {
	Window QuotaWindow `json:"window"`
	// UsedPercent is 0–100 where the CLI reports it, and nil where it does
	// not. Claude reports a status rather than a number, so a Claude window
	// usually has a reset time and no percentage: absent is not zero.
	UsedPercent *float64 `json:"usedPercent,omitempty"`
	// ResetsAt is a Unix second. Zero means the CLI did not say.
	ResetsAt int64 `json:"resetsAt,omitempty"`
	// Status is the CLI's own word — "allowed", "allowed_warning",
	// "rejected". Passed through rather than mapped, because a vendor adding
	// a state should show up as that state and not as a wrong guess.
	Status string `json:"status,omitempty"`
	// Balance is the credit balance in the provider's own decimal notation,
	// and Unlimited says credits are not metered. Only a credits reading has
	// them.
	Balance   string `json:"balance,omitempty"`
	Unlimited bool   `json:"unlimited,omitempty"`
	// MeasuredAt is when this platform saw it, in Unix milliseconds. It is
	// the honest half of the reading: the rest is a snapshot from whenever
	// the last run happened.
	MeasuredAt int64 `json:"measuredAt"`
}

// QuotaReading is one entry of the reading history: what a provider said
// about one window of an account. An entry with a RunID repeats the last
// reading known when that run started or ended, as Phase says.
type QuotaReading struct {
	Provider  string `json:"provider"`
	AccountID string `json:"accountId,omitempty"`
	RunID     string `json:"runId,omitempty"`
	Phase     string `json:"phase,omitempty"`
	Quota
}

// Clone returns a copy of q whose windows share no memory with q.
func (q AccountQuota) Clone() AccountQuota {
	q.Session = q.Session.Clone()
	q.Weekly = q.Weekly.Clone()
	q.Credits = q.Credits.Clone()
	return q
}

// Windows returns the readings the account has, in a stable order.
func (q AccountQuota) Windows() []Quota {
	var out []Quota
	for _, window := range []*Quota{q.Session, q.Weekly, q.Credits} {
		if window != nil {
			out = append(out, *window.Clone())
		}
	}
	return out
}

// SameValue reports whether two readings say the same thing, whenever each
// was taken.
func (q Quota) SameValue(other Quota) bool {
	if (q.UsedPercent == nil) != (other.UsedPercent == nil) || (q.UsedPercent != nil && *q.UsedPercent != *other.UsedPercent) {
		return false
	}
	q.UsedPercent, other.UsedPercent = nil, nil
	q.MeasuredAt, other.MeasuredAt = 0, 0
	return q == other
}

// Clone returns a deep copy of q, including its UsedPercent pointer, or nil
// when q is nil.
func (q *Quota) Clone() *Quota {
	if q == nil {
		return nil
	}
	copy := *q
	if q.UsedPercent != nil {
		used := *q.UsedPercent
		copy.UsedPercent = &used
	}
	return &copy
}
