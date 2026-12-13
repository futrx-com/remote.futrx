// Package service is the server feature's business logic: the running
// server's version, the host it runs on, and its updates.
//
// It checks the installed checkout's origin for newer release tags and
// applies them with either application deployment or full infrastructure
// convergence detached from the service unit. The run state is kept by a
// RunStore on disk, so it survives the backend restart that every successful
// update performs. Only administrators may use the update flow. It also
// reports whether an infrastructure job holds the maintenance window, which
// keeps new agent runs from starting.
//
// It reports the host's resources to every signed-in user, and it reports
// the running version to the release collector once a week.
//
// The feature's constants and errors are in the server package one folder
// up. Code outside the feature imports this package as serverservice.
package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/storage"
)

// Service owns the update flow: what the running version is, whether origin
// has a newer release, which deployment path reaches it, and the single
// update run that may be in flight. It decides that only administrators may
// use it. It also reports the host it runs on, and holds the weekly version
// report loop.
type Service struct {
	audit          coreaudit.Recorder
	currentVersion string
	installDir     string
	dataDir        string
	workspaceRoot  string
	startedAt      time.Time
	host           HostClient
	lifecycle      UpdateLifecyclePublisher
	runs           RunStore
	collector      HostCollector
	telemetry      *telemetry

	mu        sync.Mutex
	lastCheck *CheckResult
	// resolvedCurrent caches the release tag associated with a hash-stamped
	// running binary. The running version is immutable for this Service, so the
	// mapping can be reused while that tag still exists on origin.
	resolvedCurrent string
	launching       bool
	reconciling     bool
	dispatching     bool
}

// HostClient reaches origin and starts the detached updater.
// integration/updatecli implements it.
type HostClient interface {
	CheckoutTag(ctx context.Context, installDir string) (string, error)
	ListRemoteTags(ctx context.Context, installDir string) ([]string, error)
	ListRemoteTagsForCommit(ctx context.Context, installDir, commitPrefix string) ([]string, error)
	ReadReleaseNotes(ctx context.Context, installDir, tag string) (string, error)
	StartUpdater(launch server.UpdaterLaunch) (int, error)
	ProcessAlive(pid int) bool
}

// UpdateLifecyclePublisher is the lifecycle notification capability used by
// the self-update workflow. The concrete publisher is supplied at composition.
type UpdateLifecyclePublisher interface {
	PublishUpdateStarted(ctx context.Context, target, kind, startedBy string)
	PublishUpdateSucceeded(ctx context.Context, target, kind, startedBy string)
	PublishUpdateFailed(ctx context.Context, target, kind, startedBy string)
}

// RunStore keeps the durable files of the most recent update run, which
// survive an updater-triggered backend restart, and reads the maintenance
// marker beside them. Update selection, launch policy, and the maintenance
// rule remain in Service. storage/ implements it.
type RunStore interface {
	// Reset clears every durable record of the previous run and empties its
	// log.
	Reset() error
	// Launch describes an updater run toward target that reports into the
	// store's files.
	Launch(installDir, target string, kind server.UpdateKind) server.UpdaterLaunch
	// Record returns the run record, or ErrNoRun when none is stored.
	Record() (server.RunRecord, error)
	// SaveRecord replaces the run record.
	SaveRecord(record server.RunRecord) error
	// RemoveRecord discards the run record, if any.
	RemoveRecord()
	// Done returns the marker the updater writes when it finishes.
	Done() (server.DoneRecord, error)
	// Progress returns the updater's last reported phase.
	Progress() (server.Progress, error)
	// SaveProgress replaces the reported phase.
	SaveProgress(progress server.Progress) error
	// RemoveProgress discards the reported phase, if any.
	RemoveProgress()
	// Log returns the tail of the updater's output.
	Log() server.RunLog
	// Maintenance returns the marker of the infrastructure job that owns the
	// maintenance window, or an error when there is none or it cannot be read.
	Maintenance() (server.MaintenanceMarker, error)
}

// HostCollector reads the host's resources and this process.
// integration/hostinfo implements it.
type HostCollector interface {
	Collect(ctx context.Context, now time.Time) Snapshot
}

// TelemetryStore keeps the stable installation identity and the last
// version-report attempt. storage/ implements it.
type TelemetryStore interface {
	InstallationID() (string, error)
	LastAttempt() (server.ReportAttempt, bool, error)
	SaveAttempt(server.ReportAttempt) error
}

