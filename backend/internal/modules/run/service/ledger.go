package service

import (
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usage"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/modules/usage/service"
)

// meter forwards what runs spend to the usage ledger and the provider plan
// windows they report to the quota recorder. Either recorder may be nil.
type meter struct {
	usage UsageRecorder
	quota QuotaRecorder
}

// ledgerRun is the run-scoped context a usage entry needs, captured once per
// prompt.
type ledgerRun struct {
	runID                string
	parentRunID          string
	accountID            string
	chatID               chat.ID
	projectID            string
	userEmail            string
	model                string
	applicationID        string
	applicationRequestID string
}

// runAccount follows one run's events to its single usage entry: what the
// provider last reported, and how the run ended.
type runAccount struct {
	meter       meter
	run         ledgerRun
	provider    harnessservice.ProviderID
	usage       json.RawMessage
	interrupted bool
	recorded    bool
}

// newLedgerRunID identifies one prompt run across the events it produces.
func newLedgerRunID() string {
	var raw [8]byte
	if _, err := crand.Read(raw[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(raw[:])
}

// recordQuota files a subscription window the CLI mentioned mid-run under the
// provider account the run used.
//
// It is separate from recordRun because the two measure different things:
// the ledger counts what this platform spent, and this is the vendor saying
// how much of the account's plan is left across everywhere it is used.
func (m meter) recordQuota(ctx context.Context, ev harnessservice.Event) {
	if m.quota == nil || ev.Type != harnessservice.EventQuotaUpdated || ev.Quota == nil {
		return
	}
	// A cancelled prompt must not throw away a reading that arrived before the
	// cancel: the window is real whether or not the turn finished.
	m.quota.Record(context.WithoutCancel(ctx), ev.Provider, ev.AccountID, *ev.Quota)
}

// recordRun writes one entry to the usage ledger: how the run ended at at,
// and the usage its provider reported, if any.
func (m meter) recordRun(ctx context.Context, ledger ledgerRun, provider harnessservice.ProviderID, at int64, status string, usage json.RawMessage) {
	if m.usage == nil {
		return
	}
	if at == 0 {
		at = time.Now().UnixMilli()
	}
	// The turn is over, so a cancelled request context must not stop the
	// ledger write that describes it.
	m.usage.RecordRun(context.WithoutCancel(ctx), usageservice.RunEvent{
		At:                   at,
		ChatID:               string(ledger.chatID),
		ProjectID:            ledger.projectID,
		RunID:                ledger.runID,
		ParentRunID:          ledger.parentRunID,
		Status:               status,
		AccountID:            ledger.accountID,
		UserEmail:            ledger.userEmail,
		ApplicationID:        ledger.applicationID,
		ApplicationRequestID: ledger.applicationRequestID,
		Provider:             string(provider),
		Model:                ledger.model,
		Usage:                usage,
	})
}

// handoffUsage accounts a native compaction's inference as its own run, with
// the giver's account and model, under the run that needed it.
func (m meter) handoffUsage(ledger ledgerRun) HandoffUsage {
	return func(ctx context.Context, src chat.NativeSource) func(harnessservice.Event) {
		ledger.parentRunID, ledger.runID = ledger.runID, newLedgerRunID()
		ledger.accountID, ledger.model = src.AccountID, src.Model
		return func(event harnessservice.Event) {
			m.recordQuota(ctx, event)
			if event.Type == harnessservice.EventRunCompleted {
				m.recordRun(ctx, ledger, event.Provider, event.T, usage.StatusSucceeded, event.Usage)
			}
		}
	}
}

// begin forgets what an earlier attempt of the run reported.
func (a *runAccount) begin() {
	a.usage, a.interrupted = nil, false
}

// observe takes one provider event. Usage reports are totals of the run so
// far, so the last one replaces the others, and the completion records the
// run.
func (a *runAccount) observe(ctx context.Context, ev harnessservice.Event) {
	if ev.AccountID != "" {
		a.run.accountID = ev.AccountID
	}
	switch ev.Type {
	case harnessservice.EventUsageUpdated, harnessservice.EventRunFailed:
	case harnessservice.EventRunInterrupted:
		a.interrupted = true
	case harnessservice.EventRunCompleted:
		if a.recorded {
			return
		}
		a.recorded = true
		status := usage.StatusSucceeded
		if ev.Status == usage.StatusFailed {
			status = usage.StatusFailed
		}
		a.meter.recordRun(ctx, a.run, ev.Provider, ev.T, status, ev.Usage)
		return
	default:
		return
	}
	if len(ev.Usage) > 0 {
		a.usage = ev.Usage
	}
}

// finish records a run that ended without a completion. The chat keeps no
// other trace of what such a run spent, so finish first emits a usage event
// with its status, which a ledger rebuild reads like a completion.
func (a *runAccount) finish(ctx context.Context, emit func(ChatEvent)) {
	if a.recorded {
		return
	}
	a.recorded = true
	status := usage.StatusFailed
	if a.interrupted || ctx.Err() != nil {
		status = usage.StatusInterrupted
	}
	now := time.Now().UnixMilli()
	emit(ChatEvent{
		T: now, Type: "usage_update", Status: status, Usage: a.usage,
		Provider: chat.Provider(a.provider), AccountID: a.run.accountID, Model: a.run.model,
	})
	a.meter.recordRun(ctx, a.run, a.provider, now, status, a.usage)
}
