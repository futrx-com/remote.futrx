package service

import (
	"context"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
)

// Subscription quota, as the agent CLIs report it.
//
// This is the operator's *plan* allowance — the rolling window a Claude Max or
// ChatGPT subscription resets on — and it is a different number from anything
// the platform can compute itself. The usage ledger knows what this platform
// spent; the plan is spent from everywhere the operator works, including their
// laptop, so only the vendor can say how much is left.
//
// Provider integrations expose it through their native protocols:
//
//   - claude emits a top-level {"type":"rate_limit_event"} line carrying one
//     window at a time — "five_hour" or "seven_day" — with an absolute reset
//     time and a status.
//   - codex app-server describes primary and secondary rate-limit windows,
//     including percentage used, reset time, and window length.
//
// A plan belongs to one provider account. Claude and Codex keep several saved
// subscription accounts and a chat may pin any of them, so the adapter stamps
// the account a run used on its events (Event.AccountID) and each window is
// filed under the account that reported it, not under the provider as a
// whole.
//
// The normalized value is a last-seen observation, not a live counter.
// Anything built on it must say when it was measured rather than implying it
// is current.

// QuotaWindow names a rolling allowance, harness.QuotaWindow.
type QuotaWindow = harness.QuotaWindow

// Quota is one window's state at one moment, harness.Quota. It lives in the
// module root because storage writes it.
type Quota = harness.Quota

// PlanLimits is one login's answer about its plan: the windows in effect, and
// the resets saved up on it, nil when the CLI does not report them.
type PlanLimits struct {
	Windows []Quota
	Resets  *LimitResets
}

// PlanUsageReader is an optional provider capability: asking the vendor for
// every account's plan limits on demand, the way the CLI's own usage screen
// does, instead of waiting for a run to mention them.
type PlanUsageReader interface {
	ID() ProviderID
	ReadPlanUsage(ctx context.Context) []AccountPlanUsage
}

// AccountPlanUsage is what the vendor said about one account's plan just now.
// AccountID is the saved account, or empty for the provider's host login.
// Windows replaces the account's last reading, so a window it leaves out is
// not in effect. Err says why the vendor could not be asked.
type AccountPlanUsage struct {
	AccountID string
	Windows   []Quota
	Resets    *LimitResets
	Err       error
}