// TelemetryReporter is the outbound capability used to publish one
// pseudonymous running-version heartbeat. Implementations must bound their
// own I/O. integration/versiontelemetry implements it.
type TelemetryReporter interface {
	ReportVersion(ctx context.Context, report VersionReport) error
}

// Config is what the running process tells the feature about itself.
type Config struct {
	// Version is the running build's version stamp.
	Version string
	// InstallDir is the checkout self-update updates.
	InstallDir string
	// DataDir and WorkspaceRoot are the folders server info reports.
	DataDir       string
	WorkspaceRoot string
}

// Option configures a Service.
type Option func(*Service)

var (
	_ RunStore       = (*storage.Store)(nil)
	_ TelemetryStore = (*storage.TelemetryStore)(nil)
)

// Open returns a Service for the running build described by config, with its
// update runs and version-report state kept under config.DataDir. The wiring
// calls it; tests use New.
func Open(
	config Config,
	host HostClient,
	lifecycle UpdateLifecyclePublisher,
	collector HostCollector,
	reporter TelemetryReporter,
	options ...Option,
) *Service {
	return New(
		config,
		storage.New(config.DataDir),
		host,
		lifecycle,
		collector,
		storage.NewTelemetryStore(config.DataDir),
		reporter,
		options...,
	)
}

// New returns a Service for the running build described by config. It keeps
// the update run state in runs, reaches origin through host, announces runs
// to lifecycle, reads the host through collector, and reports the version
// through reporter, keeping that report's state in telemetryStore.
func New(
	config Config,
	runs RunStore,
	host HostClient,
	lifecycle UpdateLifecyclePublisher,
	collector HostCollector,
	telemetryStore TelemetryStore,
	reporter TelemetryReporter,
	options ...Option,
) *Service {
	service := &Service{
		audit:          coreaudit.Nop{},
		currentVersion: config.Version,
		installDir:     config.InstallDir,
		dataDir:        config.DataDir,
		workspaceRoot:  config.WorkspaceRoot,
		startedAt:      time.Now(),
		host:           host,
		lifecycle:      lifecycle,
		runs:           runs,
		collector:      collector,
		telemetry:      newTelemetry(config.Version, telemetryStore, reporter),
	}
	for _, option := range options {
		option(service)
	}
	return service
}

// WithAudit records every apply attempt in recorder.
func WithAudit(recorder coreaudit.Recorder) Option {
	return func(s *Service) { s.audit = coreaudit.RecorderOrNop(recorder) }
}

// WithTelemetryClock runs the version report loop on another clock: now
// tells the time, and wait sleeps for an interval unless ctx ends first,
// reporting whether it slept. Tests use it to step through the weekly
// schedule.
func WithTelemetryClock(now func() time.Time, wait func(ctx context.Context, interval time.Duration) bool) Option {
	return func(s *Service) {
		s.telemetry.now = now
		s.telemetry.wait = wait
	}
}

// Authorize returns ErrAdminRequired unless caller may use the update flow.
// Every operation checks this itself; the apply handler also asks first, so
// a non-administrator is refused before their request body is read.
func (s *Service) Authorize(caller coreaccess.Caller) error {
	return requireAdmin(caller)
}

// Status reports the running version, the last check result, and the most
// recent apply run.
func (s *Service) Status(_ context.Context, caller coreaccess.Caller) (Status, error) {
	if err := requireAdmin(caller); err != nil {
		return Status{}, err
	}
	return s.currentStatus(), nil
}

// ReleaseNotes reads the tagged commit's body, which is also the source used
// by the release workflow. Notes failures never change update availability.
func (s *Service) ReleaseNotes(ctx context.Context, caller coreaccess.Caller, tag string) (ReleaseNotes, error) {
	if err := requireAdmin(caller); err != nil {
		return ReleaseNotes{}, err
	}
	if _, ok := parseReleaseTag(tag); !ok {
		return ReleaseNotes{}, server.ErrInvalidReleaseTag
	}
	body, err := s.host.ReadReleaseNotes(ctx, s.installDir, tag)
	return ReleaseNotes{Tag: tag, Body: body}, err
}

