package fileauth

// The harness keeps its agent API keys and agent accounts in their own files
// in DATA_DIR. They lived beside the auth files, which moved to
// internal/features/auth/storage.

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
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

const (
	agentAPIKeysFile  = "agent-api-keys.json"
	agentAccountsFile = "agent-accounts.json"
)

type agentAccountsDocument struct {
	Version   int                               `json:"version"`
	Providers map[string]harnessauth.AccountSet `json:"providers"`
}

type Store struct {
	dataDir string
	mu      sync.Mutex
}

func New(dataDir string) *Store {
	return &Store{dataDir: dataDir}
}

func (s *Store) HarnessAPIKey(ctx context.Context, provider harnessservice.ProviderID) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	default:
	}
	if provider == "" {
		return "", errors.New("agent provider is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.agentAPIKeysLocked()
	if err != nil {
		return "", err
	}
	return keys[string(provider)], nil
}

func (s *Store) SaveHarnessAPIKey(ctx context.Context, provider harnessservice.ProviderID, key string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	key = strings.TrimSpace(key)
	if provider == "" || key == "" {
		return errors.New("agent provider and API key are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.agentAPIKeysLocked()
	if err != nil {
		return err
	}
	keys[string(provider)] = key
	return s.writeJSONLocked(agentAPIKeysFile, keys)
}

func (s *Store) DeleteHarnessAPIKey(ctx context.Context, provider harnessservice.ProviderID) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if provider == "" {
		return errors.New("agent provider is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	keys, err := s.agentAPIKeysLocked()
	if err != nil {
		return err
	}
	delete(keys, string(provider))
	return s.writeJSONLocked(agentAPIKeysFile, keys)
}

func (s *Store) agentAPIKeysLocked() (map[string]string, error) {
	data, err := os.ReadFile(filepath.Join(s.dataDir, agentAPIKeysFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return make(map[string]string), nil
		}
		return nil, fmt.Errorf("read %s: %w", agentAPIKeysFile, err)
	}
	keys := make(map[string]string)
	if err := json.Unmarshal(data, &keys); err != nil {
		return nil, fmt.Errorf("parse %s: %w", agentAPIKeysFile, err)
	}
	return keys, nil
}

func (s *Store) HarnessAccounts(ctx context.Context, provider harnessservice.ProviderID) (harnessauth.AccountSet, error) {
	select {
	case <-ctx.Done():
		return harnessauth.AccountSet{}, ctx.Err()
	default:
	}
	if provider == "" {
		return harnessauth.AccountSet{}, errors.New("agent provider is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	document, err := s.agentAccountsLocked()
	if err != nil {
		return harnessauth.AccountSet{}, err
	}
	return document.Providers[string(provider)].Clone(), nil
}

func (s *Store) SaveHarnessAccounts(ctx context.Context, provider harnessservice.ProviderID, accounts harnessauth.AccountSet) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if provider == "" {
		return errors.New("agent provider is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	document, err := s.agentAccountsLocked()
	if err != nil {
		return err
	}
	document.Providers[string(provider)] = accounts.Clone()
	return s.writeJSONLocked(agentAccountsFile, document)
}

func (s *Store) agentAccountsLocked() (agentAccountsDocument, error) {
	document := agentAccountsDocument{Version: 1, Providers: make(map[string]harnessauth.AccountSet)}
	data, err := os.ReadFile(filepath.Join(s.dataDir, agentAccountsFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return document, nil
		}
		return agentAccountsDocument{}, fmt.Errorf("read %s: %w", agentAccountsFile, err)
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return agentAccountsDocument{}, fmt.Errorf("parse %s: %w", agentAccountsFile, err)
	}
	if document.Version != 1 {
		return agentAccountsDocument{}, fmt.Errorf("parse %s: unsupported version %d", agentAccountsFile, document.Version)
	}
	if document.Providers == nil {
		document.Providers = make(map[string]harnessauth.AccountSet)
	}
	return document, nil
}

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
