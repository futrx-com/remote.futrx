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
	Session *Quota          `json:"session,omitempty"`
	Weekly  *Quota          `json:"weekly,omitempty"`
	History []QuotaInterval `json:"history,omitempty"`
}

// QuotaWindow names a rolling allowance. The two CLIs use different vocabulary
// for the same two shapes, and this is the platform's.
type QuotaWindow string

// Quota is one window's state at one moment.
type Quota struct {
	Window        QuotaWindow `json:"window"`
	CreditBalance *float64    `json:"creditBalance,omitempty"`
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

// QuotaInterval compares two account observations around a local run.
// Even an isolated run can overlap usage from a different machine.
type QuotaInterval struct {
	EstimatedSubscriptionUSD *float64     `json:"estimatedSubscriptionUsd,omitempty"`
	RunID                    string       `json:"runId,omitempty"`
	StartedAt                int64        `json:"startedAt"`
	FinishedAt               int64        `json:"finishedAt"`
	Concurrent               bool         `json:"concurrent"`
	Session                  WindowChange `json:"session"`
	Weekly                   WindowChange `json:"weekly"`
}

// WindowChange keeps raw observations alongside a conservative estimate.
type WindowChange struct {
	Before                 *Quota   `json:"before,omitempty"`
	After                  *Quota   `json:"after,omitempty"`
	EstimatedPercentPoints *float64 `json:"estimatedPercentPoints,omitempty"`
	EstimatedCredits       *float64 `json:"estimatedCredits,omitempty"`
	Unavailable            string   `json:"unavailable,omitempty"`
}

// AllocateWeeklyBudget estimates a share of the caller's weekly plan cost.
// Use one window only because both allowances cover the same activity.
func (q *QuotaInterval) AllocateWeeklyBudget(budget float64) {
	if points := q.Weekly.EstimatedPercentPoints; points != nil {
		estimate := budget * (*points / 100)
		q.EstimatedSubscriptionUSD = &estimate
	}
}

// clone copies both observations and the optional derived measurements.
func (w WindowChange) clone() WindowChange {
	w.Before, w.After = w.Before.Clone(), w.After.Clone()
	w.EstimatedPercentPoints = copyNumber(w.EstimatedPercentPoints)
	w.EstimatedCredits = copyNumber(w.EstimatedCredits)
	return w
}

// copyNumber preserves a missing reading.
func copyNumber(v *float64) *float64 {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}

// Clone returns a copy of q whose Session and Weekly windows share no memory
// with q.
func (q AccountQuota) Clone() AccountQuota {
	q.Session = q.Session.Clone()
	q.Weekly = q.Weekly.Clone()
	if q.History != nil {
		q.History = append([]QuotaInterval(nil), q.History...)
		for i, h := range q.History {
			q.History[i].EstimatedSubscriptionUSD = copyNumber(h.EstimatedSubscriptionUSD)
			q.History[i].Session = h.Session.clone()
			q.History[i].Weekly = h.Weekly.clone()
		}
	}
	return q
}

// Clone returns a deep copy of q, including its UsedPercent pointer, or nil
// when q is nil.
func (q *Quota) Clone() *Quota {
	if q == nil {
		return nil
	}
	copy := *q
	copy.UsedPercent = copyNumber(q.UsedPercent)
	copy.CreditBalance = copyNumber(q.CreditBalance)
	return &copy
}