// Check queries origin for release tags and records whether one is newer
// than the running version.
func (s *Service) Check(ctx context.Context, caller coreaccess.Caller) (Status, error) {
	if err := requireAdmin(caller); err != nil {
		return Status{}, err
	}
	result := CheckResult{CheckedAt: time.Now().Unix()}
	tags, err := s.host.ListRemoteTags(ctx, s.installDir)
	if err != nil {
		result.Error = err.Error()
	} else {
		latest, latestSegments := latestReleaseTag(tags)
		result.LatestTag = latest
		if latest != "" {
			currentVersion, current, resolveErr := s.resolveCurrentRelease(ctx, tags)
			if resolveErr == nil {
				result.UpdateAvailable = compareVersions(latestSegments, current) > 0
				if result.UpdateAvailable {
					result.UpdateKind = s.updateKind(ctx, currentVersion, latest, tags)
				}
			} else {
				result.Error = resolveErr.Error()
			}
		}
	}
	s.mu.Lock()
	s.lastCheck = &result
	s.mu.Unlock()
	return s.currentStatus(), nil
}

// Apply starts the safe deployment path toward the given tag (or the newest
// release tag when tag is empty) on behalf of caller. Single-flight: a second
// call while a run is alive returns ErrUpdateInProgress. Every attempt by an
// administrator is audited.
func (s *Service) Apply(ctx context.Context, caller coreaccess.Caller, tag string) (status Status, resultErr error) {
	if err := requireAdmin(caller); err != nil {
		return Status{}, err
	}
	startedBy := caller.Email
	defer func() {
		entry := coreaudit.Result(
			coreaudit.ActionSelfUpdateTrigger,
			coreaudit.Target{Type: coreaudit.TargetServer, ID: "self-update", Name: tag},
			coreaudit.Meta{"tag": tag, "from": s.currentVersion},
			resultErr,
		)
		if startedBy != "" {
			entry.Actor = coreaudit.Actor{Email: coreaudit.NormalizeActorEmail(startedBy), IsAdmin: true}
		}
		s.audit.Record(ctx, entry)
	}()
	tags, err := s.host.ListRemoteTags(ctx, s.installDir)
	if err != nil {
		return s.currentStatus(), fmt.Errorf("list origin tags: %w", err)
	}
	if tag == "" {
		if tag, _ = latestReleaseTag(tags); tag == "" {
			return s.currentStatus(), server.ErrNoReleaseTag
		}
	} else if !containsTag(tags, tag) {
		return s.currentStatus(), fmt.Errorf("%w: %s", server.ErrUnknownTag, tag)
	}

	// An unresolved version can still take the full infrastructure path.
	kind := server.UpdateKind(server.UpdateKindInfrastructure)
	if current, _, resolveErr := s.resolveCurrentRelease(ctx, tags); resolveErr == nil {
		kind = s.updateKind(ctx, current, tag, tags)
	}
	return s.startUpdate(ctx, startedBy, tag, kind)
}

// StartLifecycleReconciler delivers terminal update events from the durable
// run state. A successful updater restarts the backend before it writes its
// done marker, so the replacement process must resume this reconciliation;
// an in-memory callback owned by the process that launched the updater cannot
// observe completion reliably. The first pass runs before it returns, and
// its error is returned for logging; later passes run every
// LifecycleReconcileInterval until ctx ends.
func (s *Service) StartLifecycleReconciler(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := s.reconcileLifecycle(ctx); err != nil {
		return err
	}

	s.mu.Lock()
	if s.reconciling {
		s.mu.Unlock()
		return nil
	}
	s.reconciling = true
	s.mu.Unlock()

	go func() {
		ticker := time.NewTicker(server.LifecycleReconcileInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// A transient read/write failure is retried on the next tick. The
				// synchronous first pass above is returned to startup for logging.
				_ = s.reconcileLifecycle(ctx)
			}
		}
	}()
	return nil
}

// Blocked reports whether a live infrastructure job owns the maintenance
// window, so new agent runs and setup repairs must wait. It is the prompt
// start gate. A missing, unreadable, invalid, stale, or orphaned marker fails
// open, so an interrupted job cannot block them indefinitely.
func (s *Service) Blocked() bool {
	marker, err := s.runs.Maintenance()
	if err != nil {
		return false
	}
	return marker.Held(time.Now(), s.host.ProcessAlive)
}

// Info reports the host this server runs on, its resources, and this
// process. Every signed-in caller may read it.
func (s *Service) Info(ctx context.Context, _ coreaccess.Caller) Info {
	now := time.Now()
	snapshot := s.collector.Collect(ctx, now)
	snapshot.Host.ServiceUptimeSec = int64(now.Sub(s.startedAt).Seconds())
	snapshot.Host.AppVersion = s.currentVersion
	snapshot.Host.DataPath = s.dataDir
	snapshot.Host.WorkspacePath = s.workspaceRoot
	return Info{
		CollectedAt: now.Unix(),
		Host:        snapshot.Host,
		CPU:         snapshot.CPU,
		Memory:      snapshot.Memory,
		Storage:     snapshot.Storage,
		Network:     snapshot.Network,
		Process:     snapshot.Process,
	}
}

