// Package server holds the constants and sentinel errors of the server
// module: self-update, server info, and version telemetry. Every layer of
// the module imports it.
package server

import "time"

// InfoRoute is the server info route. Every signed-in user may read it.
const InfoRoute = "/api/server/info"

// Routes of the self-update API. Every one is for administrators only.
const (
	StatusRoute       = "/api/admin/update/status"
	CheckRoute        = "/api/admin/update/check"
	ApplyRoute        = "/api/admin/update/apply"
	ReleaseNotesRoute = "/api/admin/update/release-notes"
)

// MaxRequestBytes is the largest apply request body the API reads.
const MaxRequestBytes = 1 << 16

// Update kinds select the smallest safe deployment path for a release.
// Application updates stay within the installed major/minor release line;
// crossing either boundary requires full infrastructure convergence.
const (
	UpdateKindApplication    = "application"
	UpdateKindInfrastructure = "infrastructure"
)

// Run states are the externally reported states of an update run.
const (
	RunStateRunning   = "running"
	RunStateSucceeded = "succeeded"
	RunStateFailed    = "failed"
)

// StateDir is the folder under DATA_DIR that holds the durable state of the
// most recent update run, so it survives the backend restart that every
// successful update performs.
const StateDir = "self-update"

// Files of the run state in StateDir. RunFile is written when the updater
// starts, LogFile and ProgressFile while it runs, and DoneFile, carrying its
// exit code, when it finishes.
const (
	RunFile      = "run.json"
	DoneFile     = "done.json"
	LogFile      = "run.log"
	ProgressFile = "progress.json"
)

// MaintenanceFile in StateDir is the marker an infrastructure job writes
// while it owns the maintenance window, as {"pid":...,"startedAt":...}.
// the workspace upgrader (backend/cmd/infra) writes it at this path.
const MaintenanceFile = "maintenance.json"

// MaintenanceMaxAge is how long a maintenance marker may hold the window. An
// older marker is stale and no longer blocks new runs, even if its owner is
// still alive.
const MaintenanceMaxAge = 2 * time.Hour

// LogTailBytes is how much of the end of the updater's log a status reports.
const LogTailBytes = 16 * 1024

// LifecycleReconcileInterval is how often the reconciler looks for a
// finished run whose terminal event has not been published yet.
const LifecycleReconcileInterval = time.Second

// RemoteTimeout bounds every git call that reaches origin.
const RemoteTimeout = 30 * time.Second

// TelemetryDir is the folder under DATA_DIR that holds the version telemetry
// state.
const TelemetryDir = "telemetry"

// Files of the version telemetry state in TelemetryDir. InstallationIDFile
// holds the pseudonymous installation ID, and VersionReportFile the last
// report attempt, as {"version":...,"lastAttemptUnix":...}.
const (
	InstallationIDFile = "installation-id"
	VersionReportFile  = "version-report-state.json"
)

// InstallationIDBytes is how many random bytes make an installation ID. The
// stored ID is their lowercase hex, InstallationIDLength characters long.
const (
	InstallationIDBytes  = 16
	InstallationIDLength = InstallationIDBytes * 2
)

// VersionReportInterval is how often the running version is reported. A new
// version is reported at once; a failed report is retried only after this
// interval.
const VersionReportInterval = 7 * 24 * time.Hour

// TelemetryEndpoint is where the version report is posted, and
// TelemetryTimeout bounds each post.
const (
	TelemetryEndpoint = "https://remote.futrx.com/api/telemetry/version"
	TelemetryTimeout  = 3 * time.Second
)
