package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
)

// QuotaStore keeps the last subscription-quota reading from each provider
// account in harness.QuotaFile in the data directory.
//
// The file is written with corestorage.FileMode like the other settings
// files, though it holds no secret: a percentage, a reset time, and an
// opaque account ID. It exists so the dashboard has something to show after
// a restart: readings only arrive during a run, so without it an operator who
// restarts the platform sees an empty card until they happen to run an agent.
type QuotaStore struct {
	root string
	mu   sync.Mutex
}

// quotaDocument is the content of harness.QuotaFile. A file written before
// readings were kept per account has no accounts list, so it loads as empty
// and the next reported window replaces it.
type quotaDocument struct {
	Accounts []harness.AccountQuota `json:"accounts"`
}

// NewQuotaStore returns a QuotaStore over the file in dataDir, creating the
// folder.
func NewQuotaStore(dataDir string) (*QuotaStore, error) {
	if err := os.MkdirAll(dataDir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &QuotaStore{root: dataDir}, nil
}

// Load returns what was last seen. A missing or unreadable file is an empty
// list, not an error: the readings are a convenience, and refusing to start the
// platform because a cache of percentages will not parse would be absurd.
func (s *QuotaStore) Load(ctx context.Context) ([]harness.AccountQuota, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.path())
	if err != nil || len(raw) == 0 {
		return nil, nil
	}
	var saved quotaDocument
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, nil
	}
	return saved.Accounts, nil
}

// Save replaces the saved readings with readings.
func (s *QuotaStore) Save(ctx context.Context, readings []harness.AccountQuota) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if readings == nil {
		readings = []harness.AccountQuota{}
	}
	if err := os.MkdirAll(s.root, corestorage.DirMode); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	err := corestorage.ReplaceFileWith(s.path(), corestorage.FileMode, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(quotaDocument{Accounts: readings})
	})
	if err != nil {
		return fmt.Errorf("save agent quota: %w", err)
	}
	return nil
}

// path returns the file's path.
func (s *QuotaStore) path() string { return filepath.Join(s.root, harness.QuotaFile) }
