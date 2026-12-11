package service

import (
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"strconv"
	"time"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	usageservice "github.com/futrx-com/remote.futrx.com/internal/features/usage/service"
	servicechat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
)

// meter forwards what runs spend to the usage ledger and the provider plan
// windows they report to the quota recorder. Either recorder may be nil.
type meter struct {
	usage UsageRecorder
	quota QuotaRecorder
}

// ledgerRun is the run-scoped context a usage entry needs. It is captured
// once per prompt so the per-event hook stays allocation free.
type ledgerRun struct {
	runID                string
	chatID               servicechat.ID
	projectID            string
	userEmail            string
	model                string
	applicationID        string
	applicationRequestID string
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
// It is separate from recordRunUsage because the two measure different things:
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

// recordRunUsage forwards a finished turn to the usage ledger. Only completed
// runs are recorded: a failed turn's token counts are not persisted in the
// chat event log, so counting them here would make the ledger impossible to
// rebuild from disk.
func (m meter) recordRunUsage(ctx context.Context, ledger ledgerRun, ev harnessservice.Event) {
	if m.usage == nil || ev.Type != harnessservice.EventRunCompleted {
		return
	}
	at := ev.T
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
		UserEmail:            ledger.userEmail,
		ApplicationID:        ledger.applicationID,
		ApplicationRequestID: ledger.applicationRequestID,
		Provider:             string(ev.Provider),
		Model:                ledger.model,
		Usage:                ev.Usage,
	})
}

// handoffUsage accounts a native compaction's inference as its own run of
// the same turn, with the giver's model.
func (m meter) handoffUsage(ledger ledgerRun) HandoffUsage {
	return func(ctx context.Context, src servicechat.NativeSource) func(harnessservice.Event) {
		ledger.runID, ledger.model = newLedgerRunID(), src.Model
		return func(event harnessservice.Event) { m.recordQuota(ctx, event); m.recordRunUsage(ctx, ledger, event) }
	}
}
