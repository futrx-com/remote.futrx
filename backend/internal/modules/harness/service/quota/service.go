// Package quota remembers the last subscription-quota reading each provider
// account reports, so the dashboard can show how much of each plan is left.
//
// Readings arrive two ways. Runs report the windows the CLIs mention while
// they work, and Refresh asks every provider that can read plan limits on
// demand, the way Claude Code's /usage and Codex's /status do. Three
// consequences shape this service:
//
//   - A reading is a snapshot, not a live figure. Every reading carries when
//     it was taken and the UI is expected to say so; a stale number presented
//     as current is worse than an empty card, because an operator would plan
//     around it.
//   - An account nobody has read has no reading at all, and that is not an
//     error. It is the honest state, and it is different from "0% used".
//   - A plan belongs to a provider account, not to the provider. Claude and
//     Codex keep several saved accounts and a chat may pin any of them, so
//     each account's windows are kept apart. Which saved accounts still exist
//     is the account service's answer; readings are only keyed by account ID.
//
// It is also not the usage ledger. The ledger knows what this platform spent;
// the plan is spent from everywhere the operator works. Only the vendor knows
// the total, and these readings are the vendor talking.
package quota

import (
	"context"
	"fmt"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/storage"
)

// Repository persists readings across restarts.
type Repository interface {
	Load(ctx context.Context) ([]AccountQuota, error)
	Save(ctx context.Context, readings []AccountQuota) error
}

var (
	_ Repository        = (*storage.QuotaStore)(nil)
	_ HistoryRepository = (*storage.QuotaStore)(nil)
)

// Service composes the durable account readings with their live refresh
// lifecycle. Each collaborator owns its own synchronization.
type Service struct {
	readings  *accountReadings
	refresher *planUsageRefresher
}

// Open loads the readings saved in dataDir and returns a Service that keeps
// them there, asking readers for live plan limits as New does.
func Open(ctx context.Context, dataDir string, readers ...service.PlanUsageReader) (*Service, error) {
	store, err := storage.NewQuotaStore(dataDir)
	if err != nil {
		return nil, fmt.Errorf("open agent quota: %w", err)
	}
	return New(ctx, store, readers...), nil
}

// New loads saved readings from store and asks readers for live plan limits
// whenever Refresh finds the last answer out of date.
func New(ctx context.Context, store Repository, readers ...service.PlanUsageReader) *Service {
	return NewWithClock(ctx, store, time.Now, readers...)
}

// NewWithClock is New with now as the clock Refresh uses to decide whether
// the last answer is older than RefreshInterval. It exists so tests can move
// time forward without waiting; production code calls New, which uses the
// wall clock.
func NewWithClock(ctx context.Context, store Repository, now func() time.Time, readers ...service.PlanUsageReader) *Service {
	readings := newAccountReadings(ctx, store)
	return &Service{
		readings: readings,
		refresher: newPlanUsageRefresher(
			readings,
			readers,
			RefreshInterval,
			readTimeout,
			now,
		),
	}
}

// Record files one reading against the provider account that reported it. An
// empty accountID stands for the provider's host login.
//
// Persisting is synchronous but best effort. Losing the last reading of a
// window costs a stale dashboard until the next observation, while failing a
// turn over it would cost the operator their actual work.
func (s *Service) Record(ctx context.Context, provider service.ProviderID, accountID string, quota service.Quota) {
	if s == nil {
		return
	}
	s.readings.record(ctx, provider, accountID, quota)
}

// Refresh asks every provider that can read plan limits on demand for each
// account's current windows. An answer stays current for the refresh
// interval, and callers within it, or while a read is running, share it.
// The read belongs to no single caller: it continues, bounded by the read
// timeout, after a caller whose ctx ends stops waiting for it.
func (s *Service) Refresh(ctx context.Context) {
	if s == nil {
		return
	}
	s.refresher.refresh(ctx)
}

// WatchRun files the readings known when a run starts and ends under runID.
// Call the returned function when the run ends, with the account it used. It
// starts no provider read, so each reading says when it was measured. The
// plan is shared with every other run and device using the account, so the
// difference between them is not what the run consumed.
func (s *Service) WatchRun(provider service.ProviderID, runID string) func(ctx context.Context, accountID string) {
	if s == nil {
		return func(context.Context, string) {}
	}
	return s.readings.watchRun(provider, runID)
}

// History returns a page of past readings of the accounts allowed accepts,
// newest first. It reads what was stored and asks no provider.
func (s *Service) History(ctx context.Context, query HistoryQuery, allowed AccountFilter) (HistoryPage, error) {
	if s == nil || s.readings.history == nil {
		return HistoryPage{Readings: []QuotaReading{}}, nil
	}
	query, offset, err := query.normalized(s.refresher.now())
	if err != nil {
		return HistoryPage{}, err
	}
	return query.page(ctx, s.readings.history, offset, allowed)
}

// View lists every account with a reading or a failed read, by provider and
// then account, in a stable order so the card does not reshuffle between
// polls.
func (s *Service) View() []AccountView {
	if s == nil {
		return nil
	}
	return s.readings.view()
}
