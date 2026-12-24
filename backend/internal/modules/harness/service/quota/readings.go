package quota

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// accountReadings owns the durable quota snapshot and the transient errors
// that explain failed live reads. It serializes each mutation through its
// synchronous save so an older snapshot is never persisted after a newer one.
type accountReadings struct {
	writeMu sync.Mutex
	mu      sync.RWMutex
	values  map[accountKey]AccountQuota
	active  map[accountKey]map[*harness.QuotaInterval]bool
	errors  map[accountKey]string
	store   Repository
}

// newAccountReadings creates the reading set and loads saved readings from
// store, trimming their keys and skipping entries without a provider. A nil
// store or a failed load starts it empty.
func newAccountReadings(ctx context.Context, store Repository) *accountReadings {
	readings := &accountReadings{
		values: make(map[accountKey]AccountQuota),
		active: make(map[accountKey]map[*harness.QuotaInterval]bool),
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
	reading := AccountQuota{Provider: key.provider, AccountID: key.account, History: r.values[key].History}
	for _, window := range usage.Windows {
		switch window.Window {
		case service.QuotaWindowSession:
			reading.Session = window.Clone()
		case service.QuotaWindowWeekly:
			reading.Weekly = window.Clone()
		}
	}
	if reading.Session == nil && reading.Weekly == nil && len(reading.History) == 0 {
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
func (r *accountReadings) view(history bool, runID string) []AccountView {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]AccountView, 0, len(r.values)+len(r.errors))
	for key, reading := range r.values {
		if !history {
			reading.History = nil
		}
		item := reading.Clone()
		if history {
			matches := item.History[:0]
			for _, span := range item.History {
				if runID != "" && span.RunID != runID {
					continue
				}
				if runID == "" {
					span.RunID = ""
				}
				matches = append(matches, span)
			}
			item.History = matches
		}
		out = append(out, AccountView{AccountQuota: item, Error: r.errors[key]})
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

// watch pairs last-seen readings without starting extra provider processes.
// Every overlapping run is marked, including the first to finish.
func (r *accountReadings) watch(key accountKey, runID string, now func() time.Time) func() {
	r.mu.Lock()
	span := &harness.QuotaInterval{RunID: runID, StartedAt: now().UnixMilli()}
	value := r.values[key]
	span.Session.Before = value.Session.Clone()
	span.Weekly.Before = value.Weekly.Clone()
	if r.active[key] == nil {
		r.active[key] = make(map[*harness.QuotaInterval]bool)
	}
	for other := range r.active[key] {
		other.Concurrent = true
		span.Concurrent = true
	}
	r.active[key][span] = true
	r.mu.Unlock()
	return sync.OnceFunc(func() {
		r.writeMu.Lock()
		defer r.writeMu.Unlock()
		r.mu.Lock()
		delete(r.active[key], span)
		if len(r.active[key]) == 0 {
			delete(r.active, key)
		}
		v := r.values[key]
		if v.Session == nil && v.Weekly == nil {
			r.mu.Unlock()
			return
		}
		span.FinishedAt = now().UnixMilli()
		span.Session.After = v.Session.Clone()
		span.Weekly.After = v.Weekly.Clone()
		for _, w := range []*harness.WindowChange{&span.Session, &span.Weekly} {
			estimateChange(w, span)
		}
		v.History = append(v.History, *span)
		if len(v.History) > historyLimit {
			v.History = v.History[len(v.History)-historyLimit:]
		}
		r.values[key] = v
		r.saveLocked(context.Background())
	})
}

// estimateChange rejects stale readings, overlapping runs and window rollovers.
// A percentage change is measured in points of the same allowance.
func estimateChange(w *harness.WindowChange, span *harness.QuotaInterval) {
	b, a := w.Before, w.After
	switch {
	case span.Concurrent:
		w.Unavailable = "concurrent"
	case b == nil || a == nil:
		w.Unavailable = "missing"
	case b.MeasuredAt <= 0 || b.MeasuredAt > span.StartedAt || span.StartedAt-b.MeasuredAt > RefreshInterval.Milliseconds() ||
		a.MeasuredAt <= b.MeasuredAt || a.MeasuredAt < span.StartedAt || a.MeasuredAt > span.FinishedAt ||
		span.FinishedAt-a.MeasuredAt > RefreshInterval.Milliseconds():
		w.Unavailable = "stale"
	case b.ResetsAt <= 0 || b.ResetsAt != a.ResetsAt || a.ResetsAt <= span.FinishedAt/1000:
		w.Unavailable = "reset_or_unknown"
	default:
		if b.CreditBalance != nil && a.CreditBalance != nil && *b.CreditBalance >= *a.CreditBalance {
			delta := *b.CreditBalance - *a.CreditBalance
			w.EstimatedCredits = &delta
		}
		if b.UsedPercent == nil || a.UsedPercent == nil {
			w.Unavailable = "missing_percent"
			return
		}
		if *a.UsedPercent < *b.UsedPercent || *a.UsedPercent > 100 || *b.UsedPercent < 0 {
			w.Unavailable = "discontinuity"
			return
		}
		points := *a.UsedPercent - *b.UsedPercent
		w.EstimatedPercentPoints = &points
	}
}
