package quota

import (
	"context"
	"sort"
	"strings"
	"sync"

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
	// history receives every changed reading, and logged holds the last one
	// written for each window. Both are guarded by writeMu.
	history HistoryRepository
	logged  map[accountKey]map[service.QuotaWindow]service.Quota
}

// newAccountReadings creates the reading set and loads saved readings from
// store, trimming their keys and skipping entries without a provider. A nil
// store or a failed load starts it empty.
func newAccountReadings(ctx context.Context, store Repository) *accountReadings {
	readings := &accountReadings{
		values: make(map[accountKey]AccountQuota),
		errors: make(map[accountKey]string),
		store:  store,
		logged: make(map[accountKey]map[service.QuotaWindow]service.Quota),
	}
	readings.history, _ = store.(HistoryRepository)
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

// record stores one window or credit balance that a run reported for a
// provider account, keeping the account's other readings, and persists the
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
	switch quota.Window {
	case service.QuotaWindowSession, service.QuotaWindowWeekly, service.QuotaCredits:
	default:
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
	case service.QuotaCredits:
		current.Credits = quota.Clone()
	}
	r.values[key] = current
	r.saveLocked(ctx)
	r.log(ctx, key, *quota.Clone())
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
	reading := AccountQuota{Provider: key.provider, AccountID: key.account}
	for _, window := range usage.Windows {
		switch window.Window {
		case service.QuotaWindowSession:
			reading.Session = window.Clone()
		case service.QuotaWindowWeekly:
			reading.Weekly = window.Clone()
		case service.QuotaCredits:
			reading.Credits = window.Clone()
		}
	}
	windows := reading.Windows()
	if len(windows) == 0 {
		delete(r.values, key)
	} else {
		r.values[key] = reading
	}
	r.saveLocked(ctx)
	r.log(ctx, key, windows...)
}

// log appends the readings that changed, or were last written a while ago, to
// the history. r.writeMu must be held by the caller. Like the last reading,
// the history is best effort.
func (r *accountReadings) log(ctx context.Context, key accountKey, windows ...service.Quota) {
	if r.history == nil {
		return
	}
	written := r.logged[key]
	if written == nil {
		written = make(map[service.QuotaWindow]service.Quota)
		r.logged[key] = written
	}
	var entries []QuotaReading
	for _, window := range windows {
		last, seen := written[window.Window]
		if seen && last.SameValue(window) && window.MeasuredAt-last.MeasuredAt < historyInterval.Milliseconds() {
			continue
		}
		written[window.Window] = window
		entries = append(entries, QuotaReading{Provider: key.provider, AccountID: key.account, Quota: window})
	}
	if len(entries) > 0 {
		_ = r.history.AppendHistory(ctx, entries)
	}
}

// watchRun remembers what is known about provider's accounts as a run starts.
// The returned function files those readings, and the ones known by then,
// under the run and the account it turned out to use.
func (r *accountReadings) watchRun(provider service.ProviderID, runID string) func(context.Context, string) {
	if r.history == nil {
		return func(context.Context, string) {}
	}
	before := make(map[string]AccountQuota)
	r.mu.RLock()
	for key, reading := range r.values {
		if key.provider == newAccountKey(provider, "").provider {
			before[key.account] = reading.Clone()
		}
	}
	r.mu.RUnlock()
	return func(ctx context.Context, accountID string) {
		key := newAccountKey(provider, accountID)
		r.writeMu.Lock()
		defer r.writeMu.Unlock()
		r.mu.RLock()
		after := r.values[key].Clone()
		r.mu.RUnlock()
		var entries []QuotaReading
		file := func(phase string, windows []service.Quota) {
			for _, window := range windows {
				entries = append(entries, QuotaReading{Provider: key.provider, AccountID: key.account, RunID: runID, Phase: phase, Quota: window})
			}
		}
		file(phaseBefore, before[key.account].Windows())
		file(phaseAfter, after.Windows())
		if len(entries) > 0 {
			_ = r.history.AppendHistory(ctx, entries)
		}
	}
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
func (r *accountReadings) view() []AccountView {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]AccountView, 0, len(r.values)+len(r.errors))
	for key, reading := range r.values {
		out = append(out, AccountView{AccountQuota: reading.Clone(), Error: r.errors[key]})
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