// StartTelemetry starts reporting the running version to the release
// collector until ctx ends: at once when it is due, then every
// VersionReportInterval. Calls after the first do nothing, and development
// and QA builds never report. Failures are never retried early.
func (s *Service) StartTelemetry(ctx context.Context) {
	s.telemetry.start(ctx)
}

// currentStatus reports the status under the lock.
func (s *Service) currentStatus() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}

// updateKind allows an application deployment only when both the running
// binary and its checkout are on the target release line. The deploy script
// prunes withdrawn tags, so neither baseline can rely on a local-only tag.
func (s *Service) updateKind(ctx context.Context, current, target string, tags []string) server.UpdateKind {
	if !containsTag(tags, current) || classifyUpdate(current, target) != server.UpdateKindApplication {
		return server.UpdateKindInfrastructure
	}
	checkout, err := s.host.CheckoutTag(ctx, s.installDir)
	if err != nil || !containsTag(tags, checkout) {
		return server.UpdateKindInfrastructure
	}
	return classifyUpdate(checkout, target)
}

// startUpdate clears the previous run, records the preparing phase, announces
// the start, and launches the detached updater. Only one launch may be in
// flight, and none while the previous run is still alive.
func (s *Service) startUpdate(ctx context.Context, startedBy, tag string, kind server.UpdateKind) (Status, error) {
	s.mu.Lock()
	if s.launching {
		status := s.statusLocked()
		s.mu.Unlock()
		return status, server.ErrUpdateInProgress
	}
	// Capture any unfinished infrastructure work before Reset clears run.json.
	prevRun := s.runStatus()
	if prevRun != nil && prevRun.State == server.RunStateRunning {
		status := s.statusLocked()
		s.mu.Unlock()
		return status, server.ErrUpdateInProgress
	}
	if err := s.runs.Reset(); err != nil {
		status := s.statusLocked()
		s.mu.Unlock()
		return status, err
	}
	// A failed infrastructure run may already have replaced the binary.
	// Preserve that requirement, but let an application retry escalate.
	if prevRun != nil && prevRun.State == server.RunStateFailed && prevRun.Target == tag && prevRun.UpdateKind == server.UpdateKindInfrastructure {
		kind = server.UpdateKindInfrastructure
	}
	message := "Preparing the infrastructure update"
	if kind == server.UpdateKindApplication {
		message = "Preparing the application update"
	}
	if err := s.runs.SaveProgress(server.Progress{
		Phase: "preparing", Message: message, UpdatedAt: time.Now().Unix(),
	}); err != nil {
		status := s.statusLocked()
		s.mu.Unlock()
		return status, err
	}
	s.launching = true
	s.mu.Unlock()

	// Started is deliberately synchronous and precedes the detached process, so
	// subscribers observe the transition before that process can replace this
	// backend. Notifications cannot veto the launch.
	s.lifecycle.PublishUpdateStarted(ctx, tag, string(kind), startedBy)
	pid, err := s.host.StartUpdater(s.runs.Launch(s.installDir, tag, kind))

	s.mu.Lock()
	s.launching = false
	if err != nil {
		// The new run never started; clear the half-written record so
		// Status() does not report a stale run with the next attempt's
		// target and an empty log. Kind preservation for the next call
		// is best-effort: only the in-memory prevRun survives Reset().
		s.runs.RemoveProgress()
		s.runs.RemoveRecord()
		status := s.statusLocked()
		s.mu.Unlock()
		s.lifecycle.PublishUpdateFailed(ctx, tag, string(kind), startedBy)
		return status, fmt.Errorf("start updater: %w", err)
	}
	record := server.RunRecord{
		Target: tag, UpdateKind: kind, StartedAt: time.Now().Unix(), StartedBy: startedBy, PID: pid,
	}
	if err := s.runs.SaveRecord(record); err != nil {
		status := s.statusLocked()
		s.mu.Unlock()
		return status, err
	}
	status := s.statusLocked()
	s.mu.Unlock()
	return status, nil
}

