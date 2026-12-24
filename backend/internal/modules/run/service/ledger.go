package service

import (
	"context"
	crand "crypto/rand"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// meter forwards what runs spend to the usage ledger and the provider plan
// windows they report to the quota recorder. Either recorder may be nil.
type meter struct {
	usage UsageRecorder
	quota QuotaRecorder
}

// quotaWatcher optionally captures the account readings around a turn.
type quotaWatcher interface {
	Watch(context.Context, harnessservice.ProviderID, string, string, bool) func()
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
// It is separate from usage accounting because the two measure different things:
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

// handoffUsage stores compaction as separate work under the receiving turn.
// Its model and account belong to the giver.
func (m meter) handoffUsage(emit func(ChatEvent)) HandoffUsage {
	return func(ctx context.Context, src chat.NativeSource) func(harnessservice.Event) {
		id := newLedgerRunID()
		return func(e harnessservice.Event) {
			m.recordQuota(ctx, e)
			status := "succeeded"
			switch e.Type {
			case harnessservice.EventRunCompleted:
			case harnessservice.EventRunFailed:
				status = "failed"
			case harnessservice.EventRunInterrupted:
				status = "interrupted"
			default:
				return
			}
			if e.T == 0 {
				e.T = time.Now().UnixMilli()
			}
			emit(ChatEvent{Type: "usage_component", Subtype: "compaction", ID: id, T: e.T, Provider: src.Provider,
				AccountID: src.AccountID, Model: src.Model, Status: status, Usage: e.Usage})
		}
	}
}
