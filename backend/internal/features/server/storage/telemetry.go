package storage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/server"
	"github.com/futrx-com/remote.futrx.com/internal/features/server/service"
)

var _ service.TelemetryStore = (*TelemetryStore)(nil)

// TelemetryStore persists the pseudonymous installation ID and the last
// version-report attempt in DATA_DIR/telemetry/.
type TelemetryStore struct {
	dir string

	mu             sync.Mutex
	installationID string
}

// persistedAttempt is the JSON form of the last report attempt.
type persistedAttempt struct {
	Version         string `json:"version"`
	LastAttemptUnix int64  `json:"lastAttemptUnix"`
}

// NewTelemetryStore returns a TelemetryStore that keeps its files in
// dataDir/telemetry.
func NewTelemetryStore(dataDir string) *TelemetryStore {
	return &TelemetryStore{dir: filepath.Join(dataDir, server.TelemetryDir)}
}

// InstallationID returns the installation's pseudonymous ID. The first call
// reads it from disk, or creates and stores a new random one when it is
// missing or invalid; later calls reuse it.
func (s *TelemetryStore) InstallationID() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.installationID != "" {
		return s.installationID, nil
	}

	installationID, err := readInstallationID(s.identityPath())
	if err == nil {
		s.installationID = installationID
		return installationID, nil
	}
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, server.ErrInvalidInstallationID) {
		return "", err
	}

	randomBytes := make([]byte, server.InstallationIDBytes)
	if _, err := io.ReadFull(rand.Reader, randomBytes); err != nil {
		return "", err
	}
	installationID = hex.EncodeToString(randomBytes)
	if err := os.MkdirAll(s.dir, corestorage.DirMode); err != nil {
		return "", err
	}
	if err := corestorage.ReplaceFile(s.identityPath(), []byte(installationID), corestorage.FileMode); err != nil {
		return "", err
	}
	s.installationID = installationID
	return installationID, nil
}

// LastAttempt returns the last report attempt. A missing or malformed record
// is reported as no attempt.
func (s *TelemetryStore) LastAttempt() (service.ReportAttempt, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.attemptPath())
	if errors.Is(err, os.ErrNotExist) {
		return service.ReportAttempt{}, false, nil
	}
	if err != nil {
		return service.ReportAttempt{}, false, err
	}
	var persisted persistedAttempt
	if err := json.Unmarshal(raw, &persisted); err != nil || persisted.Version == "" || persisted.LastAttemptUnix <= 0 {
		return service.ReportAttempt{}, false, nil
	}
	return service.ReportAttempt{
		Version: persisted.Version,
		At:      time.Unix(persisted.LastAttemptUnix, 0),
	}, true, nil
}

// SaveAttempt replaces the last report attempt.
func (s *TelemetryStore) SaveAttempt(attempt service.ReportAttempt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, corestorage.DirMode); err != nil {
		return err
	}
	return writeJSONFile(s.attemptPath(), persistedAttempt{
		Version:         attempt.Version,
		LastAttemptUnix: attempt.At.Unix(),
	})
}

// identityPath is the installation ID's file.
func (s *TelemetryStore) identityPath() string {
	return filepath.Join(s.dir, server.InstallationIDFile)
}

// attemptPath is the last report attempt's file.
func (s *TelemetryStore) attemptPath() string {
	return filepath.Join(s.dir, server.VersionReportFile)
}

// readInstallationID reads the installation ID at path, returning
// ErrInvalidInstallationID when it is not InstallationIDLength lowercase
// hexadecimal characters.
func readInstallationID(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	installationID := string(raw)
	if len(installationID) != server.InstallationIDLength {
		return "", fmt.Errorf("%w: invalid length", server.ErrInvalidInstallationID)
	}
	for _, character := range installationID {
		if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
			return "", fmt.Errorf("%w: invalid format", server.ErrInvalidInstallationID)
		}
	}
	return installationID, nil
}
