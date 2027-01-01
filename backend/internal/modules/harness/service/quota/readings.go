package quota

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// accountReadings owns the durable quota snapshot and the transient errors
// that explain failed live reads. It serializes each mutation through its
// synchronous save so an older snapshot is never persisted after a newer one.
type accountReadings struct {
	writeMu sync.Mutex
	mu      sync.RWMutex
	values  map[accountKey]AccountQuota
	errors  map[accountKey]string
	store   Repository
}

// newAccountReadings creates the reading set and loads saved readings from
// store, trimming their keys and skipping entries without a provider. A nil
// store or a failed load starts it empty.
func newAccountReadings(ctx context.Context, store Repository) *accountReadings {
	readings := &accountReadings{
		values: make(map[accountKey]AccountQuota),
		errors: make(map[accountKey]string),
		store:  store,
	}
	if store == nil {
		return readings
	}
	loaded, err := store.Load(ctx)
	if err != nil {
		return readings
	}
	for _, reading := range loaded {
		reading.Provider = strings.TrimSpace(reading.Provider)
		reading.AccountID = strings.TrimSpace(reading.AccountID)
		if reading.Provider == "" {
			continue
		}
		readings.values[keyOf(reading)] = reading.Clone()
	}
	return readings
}

// record stores one session or weekly window that a run reported for a
// provider account, keeping the account's other window, and persists the
// snapshot (save errors are ignored). Readings with an empty provider or
// another window kind are dropped.
func (r *accountReadings) record(
	ctx context.Context,
	provider service.ProviderID,
	accountID string,
	quota service.Quota,
) {
	key := newAccountKey(provider, accountID)
	if key.provider == "" {
		return
	}
	if quota.Window != service.QuotaWindowSession && quota.Window != service.QuotaWindowWeekly {
		return
	}

	r.writeMu.Lock()
	defer r.writeMu.Unlock()

	r.mu.Lock()
	current := r.values[key]
	current.Provider = key.provider
	current.AccountID = key.account
	switch quota.Window {
	case service.QuotaWindowSession:
		current.Session = quota.Clone()
	case service.QuotaWindowWeekly:
		current.Weekly = quota.Clone()
	}
	r.values[key] = current
	r.saveLocked(ctx)
}

// replace files one account's live answer. Its windows replace the last
// reading, because the vendor has just said which windows are in effect. A
// failed read keeps the last windows and records why.
func (r *accountReadings) replace(
	ctx context.Context,
	provider service.ProviderID,
	usage service.AccountPlanUsage,
) {
	key := newAccountKey(provider, usage.AccountID)
	if key.provider == "" {
		return
	}

	r.writeMu.Lock()
	defer r.writeMu.Unlock()

	r.mu.Lock()
	if usage.Err != nil {
		r.errors[key] = readErrorText(usage.Err)
		r.mu.Unlock()
		return
	}
	delete(r.errors, key)
	reading := AccountQuota{Provider: key.provider, AccountID: key.account, Resets: usage.Resets.Clone()}
	for _, window := range usage.Windows {
		switch window.Window {
		case service.QuotaWindowSession:
			reading.Session = window.Clone()
		case service.QuotaWindowWeekly:
			reading.Weekly = window.Clone()
		}
	}
	if reading.Session == nil && reading.Weekly == nil && reading.Resets == nil {
		delete(r.values, key)
	} else {
		r.values[key] = reading
	}
	r.saveLocked(ctx)
}

// saveLocked releases r.mu, then persists a snapshot taken while it was held.
// r.mu and r.writeMu must be held by the caller.
func (r *accountReadings) saveLocked(ctx context.Context) {
	if r.store == nil {
		r.mu.Unlock()
		return
	}
	snapshot := r.snapshotLocked()
	r.mu.Unlock()
	_ = r.store.Save(ctx, snapshot)
}

// view returns a copy of every account that has a reading or a failed live
// read, each with its last read error, sorted by provider and then account.
// It leaves out the resets, which only administrators see (resets).
func (r *accountReadings) view() []AccountView {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]AccountView, 0, len(r.values)+len(r.errors))
	for key, reading := range r.values {
		if reading.Session == nil && reading.Weekly == nil && r.errors[key] == "" {
			continue
		}
		reading = reading.Clone()
		reading.Resets = nil
		out = append(out, AccountView{AccountQuota: reading, Error: r.errors[key]})
	}
	for key, message := range r.errors {
		if _, ok := r.values[key]; !ok {
			out = append(out, AccountView{
				AccountQuota: AccountQuota{Provider: key.provider, AccountID: key.account},
				Error:        message,
			})
		}
	}
	sortAccountViews(out)
	return out
}

// resets returns the resets of every account whose last reading mentions
// them, without those expired by now, sorted by provider and then account.
func (r *accountReadings) resets(now time.Time) []AccountResets {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := []AccountResets{}
	for _, reading := range r.snapshotLocked() {
		if resets := reading.Resets.Unexpired(now.Unix()); resets != nil {
			out = append(out, AccountResets{Provider: reading.Provider, AccountID: reading.AccountID, LimitResets: *resets})
		}
	}
	return out
}

// snapshotLocked copies every reading, so the repository never shares windows
// with the in-memory owner. r.mu must be held by the caller.
func (r *accountReadings) snapshotLocked() []AccountQuota {
	out := make([]AccountQuota, 0, len(r.values))
	for _, reading := range r.values {
		out = append(out, reading.Clone())
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Provider != out[j].Provider {
			return out[i].Provider < out[j].Provider
		}
		return out[i].AccountID < out[j].AccountID
	})
	return out
}

// sortAccountViews sorts views in place by provider and then account ID.
func sortAccountViews(views []AccountView) {
	sort.Slice(views, func(i, j int) bool {
		if views[i].Provider != views[j].Provider {
			return views[i].Provider < views[j].Provider
		}
		return views[i].AccountID < views[j].AccountID
	})
}

// newAccountKey builds the accountKey for a provider account, trimming
// whitespace from both parts.
func newAccountKey(provider service.ProviderID, accountID string) accountKey {
	return accountKey{
		provider: strings.TrimSpace(string(provider)),
		account:  strings.TrimSpace(accountID),
	}
}

// readErrorText keeps a provider error to one bounded line.
func readErrorText(err error) string {
	message := strings.Join(strings.Fields(err.Error()), " ")
	if runes := []rune(message); len(runes) > readErrorLimit {
		message = string(runes[:readErrorLimit]) + "…"
	}
	return message
}
