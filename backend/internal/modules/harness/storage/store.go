// Package storage keeps the harness's files in the data directory: each
// provider's API key and saved accounts, and the last plan-limit reading of
// each provider account. Only the harness's service opens it.
package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
)

// Store keeps each provider's API key in harness.APIKeysFile and its saved
// accounts in harness.AccountsFile, both in the data directory. The files
// hold credentials, so they are written with corestorage.FileMode.
type Store struct {
	dataDir string
	mu      sync.Mutex
}

// accountsDocument is the content of harness.AccountsFile: every provider's
// saved accounts, keyed by provider ID.
type accountsDocument struct {
	Owners    harness.AccountOwners         `json:"owners,omitempty"`
	Version   int                           `json:"version"`
	Providers map[string]harness.AccountSet `json:"providers"`
}

// New returns a Store over the files in dataDir. Nothing is read until a
// method needs it, and the folder is created on the first write.
func New(dataDir string) *Store {
	return &Store{dataDir: dataDir}
}

// HarnessAPIKey returns provider's API key, or "" when none is saved.
func (s *Store) HarnessAPIKey(ctx context.Context, provider harness.ProviderID) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if provider == "" {
		return "", errors.New("agent provider is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.apiKeysLocked()
	if err != nil {
		return "", err
	}
	return keys[string(provider)], nil
}

// SaveHarnessAPIKey saves key, trimmed, as provider's API key.
func (s *Store) SaveHarnessAPIKey(ctx context.Context, provider harness.ProviderID, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	key = strings.TrimSpace(key)
	if provider == "" || key == "" {
		return errors.New("agent provider and API key are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.apiKeysLocked()
	if err != nil {
		return err
	}
	keys[string(provider)] = key
	return s.writeJSONLocked(harness.APIKeysFile, keys)
}

// DeleteHarnessAPIKey removes provider's API key.
func (s *Store) DeleteHarnessAPIKey(ctx context.Context, provider harness.ProviderID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if provider == "" {
		return errors.New("agent provider is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.apiKeysLocked()
	if err != nil {
		return err
	}
	delete(keys, string(provider))
	return s.writeJSONLocked(harness.APIKeysFile, keys)
}

// HarnessAccounts returns a copy of provider's saved accounts, empty when it
// has none.
func (s *Store) HarnessAccounts(ctx context.Context, provider harness.ProviderID) (harness.AccountSet, error) {
	if err := ctx.Err(); err != nil {
		return harness.AccountSet{}, err
	}
	if provider == "" {
		return harness.AccountSet{}, errors.New("agent provider is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	document, err := s.accountsLocked()
	if err != nil {
		return harness.AccountSet{}, err
	}
	return document.Providers[string(provider)].Clone(), nil
}

// SaveHarnessAccounts replaces provider's saved accounts with a copy of
// accounts.
func (s *Store) SaveHarnessAccounts(ctx context.Context, provider harness.ProviderID, accounts harness.AccountSet) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if provider == "" {
		return errors.New("agent provider is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	document, err := s.accountsLocked()
	if err != nil {
		return err
	}
	document.Providers[string(provider)] = accounts.Clone()
	return s.writeJSONLocked(harness.AccountsFile, document)
}

// Owners loads the ownership index from the same document as the accounts.
func (s *Store) Owners() (harness.AccountOwners, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.accountsLocked()
	return doc.Owners, err
}

// SaveOwners commits assignments and an optional provider update together.
// A concurrent credential write cannot replace an assignment with an old copy.
func (s *Store) SaveOwners(ctx context.Context, owners harness.AccountOwners, provider harness.ProviderID, set *harness.AccountSet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	doc, err := s.accountsLocked()
	if err != nil {
		return err
	}
	if set != nil {
		doc.Providers[string(provider)] = set.Clone()
	}
	doc.Owners = owners
	return s.writeJSONLocked(harness.AccountsFile, doc)
}

// apiKeysLocked reads harness.APIKeysFile, which is empty when the file does
// not exist. The caller holds s.mu.
func (s *Store) apiKeysLocked() (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(s.dataDir, harness.APIKeysFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return make(map[string]string), nil
		}
		return nil, fmt.Errorf("read %s: %w", harness.APIKeysFile, err)
	}
	keys := make(map[string]string)
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, fmt.Errorf("parse %s: %w", harness.APIKeysFile, err)
	}
	return keys, nil
}

// accountsLocked reads harness.AccountsFile, which is empty when the file
// does not exist and an error when it has another version. The caller holds
// s.mu.
func (s *Store) accountsLocked() (accountsDocument, error) {
	document := accountsDocument{Version: harness.AccountsFileVersion, Providers: make(map[string]harness.AccountSet)}
	data, err := os.ReadFile(filepath.Join(s.dataDir, harness.AccountsFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return document, nil
		}
		return accountsDocument{}, fmt.Errorf("read %s: %w", harness.AccountsFile, err)
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return accountsDocument{}, fmt.Errorf("parse %s: %w", harness.AccountsFile, err)
	}
	if document.Version != harness.AccountsFileVersion {
		return accountsDocument{}, fmt.Errorf("parse %s: unsupported version %d", harness.AccountsFile, document.Version)
	}
	if document.Providers == nil {
		document.Providers = make(map[string]harness.AccountSet)
	}
	return document, nil
}

// writeJSONLocked replaces the file name in the data directory with value as
// indented JSON, creating the folder first. The caller holds s.mu.
func (s *Store) writeJSONLocked(name string, value any) error {
	if err := os.MkdirAll(s.dataDir, corestorage.DirMode); err != nil {
		return err
	}
	return corestorage.ReplaceFileWith(filepath.Join(s.dataDir, name), corestorage.FileMode, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(value)
	})
}
