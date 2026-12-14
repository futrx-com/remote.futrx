package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// progressWriter publishes updater progress for the admin status API. The
// file has the shape infra/lib/update-progress.sh writes, which the server
// module's update run reads.
type progressWriter struct {
	// path is the progress file; empty disables publishing.
	path string
	// now stamps each update.
	now func() time.Time
}

// progressRecord is one published progress update.
type progressRecord struct {
	// Phase is the machine-readable step, such as "application-build".
	Phase string `json:"phase"`
	// Message is the step's description for the UI.
	Message string `json:"message"`
	// UpdatedAt is the Unix time of the update.
	UpdatedAt int64 `json:"updatedAt"`
}

// newProgressWriter publishes to path, which may be empty.
func newProgressWriter(path string) progressWriter {
	return progressWriter{path: path, now: time.Now}
}

// Write atomically replaces the progress file. Progress is advisory, so a
// failure is reported but does not stop the update.
func (p progressWriter) Write(phase, message string) {
	if p.path == "" {
		return
	}
	data, err := json.Marshal(progressRecord{Phase: phase, Message: message, UpdatedAt: p.now().Unix()})
	if err != nil {
		return
	}
	if err := writePrivateFile(p.path, append(data, '\n')); err != nil {
		fmt.Fprintf(os.Stderr, "could not publish update progress: %v\n", err)
	}
}

// writeMaintenanceMarker records that this process is replacing workspaces.
// The backend rejects new prompts while the marker names a live process. The
// bytes match what the server module's tests pin.
func writeMaintenanceMarker(path string, pid int, startedAt time.Time) error {
	return writePrivateFile(path, []byte(fmt.Sprintf("{\"pid\":%d,\"startedAt\":%d}\n", pid, startedAt.Unix())))
}

// writePrivateFile replaces path with data through a 0600 temporary file in a
// 0700 directory, like the shell helpers it replaces.
func writePrivateFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	temporary := fmt.Sprintf("%s.tmp.%d", path, os.Getpid())
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(temporary, 0o600); err != nil {
		os.Remove(temporary)
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		os.Remove(temporary)
		return err
	}
	return nil
}
