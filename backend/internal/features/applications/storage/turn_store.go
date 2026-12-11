package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications"
	"github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
)

// TurnStore retains generic turn receipts independently of application process data.
// Names are hashed so caller-supplied request IDs never become filesystem paths.
type TurnStore struct {
	root string
	mu   sync.Mutex
}

var _ service.AgentTurnRepository = (*TurnStore)(nil)

// NewTurnStore keeps receipts under <dataDir>/application-turns.
func NewTurnStore(dataDir string) *TurnStore {
	return &TurnStore{root: filepath.Join(dataDir, applications.TurnsDir)}
}

// Get returns the receipt of one request of an installed copy.
func (s *TurnStore) Get(ctx context.Context, id, request string) (service.AgentTurnRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return service.AgentTurnRecord{}, false, err
	}
	data, err := os.ReadFile(s.filename(id, request))
	if errors.Is(err, os.ErrNotExist) {
		return service.AgentTurnRecord{}, false, nil
	}
	if err != nil {
		return service.AgentTurnRecord{}, false, err
	}
	var record service.AgentTurnRecord
	err = json.Unmarshal(data, &record)
	return record, err == nil, err
}

// Put writes a receipt and syncs the directories that hold it.
func (s *TurnStore) Put(ctx context.Context, id string, record service.AgentTurnRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	dir := s.directory(id)
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return err
	}
	if err := corestorage.ReplaceFile(s.filename(id, record.Request.RequestID), data, corestorage.FileMode); err != nil {
		return err
	}
	// Persist newly created directory entries as well as the receipt rename.
	for _, directory := range []string{dir, s.root, filepath.Dir(s.root)} {
		if err := corestorage.SyncDir(directory); err != nil {
			return err
		}
	}
	return nil
}

// Delete removes the receipt of one request.
func (s *TurnStore) Delete(ctx context.Context, id, request string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	err := os.Remove(s.filename(id, request))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return corestorage.SyncDir(s.directory(id))
}

// Remove removes every receipt of an installed copy.
func (s *TurnStore) Remove(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.RemoveAll(s.directory(id)); err != nil {
		return err
	}
	if _, err := os.Stat(s.root); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return corestorage.SyncDir(s.root)
}

// directory is the folder holding an installed copy's receipts.
func (s *TurnStore) directory(id string) string { return filepath.Join(s.root, digest(id)) }

// filename is the file holding the receipt of one request.
func (s *TurnStore) filename(id, request string) string {
	return filepath.Join(s.directory(id), digest(request)+".json")
}

// digest is the hex SHA-256 of value, which names receipt files and folders.
func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
