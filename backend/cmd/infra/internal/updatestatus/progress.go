// Package updatestatus publishes what a running update is doing for the
// backend's admin status API: the progress file the Settings -> Updates page
// polls, and the maintenance marker that makes the backend reject new prompts
// while project containers are replaced. Both are written atomically as
// private files. The run's done file is not here: the backend's launcher
// writes it when the update process exits.
package updatestatus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"
)

// Progress publishes updater phases to the file the backend names in
// FUTRX_UPDATE_PROGRESS_PATH. Progress is advisory: a failed write warns and
// the update continues.
type Progress struct {
	// Path is the progress file; empty disables publishing.
	Path string
	// Now stamps each update.
	Now func() time.Time
	// Warnings receives a line when a write fails.
	Warnings io.Writer
}

// record is one published progress update, the JSON object
// {"phase","message","updatedAt"} the server module's update run reads.
type record struct {
	// Phase is the machine-readable step, such as "host-convergence".
	Phase string `json:"phase"`
	// Message is the step's description for the UI.
	Message string `json:"message"`
	// UpdatedAt is the Unix time of the update.
	UpdatedAt int64 `json:"updatedAt"`
}

// ProgressPathVariable is the environment variable the backend's launcher
// sets to the progress file of the run it started.
const ProgressPathVariable = "FUTRX_UPDATE_PROGRESS_PATH"

// NewProgress publishes to path, which may be empty, with warnings on
// standard error.
func NewProgress(path string) Progress {
	return Progress{Path: path, Now: time.Now, Warnings: os.Stderr}
}

// FromEnvironment publishes to the file the backend's launcher named, if any.
func FromEnvironment() Progress {
	return NewProgress(os.Getenv(ProgressPathVariable))
}

// Write atomically replaces the progress file with phase and message.
func (p Progress) Write(phase, message string) {
	if p.Path == "" {
		return
	}
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	// The shell writer escaped only backslashes, quotes and newlines; keep
	// <, > and & readable as it did.
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(record{Phase: phase, Message: message, UpdatedAt: p.Now().Unix()}); err != nil {
		p.warn(err)
		return
	}
	if err := writePrivateFile(p.Path, data.Bytes()); err != nil {
		p.warn(err)
	}
}

// warn reports a failed write without stopping the update.
func (p Progress) warn(err error) {
	if p.Warnings != nil {
		fmt.Fprintf(p.Warnings, "could not publish update progress: %v\n", err)
	}
}
