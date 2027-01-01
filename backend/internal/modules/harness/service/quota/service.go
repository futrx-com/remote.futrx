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

	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/storage"
)

// Repository persists readings across restarts.
type Repository interface {
	Load(ctx context.Context) ([]AccountQuota, error)
	Save(ctx context.Context, readings []AccountQuota) error
}

var _ Repository = (*storage.QuotaStore)(nil)

// Service composes the durable account readings with their live refresh
// lifecycle. Each collaborator owns its own synchronization.
type Service struct {
	readings  *accountReadings
	refresher *planUsageRefresher
	audit     coreaudit.Recorder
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
		audit:    coreaudit.Nop{},
		refresher: newPlanUsageRefresher(
			readings,
			readers,
			readTimeout,
			now,
		),
	}
}

// WithAudit records every limit reset someone uses in recorder's audit log,
// and returns s. Call it before serving requests.
func (s *Service) WithAudit(recorder coreaudit.Recorder) *Service {
	s.audit = recorder
	return s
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
	s.refresher.refresh(ctx, RefreshInterval)
}

// RefreshResets is Refresh for the background check for new limit resets,
// which accepts an answer up to ResetCheckInterval old.
func (s *Service) RefreshResets(ctx context.Context) {
	if s == nil {
		return
	}
	s.refresher.refresh(ctx, ResetCheckInterval)
}

// Resets lists the unexpired limit resets of every account whose provider
// reports them, by provider and then account. An account with none left is
// listed with zero available.
func (s *Service) Resets() []AccountResets {
	if s == nil {
		return []AccountResets{}
	}
	return s.readings.resets(s.refresher.now())
}

// UseReset uses one limit reset of the provider account, an empty accountID
// being the host login, and files the plan the provider then reports. Once
// the provider is asked, the attempt finishes even if ctx ends, since a reset
// cannot be taken back. The caller checks that the user may manage accounts.
func (s *Service) UseReset(
	ctx context.Context,
	provider service.ProviderID,
	accountID string,
	request service.LimitResetRequest,
) (service.LimitResetOutcome, error) {
	if s == nil {
		return "", service.ErrLimitResetsUnsupported
	}
	resetter := s.refresher.resetter(provider)
	if resetter == nil {
		return "", service.ErrLimitResetsUnsupported
	}
	var result service.LimitResetResult
	var err error
	waitErr := s.refresher.exclusive(ctx, func() {
		ctx := context.WithoutCancel(ctx)
		result, err = resetter.UseLimitReset(ctx, accountID, request)
		if result.Usage != nil {
			s.readings.replace(ctx, provider, *result.Usage)
		}
		target := coreaudit.Target{Type: coreaudit.TargetAgent, ID: string(provider), Name: string(provider)}
		s.audit.Record(ctx, coreaudit.Result(coreaudit.ActionSettingsAgentLimitReset, target,
			coreaudit.Meta{"accountId": accountID, "outcome": string(result.Outcome)}, err))
	})
	if waitErr != nil {
		return "", waitErr
	}
	return result.Outcome, err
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
