package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
)

// CredentialStore persists invited password hashes in a private JSON file.
type CredentialStore struct {
	dir  string
	path string

	mu sync.Mutex
}

// NewCredentialStore opens the invited account credentials directory.
func NewCredentialStore(dataDir string) (*CredentialStore, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	return &CredentialStore{dir: dataDir, path: filepath.Join(dataDir, auth.AccountCredentialFile)}, nil
}

// normalizeEmail normalizes a credential lookup key.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// loadLocked never returns a partial map: a file that cannot be read or
// parsed fails every operation, so a write can never overwrite credentials
// that were merely unreadable.
func (s *CredentialStore) loadLocked() (map[string]auth.AccountCredential, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]auth.AccountCredential{}, nil
		}
		return nil, fmt.Errorf("read %s: %w", auth.AccountCredentialFile, err)
	}
	if len(raw) == 0 {
		return map[string]auth.AccountCredential{}, nil
	}
	var stored map[string]auth.AccountCredential
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, fmt.Errorf("parse %s: %w", auth.AccountCredentialFile, err)
	}
	credentials := make(map[string]auth.AccountCredential, len(stored))
	for email, credential := range stored {
		email = normalizeEmail(email)
		if email == "" || credential.PasswordHash == "" {
			return nil, fmt.Errorf("parse %s: incomplete entry", auth.AccountCredentialFile)
		}
		credentials[email] = credential
	}
	return credentials, nil
}

// saveLocked writes the new credential state before publishing it.
func (s *CredentialStore) saveLocked(credentials map[string]auth.AccountCredential) error {
	tmp, err := os.CreateTemp(s.dir, ".account-credentials-*.json.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(credentials); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, s.path)
}

// Get loads one invited credential.
func (s *CredentialStore) Get(ctx context.Context, email string) (*auth.AccountCredential, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	email = normalizeEmail(email)
	if email == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	credentials, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	credential, ok := credentials[email]
	if !ok {
		return nil, nil
	}
	return &credential, nil
}

// Save replaces the credential for one address.
func (s *CredentialStore) Save(ctx context.Context, email string, credential auth.AccountCredential) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	email = normalizeEmail(email)
	if email == "" || credential.PasswordHash == "" || credential.Version < 1 {
		return errors.New("account credential is incomplete")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	credentials, err := s.loadLocked()
	if err != nil {
		return err
	}
	credentials[email] = credential
	return s.saveLocked(credentials)
}

// Delete removes email's credential. Removing one that does not exist is a
// no-op that does not touch the file, so account removal can be retried.
func (s *CredentialStore) Delete(ctx context.Context, email string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	email = normalizeEmail(email)
	if email == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	credentials, err := s.loadLocked()
	if err != nil {
		return err
	}
	if _, ok := credentials[email]; !ok {
		return nil
	}
	delete(credentials, email)
	return s.saveLocked(credentials)
}

// List reads the complete credential map.
func (s *CredentialStore) List(ctx context.Context) (map[string]auth.AccountCredential, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}
