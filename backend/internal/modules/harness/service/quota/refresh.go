package quota

import (
	"context"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// planUsageRefresher owns provider fan-out, freshness, and sharing one
// in-flight refresh between callers. Account snapshot ownership remains in
// accountReadings.
type planUsageRefresher struct {
	readings        *accountReadings
	readers         []service.PlanUsageReader
	refreshInterval time.Duration
	readTimeout     time.Duration
	now             func() time.Time

	mu          sync.Mutex
	refreshedAt time.Time
	// refreshing is closed when the running read, or the change that holds
	// reads back, finishes. It is nil while neither runs.
	refreshing chan struct{}
}

// newPlanUsageRefresher returns a refresher that files the readers' answers
// into readings, treats an answer as fresh for refreshInterval, bounds each
// read by readTimeout, and uses now as its clock.
func newPlanUsageRefresher(
	readings *accountReadings,
	readers []service.PlanUsageReader,
	refreshInterval time.Duration,
	readTimeout time.Duration,
	now func() time.Time,
) *planUsageRefresher {
	return &planUsageRefresher{
		readings:        readings,
		readers:         readers,
		refreshInterval: refreshInterval,
		readTimeout:     readTimeout,
		now:             now,
	}
}

// refresh starts a read of every reader unless one is already running or the
// last one finished within the refresh interval, then blocks until the running
// read finishes or ctx ends. The read continues in the background after ctx
// ends. With no readers, or a fresh answer, it returns at once.
func (r *planUsageRefresher) refresh(ctx context.Context) {
	if len(r.readers) == 0 {
		return
	}
	r.mu.Lock()
	done := r.refreshing
	if done == nil {
		if !r.refreshedAt.IsZero() && r.now().Sub(r.refreshedAt) < r.refreshInterval {
			r.mu.Unlock()
			return
		}
		done = make(chan struct{})
		r.refreshing = done
		go r.readAll(done)
	}
	r.mu.Unlock()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// resetter returns provider's reader when it can use limit resets, or nil.
func (r *planUsageRefresher) resetter(provider service.ProviderID) service.LimitResetter {
	for _, reader := range r.readers {
		if resetter, ok := reader.(service.LimitResetter); ok && reader.ID() == provider {
			return resetter
		}
	}
	return nil
}

// exclusive runs change while no read of the providers runs, and holds new
// reads back until it returns, so a reading taken before the change is never
// filed after it. It returns ctx's error, without running change, when ctx
// ends first.
func (r *planUsageRefresher) exclusive(ctx context.Context, change func()) error {
	for {
		r.mu.Lock()
		running := r.refreshing
		if running == nil {
			done := make(chan struct{})
			r.refreshing = done
			r.mu.Unlock()
			defer func() {
				r.mu.Lock()
				r.refreshing = nil
				r.mu.Unlock()
				close(done)
			}()
			change()
			return nil
		}
		r.mu.Unlock()
		select {
		case <-running:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// readAll asks every reader at once and files each account's answer.
func (r *planUsageRefresher) readAll(done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), r.readTimeout)
	defer cancel()
	var readers sync.WaitGroup
	for _, reader := range r.readers {
		readers.Add(1)
		go func() {
			defer readers.Done()
			for _, usage := range reader.ReadPlanUsage(ctx) {
				r.readings.replace(context.WithoutCancel(ctx), reader.ID(), usage)
			}
		}()
	}
	readers.Wait()

	r.mu.Lock()
	r.refreshedAt = r.now()
	r.refreshing = nil
	r.mu.Unlock()
	close(done)
}
