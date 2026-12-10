// Package storage keeps the server feature's files. Store keeps the durable
// state of the most recent self-update run in DATA_DIR/self-update/ (mode
// 0700): run.json once the updater has started, the updater's run.log and
// progress.json while it runs, and the done.json marker it writes when it
// finishes. The files survive the backend restart that every successful
// update performs. It also reads the maintenance.json marker an
// infrastructure job keeps there while it owns the maintenance window.
// TelemetryStore keeps the version telemetry state in DATA_DIR/telemetry/.
package storage

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
)

var _ service.RunStore = (*Store)(nil)

// Store owns the durable files of the most recent update run. Update
// selection and launch policy remain in the service.
type Store struct {
	dir string
}

// New returns a Store that keeps the run state in dataDir/self-update.
func New(dataDir string) *Store {
	return &Store{dir: filepath.Join(dataDir, server.StateDir)}
}

// Reset clears every durable record of the previous run and empties its log.
// Apply captures the previous run's status before calling Reset, so the
// classification it needs to reuse on retry is already in memory by the
// time Reset removes the on-disk record.
func (s *Store) Reset() error {
	if err := os.MkdirAll(s.dir, corestorage.DirMode); err != nil {
		return err
	}
	if err := removeIfPresent(s.runPath()); err != nil {
		return err
	}
	if err := removeIfPresent(s.donePath()); err != nil {
		return err
	}
	if err := removeIfPresent(s.progressPath()); err != nil {
		return err
	}
	return corestorage.ReplaceFile(s.logPath(), nil, corestorage.FileMode)
}

// Launch describes an updater run toward target that writes its log,
// progress, and done marker into this store's files.
func (s *Store) Launch(installDir, target string, kind service.UpdateKind) service.UpdaterLaunch {
	return service.UpdaterLaunch{
		InstallDir:   installDir,
		Target:       target,
		Kind:         kind,
		LogPath:      s.logPath(),
		DonePath:     s.donePath(),
		ProgressPath: s.progressPath(),
	}
}

// Record returns the run record, or ErrNoRun when no run has been recorded.
func (s *Store) Record() (service.RunRecord, error) {
	var record service.RunRecord
	err := readJSONFile(s.runPath(), &record)
	if errors.Is(err, fs.ErrNotExist) {
		return service.RunRecord{}, server.ErrNoRun
	}
	return record, err
}

// SaveRecord replaces the run record.
func (s *Store) SaveRecord(record service.RunRecord) error {
	return writeJSONFile(s.runPath(), record)
}

// RemoveRecord discards a run.json that Apply wrote before the updater
// finished launching. Apply uses it on the StartUpdater failure path so
// Status does not resurrect a half-written record after Reset ran.
func (s *Store) RemoveRecord() {
	_ = os.Remove(s.runPath())
}

// Done returns the marker the updater writes when it finishes.
func (s *Store) Done() (service.DoneRecord, error) {
	var done service.DoneRecord
	err := readJSONFile(s.donePath(), &done)
	return done, err
}

// Progress returns the updater's last reported phase.
func (s *Store) Progress() (service.Progress, error) {
	var progress service.Progress
	err := readJSONFile(s.progressPath(), &progress)
	return progress, err
}

// SaveProgress replaces the reported phase.
func (s *Store) SaveProgress(progress service.Progress) error {
	return writeJSONFile(s.progressPath(), progress)
}

// RemoveProgress discards the reported phase, if any.
func (s *Store) RemoveProgress() {
	_ = os.Remove(s.progressPath())
}

// Log returns up to the last LogTailBytes of the updater's output and the
// log's modification time, or an empty log when it cannot be read.
func (s *Store) Log() service.RunLog {
	file, err := os.Open(s.logPath())
	if err != nil {
		return service.RunLog{}
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return service.RunLog{}
	}
	if size := info.Size(); size > server.LogTailBytes {
		if _, err := file.Seek(size-server.LogTailBytes, io.SeekStart); err != nil {
			return service.RunLog{}
		}
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return service.RunLog{}
	}
	return service.RunLog{Text: string(data), UpdatedAt: info.ModTime().Unix()}
}

// Maintenance returns the marker an infrastructure job writes while it owns
// the maintenance window. The store only reads it; the job writes and removes
// it.
func (s *Store) Maintenance() (service.MaintenanceMarker, error) {
	var marker service.MaintenanceMarker
	err := readJSONFile(s.maintenancePath(), &marker)
	return marker, err
}

// runPath is the run record's file.
func (s *Store) runPath() string { return filepath.Join(s.dir, server.RunFile) }

// donePath is the done marker's file.
func (s *Store) donePath() string { return filepath.Join(s.dir, server.DoneFile) }

// logPath is the updater's log file.
func (s *Store) logPath() string { return filepath.Join(s.dir, server.LogFile) }

// progressPath is the reported phase's file.
func (s *Store) progressPath() string { return filepath.Join(s.dir, server.ProgressFile) }

// maintenancePath is the maintenance marker's file.
func (s *Store) maintenancePath() string { return filepath.Join(s.dir, server.MaintenanceFile) }

// removeIfPresent removes path, treating a missing file as removed.
func removeIfPresent(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// readJSONFile decodes the JSON file at path into value.
func readJSONFile(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

// writeJSONFile replaces the file at path with value as JSON.
func writeJSONFile(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return corestorage.ReplaceFile(path, data, corestorage.FileMode)
}
