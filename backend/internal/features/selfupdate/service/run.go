package service

import (
	"regexp"

	"github.com/futrx-com/remote.futrx.com/internal/features/selfupdate"
)

// RunState identifies the externally reported state of an update run:
// selfupdate.RunStateRunning, RunStateSucceeded, or RunStateFailed.
type RunState string

// RunStatus describes the most recent apply run, reconstructed from disk so
// it stays accurate across the restart the update itself triggers.
type RunStatus struct {
	State        RunState   `json:"state"`
	Target       string     `json:"target"`
	UpdateKind   UpdateKind `json:"updateKind,omitempty"`
	StartedAt    int64      `json:"startedAt"`
	StartedBy    string     `json:"startedBy,omitempty"`
	FinishedAt   int64      `json:"finishedAt,omitempty"`
	ExitCode     *int       `json:"exitCode,omitempty"`
	Log          string     `json:"log,omitempty"`
	LogUpdatedAt int64      `json:"logUpdatedAt,omitempty"`
	Progress     *Progress  `json:"progress,omitempty"`
}

// Progress is the durable, structured view of the updater's current phase.
// The raw log remains available for diagnostics, while these fields let the
// UI explain long-running work without guessing from terminal output.
type Progress struct {
	Phase       string `json:"phase"`
	Message     string `json:"message"`
	Completed   int    `json:"completed,omitempty"`
	Total       int    `json:"total,omitempty"`
	CurrentItem string `json:"currentItem,omitempty"`
	UpdatedAt   int64  `json:"updatedAt"`
	// SetupFailures lists projects needing repair without failing infrastructure.
	SetupFailures []string `json:"setupFailures,omitempty"`
}

// RunRecord is the durable record of an apply run, written once the updater
// has started. PublishedTerminalState remembers which terminal lifecycle
// event has already been delivered, so a restarted backend does not deliver
// it again.
type RunRecord struct {
	Target                 string     `json:"target"`
	UpdateKind             UpdateKind `json:"updateKind,omitempty"`
	StartedAt              int64      `json:"startedAt"`
	StartedBy              string     `json:"startedBy"`
	PID                    int        `json:"pid"`
	PublishedTerminalState RunState   `json:"publishedTerminalState,omitempty"`
}

// DoneRecord is the marker the updater writes when it finishes. It, not the
// process, is the durable record of the outcome, because the backend that
// started the run is usually replaced before the run ends.
type DoneRecord struct {
	ExitCode   int   `json:"exitCode"`
	FinishedAt int64 `json:"finishedAt"`
}

// RunLog is the tail of the updater's output and when it last changed, in
// Unix seconds.
type RunLog struct {
	Text      string
	UpdatedAt int64
}

// UpdaterLaunch names the complete boundary between update policy and the
// host process that performs the selected release deployment.
type UpdaterLaunch struct {
	InstallDir   string
	Target       string
	Kind         UpdateKind
	LogPath      string
	DonePath     string
	ProgressPath string
}

// ansiEscape matches the terminal colour and cursor sequences the installer
// scripts print.
var ansiEscape = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

// status reconstructs the run's reported status from its durable files: the
// done marker wins, a live PID means running, and a dead PID without a marker
// means the run crashed before it could report. processAlive is only asked
// when there is no done marker.
func (r RunRecord) status(log RunLog, progress *Progress, done *DoneRecord, processAlive func(int) bool) *RunStatus {
	status := &RunStatus{
		State:        selfupdate.RunStateRunning,
		Target:       r.Target,
		UpdateKind:   r.UpdateKind,
		StartedAt:    r.StartedAt,
		StartedBy:    r.StartedBy,
		Log:          stripANSI(log.Text),
		LogUpdatedAt: log.UpdatedAt,
		Progress:     progress,
	}
	switch {
	case done != nil:
		status.FinishedAt = done.FinishedAt
		status.ExitCode = &done.ExitCode
		if done.ExitCode == 0 {
			status.State = selfupdate.RunStateSucceeded
		} else {
			status.State = selfupdate.RunStateFailed
		}
	case !processAlive(r.PID):
		status.State = selfupdate.RunStateFailed
		status.Log += "\n(updater process exited without reporting a result)"
	}
	return status
}

// stripANSI removes terminal escape sequences from the updater's log.
func stripANSI(value string) string {
	return ansiEscape.ReplaceAllString(value, "")
}