// reconcileLifecycle publishes the terminal event of a finished run once and
// records that it did, so neither another pass nor a restarted backend
// publishes it again.
func (s *Service) reconcileLifecycle(ctx context.Context) error {
	s.mu.Lock()
	if s.dispatching {
		s.mu.Unlock()
		return nil
	}

	record, err := s.runs.Record()
	if errors.Is(err, server.ErrNoRun) {
		s.mu.Unlock()
		return nil
	}
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("read update lifecycle state: %w", err)
	}
	status := s.runStatus()
	if status == nil || status.State == server.RunStateRunning || record.PublishedTerminalState == status.State {
		s.mu.Unlock()
		return nil
	}
	s.dispatching = true
	s.mu.Unlock()

	switch status.State {
	case server.RunStateSucceeded:
		s.lifecycle.PublishUpdateSucceeded(ctx, record.Target, string(record.UpdateKind), record.StartedBy)
	case server.RunStateFailed:
		s.lifecycle.PublishUpdateFailed(ctx, record.Target, string(record.UpdateKind), record.StartedBy)
	default:
		s.mu.Lock()
		s.dispatching = false
		s.mu.Unlock()
		return nil
	}

	// Persist delivery after dispatch. If the process dies between those two
	// operations, the replacement may deliver the event again; subscribers are
	// therefore required to be idempotent. Losing the terminal event would be
	// worse than an occasional duplicate.
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dispatching = false
	current, err := s.runs.Record()
	if err != nil {
		return fmt.Errorf("reread update lifecycle state: %w", err)
	}
	// A new Apply may have replaced the completed run while subscribers were
	// executing. Never stamp the previous event onto that new run.
	if current.Target != record.Target || current.StartedAt != record.StartedAt || current.PID != record.PID {
		return nil
	}
	current.PublishedTerminalState = status.State
	if err := s.runs.SaveRecord(current); err != nil {
		return fmt.Errorf("record published update lifecycle state: %w", err)
	}
	return nil
}

// statusLocked builds the status; the caller holds s.mu.
func (s *Service) statusLocked() Status {
	return Status{
		CurrentVersion: s.currentVersion,
		LastCheck:      s.lastCheck,
		Run:            s.runStatus(),
	}
}

// runStatus reconstructs the most recent run from the store, or returns nil
// when none is recorded or its record cannot be read.
func (s *Service) runStatus() *server.RunStatus {
	record, err := s.runs.Record()
	if err != nil {
		return nil
	}
	log := s.runs.Log()
	var progress *server.Progress
	if reported, err := s.runs.Progress(); err == nil && reported.Phase != "" {
		progress = &reported
	}
	var done *server.DoneRecord
	if marker, err := s.runs.Done(); err == nil {
		done = &marker
	}
	return record.Status(log, progress, done, s.host.ProcessAlive)
}

// resolveCurrentRelease returns the release baseline represented by the
// running binary. Normal git-describe values resolve locally. Bare commit
// hashes and immutable QA candidates require one origin lookup, whose
// successful result is cached for a later Apply as long as the resolved tag
// still exists remotely.
func (s *Service) resolveCurrentRelease(ctx context.Context, tags []string) (string, []int, error) {
	if release, _, ok := parseQACandidateVersion(s.currentVersion); ok && release != "" {
		segments, _ := parseReleaseTag(release)
		return release, segments, nil
	}

	currentVersion := describeBase(s.currentVersion)
	current, ok := parseReleaseTag(currentVersion)
	if ok && (!isCommitHash(currentVersion) || containsTag(tags, currentVersion)) {
		return currentVersion, current, nil
	}

	currentCommit, hasCommit := commitFromVersion(s.currentVersion)
	if !hasCommit && isCommitHash(currentVersion) {
		currentCommit, hasCommit = currentVersion, true
	}
	if !hasCommit {
		return "", nil, fmt.Errorf("cannot determine release version for running build %q", s.currentVersion)
	}

	s.mu.Lock()
	resolved := s.resolvedCurrent
	if resolved != "" && !containsTag(tags, resolved) {
		s.resolvedCurrent = ""
		resolved = ""
	}
	s.mu.Unlock()
	if resolved != "" {
		segments, _ := parseReleaseTag(resolved)
		return resolved, segments, nil
	}

	matchingTags, err := s.host.ListRemoteTagsForCommit(ctx, s.installDir, currentCommit)
	if err != nil {
		return "", nil, fmt.Errorf("resolve running commit %s: %w", currentCommit, err)
	}
	resolved, segments := latestReleaseTag(matchingTags)
	if resolved == "" {
		return "", nil, fmt.Errorf("cannot determine release version for running build %q", s.currentVersion)
	}

	s.mu.Lock()
	s.resolvedCurrent = resolved
	s.mu.Unlock()
	return resolved, segments, nil
}
