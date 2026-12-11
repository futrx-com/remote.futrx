package tests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
)

// memoryTelemetryStore stands in for storage.TelemetryStore.
type memoryTelemetryStore struct {
	mu       sync.Mutex
	id       string
	idErr    error
	attempt  service.ReportAttempt
	found    bool
	lastErr  error
	saveErr  error
	attempts []service.ReportAttempt
}

func (s *memoryTelemetryStore) InstallationID() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.id, s.idErr
}

func (s *memoryTelemetryStore) LastAttempt() (service.ReportAttempt, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.attempt, s.found, s.lastErr
}

func (s *memoryTelemetryStore) SaveAttempt(attempt service.ReportAttempt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.saveErr != nil {
		return s.saveErr
	}
	s.attempt, s.found = attempt, true
	s.attempts = append(s.attempts, attempt)
	return nil
}

// recordingReporter stands in for integration/versiontelemetry. It answers
// with errs in turn, then succeeds, and signals calls after each report.
type recordingReporter struct {
	mu      sync.Mutex
	reports []service.VersionReport
	errs    []error
	calls   chan struct{}
}

func newRecordingReporter(errs ...error) *recordingReporter {
	return &recordingReporter{errs: errs, calls: make(chan struct{}, 16)}
}

func (r *recordingReporter) ReportVersion(_ context.Context, report service.VersionReport) error {
	r.mu.Lock()
	r.reports = append(r.reports, report)
	var err error
	if len(r.errs) > 0 {
		err, r.errs = r.errs[0], r.errs[1:]
	}
	r.mu.Unlock()
	r.calls <- struct{}{}
	return err
}

// versions lists the reported versions in order.
func (r *recordingReporter) versions() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var versions []string
	for _, report := range r.reports {
		versions = append(versions, report.Version)
	}
	return versions
}

// telemetryClock is a clock the test moves by hand. Each wait reports its
// interval on waits and returns once the test advances, or false once the
// loop's context ends, which it reports on stopped.
type telemetryClock struct {
	mu      sync.Mutex
	at      time.Time
	waits   chan time.Duration
	advance chan struct{}
	stopped chan struct{}
}

func newTelemetryClock(at time.Time) *telemetryClock {
	return &telemetryClock{
		at:      at,
		waits:   make(chan time.Duration, 16),
		advance: make(chan struct{}, 16),
		stopped: make(chan struct{}, 16),
	}
}

func (c *telemetryClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *telemetryClock) set(at time.Time) {
	c.mu.Lock()
	c.at = at
	c.mu.Unlock()
}

func (c *telemetryClock) wait(ctx context.Context, interval time.Duration) bool {
	c.waits <- interval
	select {
	case <-ctx.Done():
		c.stopped <- struct{}{}
		return false
	case <-c.advance:
		return true
	}
}

// option runs the service's telemetry on this clock.
func (c *telemetryClock) option() service.Option {
	return service.WithTelemetryClock(c.now, c.wait)
}

// newTelemetryService builds the service for version telemetry alone.
func newTelemetryService(version string, store service.TelemetryStore, reporter service.TelemetryReporter, options ...service.Option) *service.Service {
	return service.New(service.Config{Version: version}, nil, nil, nil, nil, store, reporter, options...)
}

// receive waits for one value on ch.
func receive[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

// expectNone fails if ch receives anything for a short while.
func expectNone[T any](t *testing.T, ch <-chan T, what string) {
	t.Helper()
	select {
	case <-ch:
		t.Fatalf("unexpected %s", what)
	case <-time.After(30 * time.Millisecond):
	}
}

// runOnce starts the loop at the clock's time and stops it after its first
// pass, returning the interval it then waited.
func runOnce(t *testing.T, svc *service.Service, clock *telemetryClock) time.Duration {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.StartTelemetry(ctx)
	interval := receive(t, clock.waits, "the loop to wait")
	cancel()
	receive(t, clock.stopped, "the loop to stop")
	return interval
}

func TestTelemetryReportsAtOnceThenWeeklyAfterFailureAndSuccess(t *testing.T) {
	store := &memoryTelemetryStore{id: "installation-id"}
	reporter := newRecordingReporter(errors.New("telemetry unavailable"))
	start := time.Date(2026, time.September, 27, 12, 0, 0, 0, time.UTC)
	clock := newTelemetryClock(start)
	svc := newTelemetryService("42989fe", store, reporter, clock.option())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	svc.StartTelemetry(ctx)
	receive(t, reporter.calls, "the first report")
	// The failed report is not retried early: the loop waits a full week.
	if got := receive(t, clock.waits, "the first wait"); got != server.VersionReportInterval {
		t.Fatalf("after a failed report the loop waits %s, want %s", got, server.VersionReportInterval)
	}
	clock.set(start.Add(server.VersionReportInterval))
	clock.advance <- struct{}{}
	receive(t, reporter.calls, "the weekly report")
	if got := receive(t, clock.waits, "the second wait"); got != server.VersionReportInterval {
		t.Fatalf("after a report the loop waits %s, want %s", got, server.VersionReportInterval)
	}
	cancel()
	receive(t, clock.stopped, "the loop to stop")

	reporter.mu.Lock()
	defer reporter.mu.Unlock()
	if len(reporter.reports) != 2 {
		t.Fatalf("reports = %v, want two", reporter.reports)
	}
	for _, report := range reporter.reports {
		if report != (service.VersionReport{InstallationID: "installation-id", Version: "42989fe"}) {
			t.Fatalf("report = %+v", report)
		}
	}
	want := []service.ReportAttempt{
		{Version: "42989fe", At: start},
		{Version: "42989fe", At: start.Add(server.VersionReportInterval)},
	}
	if len(store.attempts) != 2 || store.attempts[0] != want[0] || store.attempts[1] != want[1] {
		t.Fatalf("attempts = %+v, want %+v", store.attempts, want)
	}
}

func TestTelemetryIsWeeklyAcrossRestartsAndImmediateForNewVersion(t *testing.T) {
	store := &memoryTelemetryStore{id: "installation-id"}
	reporter := newRecordingReporter(errors.New("collector unavailable"))
	start := time.Date(2026, time.September, 27, 12, 0, 0, 0, time.UTC)

	// Each step is a backend start at that time, sharing the store.
	for _, step := range []struct {
		version string
		at      time.Time
	}{
		{"0.21.0", start},
		{"0.21.0", start.Add(24 * time.Hour)},      // a day later: not due
		{"0.21.1", start.Add(48 * time.Hour)},      // a new version: at once
		{"0.21.1", start.Add(8 * 24 * time.Hour)},  // six days later: not due
		{"0.21.1", start.Add(9 * 24 * time.Hour)},  // a week later: due
		{"0.21.1", start.Add(5 * 24 * time.Hour)},  // the clock went back: due
		{"0.21.1", start.Add(10 * 24 * time.Hour)}, // within a week of the last: not due
	} {
		clock := newTelemetryClock(step.at)
		runOnce(t, newTelemetryService(step.version, store, reporter, clock.option()), clock)
	}

	want := []string{"0.21.0", "0.21.1", "0.21.1", "0.21.1"}
	if got := reporter.versions(); len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3] != want[3] {
		t.Fatalf("reported versions = %v, want %v", got, want)
	}
}

