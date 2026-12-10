package service

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/server"
)

// telemetry periodically reports the running version without coupling
// telemetry availability to server startup or the self-update workflow. It
// reports once a week, and at once when the version changed since the last
// attempt, which the TelemetryStore keeps across restarts.
type telemetry struct {
	version  string
	store    TelemetryStore
	reporter TelemetryReporter
	wait     func(context.Context, time.Duration) bool
	now      func() time.Time

	mu      sync.Mutex
	started bool
}

// VersionReport is the minimal payload sent to the version collector.
type VersionReport struct {
	InstallationID string
	Version        string
}

// ReportAttempt records the last version-report request, whether or not the
// remote collector accepted it.
type ReportAttempt struct {
	Version string
	At      time.Time
}

// newTelemetry returns the report loop for version, on the real clock.
func newTelemetry(version string, store TelemetryStore, reporter TelemetryReporter) *telemetry {
	return &telemetry{
		version:  version,
		store:    store,
		reporter: reporter,
		wait:     waitForInterval,
		now:      time.Now,
	}
}

// start launches one process-lifetime reporting loop. Calls after the first
// are no-ops, so composition and future reconcilers cannot duplicate the
// heartbeat. Development and QA builds never report.
func (t *telemetry) start(ctx context.Context) {
	if !shouldReportVersion(t.version) {
		return
	}
	t.mu.Lock()
	if t.started {
		t.mu.Unlock()
		return
	}
	t.started = true
	t.mu.Unlock()

	go t.run(ctx)
}

// run reports, then waits VersionReportInterval, until ctx ends. Reporting
// failures never escape this worker or trigger an early retry; the next
// attempt uses the same weekly interval.
func (t *telemetry) run(ctx context.Context) {
	for ctx.Err() == nil {
		t.report(ctx)
		if !t.wait(ctx, server.VersionReportInterval) {
			return
		}
	}
}

// report sends one version report when one is due. The attempt is recorded
// before it is sent, so a failing collector is not retried early, and no
// report is sent when it cannot be recorded.
func (t *telemetry) report(ctx context.Context) {
	installationID, err := t.store.InstallationID()
	if err != nil {
		return
	}

	now := t.now()
	lastAttempt, found, err := t.store.LastAttempt()
	if err != nil || found && !lastAttempt.due(t.version, now) {
		return
	}
	if err := t.store.SaveAttempt(ReportAttempt{Version: t.version, At: now}); err != nil {
		return
	}
	_ = t.reporter.ReportVersion(ctx, VersionReport{
		InstallationID: installationID,
		Version:        t.version,
	})
}

// waitForInterval sleeps for interval and reports true, or reports false as
// soon as ctx ends.
func waitForInterval(ctx context.Context, interval time.Duration) bool {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// shouldReportVersion reports whether version is a build worth reporting:
// not "dev" and not a "qa-" candidate.
func shouldReportVersion(version string) bool {
	return version != "dev" && !strings.HasPrefix(version, "qa-")
}

// due reports whether version should be reported at now, after this
// attempt: at once for another version or an attempt dated in the future,
// otherwise once VersionReportInterval has passed.
func (a ReportAttempt) due(version string, now time.Time) bool {
	if a.Version != version {
		return true
	}
	elapsed := now.Sub(a.At)
	return elapsed < 0 || elapsed >= server.VersionReportInterval
}
