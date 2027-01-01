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
	// Resets is the usage-limit resets saved up on the plan, or nil when the
	// provider did not say.
	Resets *LimitResets `json:"resets,omitempty"`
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
	// MeasuredAt is when this platform saw it, in Unix milliseconds. It is
	// the honest half of the reading: the rest is a snapshot from whenever
	// the last run happened.
	MeasuredAt int64 `json:"measuredAt"`
}

// Clone returns a copy of q whose windows and resets share no memory with q.
func (q AccountQuota) Clone() AccountQuota {
	q.Session = q.Session.Clone()
	q.Weekly = q.Weekly.Clone()
	q.Resets = q.Resets.Clone()
	return q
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