func TestTelemetrySkipsTheReportWhenItsStoreFails(t *testing.T) {
	storeDown := errors.New("disk unavailable")
	for _, tc := range []struct {
		name  string
		store *memoryTelemetryStore
	}{
		{"installation ID", &memoryTelemetryStore{idErr: storeDown}},
		{"last attempt", &memoryTelemetryStore{id: "installation-id", lastErr: storeDown}},
		// An attempt that cannot be recorded is not sent, so a broken store
		// cannot turn the weekly report into one per restart.
		{"saving the attempt", &memoryTelemetryStore{id: "installation-id", saveErr: storeDown}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reporter := newRecordingReporter()
			clock := newTelemetryClock(time.Now())
			// The loop survives the failure and waits a full week.
			if got := runOnce(t, newTelemetryService("0.21.0", tc.store, reporter, clock.option()), clock); got != server.VersionReportInterval {
				t.Fatalf("after a store failure the loop waits %s, want %s", got, server.VersionReportInterval)
			}
			if got := reporter.versions(); len(got) != 0 {
				t.Fatalf("reported %v despite the store failing", got)
			}
		})
	}
}

func TestTelemetryStartIsIdempotentAndCancellable(t *testing.T) {
	store := &memoryTelemetryStore{id: "installation-id"}
	reporter := newRecordingReporter()
	clock := newTelemetryClock(time.Now())
	svc := newTelemetryService("0.21.0", store, reporter, clock.option())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	svc.StartTelemetry(ctx)
	svc.StartTelemetry(ctx)
	receive(t, reporter.calls, "the report")
	receive(t, clock.waits, "the wait")
	expectNone(t, reporter.calls, "report from a second loop")
	cancel()
	receive(t, clock.stopped, "the loop to stop")
}

func TestTelemetryDoesNotReportOnceItsContextEnded(t *testing.T) {
	reporter := newRecordingReporter()
	svc := newTelemetryService("0.21.0", &memoryTelemetryStore{id: "installation-id"}, reporter)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc.StartTelemetry(ctx)
	expectNone(t, reporter.calls, "report after the context ended")
}

func TestTelemetryOnTheRealClockWaitsUntilStopped(t *testing.T) {
	store := &memoryTelemetryStore{id: "installation-id"}
	reporter := newRecordingReporter()
	svc := newTelemetryService("0.21.0", store, reporter)
	ctx, cancel := context.WithCancel(context.Background())

	svc.StartTelemetry(ctx)
	receive(t, reporter.calls, "the first report")
	cancel()
	expectNone(t, reporter.calls, "second report")
	store.mu.Lock()
	defer store.mu.Unlock()
	if len(store.attempts) != 1 || time.Since(store.attempts[0].At) > time.Minute {
		t.Fatalf("attempts = %+v, want one at the current time", store.attempts)
	}
}

func TestTelemetryVersionPolicy(t *testing.T) {
	for _, tc := range []struct {
		version string
		want    bool
	}{
		{version: "dev", want: false},
		{version: "qa-local-42989fe-clean-20260927", want: false},
		{version: "qa-local-", want: false},
		{version: "qa-42989fe", want: false},
		{version: "qa-release-candidate", want: false},
		{version: "qa-local", want: false},
		{version: "qa", want: true},
		{version: "qatest", want: true},
		{version: "Dev", want: true},
		{version: "dev-dirty", want: true},
		{version: "42989fe", want: true},
		{version: "0.20.1-3-g42989fe", want: true},
		{version: "0.21.0", want: true},
	} {
		t.Run(tc.version, func(t *testing.T) {
			t.Parallel()
			reporter := newRecordingReporter()
			clock := newTelemetryClock(time.Now())
			svc := newTelemetryService(tc.version, &memoryTelemetryStore{id: "installation-id"}, reporter, clock.option())
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			svc.StartTelemetry(ctx)
			if !tc.want {
				expectNone(t, reporter.calls, "report of a development build")
				return
			}
			receive(t, reporter.calls, "the report")
			receive(t, clock.waits, "the wait")
			cancel()
			receive(t, clock.stopped, "the loop to stop")
		})
	}
}
