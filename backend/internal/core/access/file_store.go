package access

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
)

var _ Repository = (*FileStore)(nil)

const (
	stateFileName = "permissions.json"
	auditFileName = "permission-audit.jsonl"
)

// FileStore is the file-backed Repository. It keeps the policy in
// DATA_DIR/permissions.json and appends every successful policy mutation to
// DATA_DIR/permission-audit.jsonl. Both files are mode 0600 in a 0700
// directory. One in-process mutex serializes all mutations; the policy is
// small and held in memory after it has been fully validated at startup.
type FileStore struct {
	dir string

	mu    sync.Mutex
	state State

	// appendAudit is a seam so tests can prove a failed audit write prevents
	// the policy mutation.
	appendAudit func(data []byte) error
}

// NewFileStore loads and validates DATA_DIR/permissions.json. An absent file is an
// empty policy. A corrupt file fails startup instead of being ignored, since
// ignoring it would silently drop deny rules.
func NewFileStore(dataDir string) (*FileStore, error) {
	if err := os.MkdirAll(dataDir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create permissions dir: %w", err)
	}
	store := &FileStore{dir: dataDir}
	store.appendAudit = store.appendAuditFile
	state, err := store.readState()
	if err != nil {
		return nil, err
	}
	store.state = state
	return store, nil
}

// statePath returns the path of permissions.json.
func (s *FileStore) statePath() string { return filepath.Join(s.dir, stateFileName) }

// auditPath returns the path of permission-audit.jsonl.
func (s *FileStore) auditPath() string { return filepath.Join(s.dir, auditFileName) }

// readState reads permissions.json, or returns an empty policy when the file
// is absent.
func (s *FileStore) readState() (State, error) {
	raw, err := os.ReadFile(s.statePath())
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, fmt.Errorf("read %s: %w", stateFileName, err)
	}
	var record fileRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return State{}, fmt.Errorf("%w: parse %s: %v", ErrInvalidState, stateFileName, err)
	}
	if record.Version != schemaVersion {
		return State{}, fmt.Errorf("%w: %s has unsupported schema version %d (want %d)",
			ErrInvalidState, stateFileName, record.Version, schemaVersion)
	}
	state := stateFromRecord(record)
	if err := state.ValidateStructure(); err != nil {
		return State{}, fmt.Errorf("%s: %w", stateFileName, err)
	}
	return state, nil
}

// Load returns a private copy of the current policy.
func (s *FileStore) Load(ctx context.Context) (State, error) {
	if err := ctx.Err(); err != nil {
		return State{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Clone(), nil
}

// Mutate applies change under the exclusive lock. The new state is written to
// a temporary file first, the audit events are appended next, and only then is
// the temporary file renamed into place, so a failed audit leaves the policy
// exactly as it was.
func (s *FileStore) Mutate(
	ctx context.Context,
	change func(State) (State, []AuditEvent, error),
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	next, events, err := change(s.state.Clone())
	if err != nil {
		return err
	}
	if len(events) == 0 {
		return nil
	}
	if err := next.ValidateStructure(); err != nil {
		return err
	}

	tmpName, err := s.writeTemp(next)
	if err != nil {
		return err
	}
	published := false
	defer func() {
		if !published {
			_ = os.Remove(tmpName)
		}
	}()

	auditLines, err := encodeAudit(events)
	if err != nil {
		return err
	}
	if err := s.appendAudit(auditLines); err != nil {
		return fmt.Errorf("%w: %v", ErrAuditFailed, err)
	}
	if err := os.Rename(tmpName, s.statePath()); err != nil {
		return fmt.Errorf("publish %s: %w", stateFileName, err)
	}
	published = true
	// Best effort: the state file itself has already been flushed to disk.
	_ = corestorage.SyncDir(s.dir)
	s.state = next.Clone()
	return nil
}

// writeTemp writes state to a new temporary file beside permissions.json and
// returns its path, for the caller to rename into place.
func (s *FileStore) writeTemp(state State) (string, error) {
	data, err := json.MarshalIndent(recordFromState(state), "", "  ")
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(s.dir, ".permissions-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temp %s: %w", stateFileName, err)
	}
	name := tmp.Name()
	fail := func(err error) (string, error) {
		_ = tmp.Close()
		_ = os.Remove(name)
		return "", fmt.Errorf("write temp %s: %w", stateFileName, err)
	}
	if err := tmp.Chmod(corestorage.FileMode); err != nil {
		return fail(err)
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return "", fmt.Errorf("close temp %s: %w", stateFileName, err)
	}
	return name, nil
}

// encodeAudit renders events as permission-audit.jsonl lines.
func encodeAudit(events []AuditEvent) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	for _, event := range events {
		if err := encoder.Encode(auditRecordFromEvent(event)); err != nil {
			return nil, err
		}
	}
	return buffer.Bytes(), nil
}

// appendAuditFile appends data to permission-audit.jsonl and flushes it to
// disk.
func (s *FileStore) appendAuditFile(data []byte) error {
	file, err := os.OpenFile(s.auditPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, corestorage.FileMode)
	if err != nil {
		return err
	}
	if err := file.Chmod(corestorage.FileMode); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
