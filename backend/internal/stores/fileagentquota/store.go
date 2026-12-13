// Package fileharnessquota stores the last subscription-quota reading from each
// provider account at <dataDir>/agent-quota.json.
//
// Mode 0600 like the other settings stores, though this document holds no
// secret — a percentage, a reset time, and an opaque account ID. The file
// exists so the dashboard has something to show after a restart: readings only
// arrive during a run, so without it an operator who restarts the platform
// sees an empty card until they happen to run an agent.
package fileagentquota

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	harnessquota "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/quota"
)

var _ harnessquota.Repository = (*Store)(nil)

const fileName = "agent-quota.json"

// document is the file's shape. A file written before readings were kept per
// account has no accounts list, so it loads as empty and the next reported
// window replaces it.
type document struct {
	Accounts []harnessquota.AccountQuota `json:"accounts"`
}

type Store struct {
	root string
	mu   sync.Mutex
}

func New(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &Store{root: dataDir}, nil
}

func (s *Store) path() string { return filepath.Join(s.root, fileName) }

// Load returns what was last seen. A missing or unreadable file is an empty
// list, not an error: the readings are a convenience, and refusing to start the
// platform because a cache of percentages will not parse would be absurd.
func (s *Store) Load(ctx context.Context) ([]harnessquota.AccountQuota, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.path())
	if err != nil || len(raw) == 0 {
		return nil, nil
	}
	var saved document
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, nil
	}
	return saved.Accounts, nil
}

func (s *Store) Save(ctx context.Context, readings []harnessquota.AccountQuota) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if readings == nil {
		readings = []harnessquota.AccountQuota{}
	}
	if err := os.MkdirAll(s.root, corestorage.DirMode); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	err := corestorage.ReplaceFileWith(s.path(), corestorage.FileMode, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(document{Accounts: readings})
	})
	if err != nil {
		return fmt.Errorf("save agent quota: %w", err)
	}
	return nil
}
