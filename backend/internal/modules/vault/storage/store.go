package storage

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// Store keeps each project's protected secrets in one private JSON file. The
// values in it are encrypted with a key kept in a file of its own.
type Store struct {
	root   string
	sealer *sealer

	mu    sync.Mutex
	locks map[vault.ProjectID]*sync.Mutex
}

// record is one stored secret: its settings and its encrypted value.
type record struct {
	vault.Secret
	Sealed []byte `json:"sealed"`
}

// New opens the vault folder in dataDir. The encryption key is read from
// keyPath, and created there when the first value is saved.
func New(dataDir, keyPath string) (*Store, error) {
	dir := filepath.Join(dataDir, "vault")
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create vault dir: %w", err)
	}
	if err := os.Chmod(dir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("protect vault dir: %w", err)
	}
	return &Store{root: dir, sealer: &sealer{path: keyPath}, locks: map[vault.ProjectID]*sync.Mutex{}}, nil
}

// List returns a project's secrets in key order, without their values.
func (s *Store) List(_ context.Context, id vault.ProjectID) ([]vault.Secret, error) {
	defer s.lock(id)()
	records, err := s.load(id)
	if err != nil {
		return nil, err
	}
	secrets := make([]vault.Secret, 0, len(records))
	for _, stored := range records {
		secrets = append(secrets, stored.Secret)
	}
	sort.Slice(secrets, func(i, j int) bool { return secrets[i].Key < secrets[j].Key })
	return secrets, nil
}

// Reveal returns one secret together with its value, read as one, so the
// value is never sent to a site it was not saved for.
func (s *Store) Reveal(_ context.Context, id vault.ProjectID, key string) (vault.Secret, string, error) {
	defer s.lock(id)()
	records, err := s.load(id)
	if err != nil {
		return vault.Secret{}, "", err
	}
	stored, ok := records[key]
	if !ok {
		return vault.Secret{}, "", vault.ErrNotFound
	}
	value, err := s.sealer.open(stored.Sealed, destination(id, stored.Secret))
	return stored.Secret, value, err
}

// Update saves the secret change returns for the project's current ones. An
// empty value keeps the stored value, which only stays readable while the
// secret keeps its destination.
func (s *Store) Update(
	_ context.Context,
	id vault.ProjectID,
	change func(current map[string]vault.Secret) (next vault.Secret, value string, err error),
) (vault.Secret, error) {
	defer s.lock(id)()
	records, err := s.load(id)
	if err != nil {
		return vault.Secret{}, err
	}
	next, value, err := change(settings(records))
	if err != nil {
		return vault.Secret{}, err
	}
	sealed := records[next.Key].Sealed
	if value != "" {
		if sealed, err = s.sealer.seal(value, destination(id, next)); err != nil {
			return vault.Secret{}, err
		}
	}
	records[next.Key] = record{Secret: next, Sealed: sealed}
	return next, s.save(id, records)
}

// Delete removes one secret and reports vault.ErrNotFound when it is absent.
// It calls before with the project's current secrets first.
func (s *Store) Delete(_ context.Context, id vault.ProjectID, key string, before func(current map[string]vault.Secret)) error {
	defer s.lock(id)()
	records, err := s.load(id)
	if err != nil {
		return err
	}
	if _, ok := records[key]; !ok {
		return vault.ErrNotFound
	}
	before(settings(records))
	delete(records, key)
	return s.save(id, records)
}

// DeleteAll removes every secret of a project.
func (s *Store) DeleteAll(_ context.Context, id vault.ProjectID) error {
	defer s.lock(id)()
	return s.save(id, nil)
}

// Sign returns a signature of text that only this server can make. It depends
// on the encryption key alone, so it survives restarts and other processes on
// the server make the same. A missing key returns vault.ErrUnreadable.
func (s *Store) Sign(text string) (string, error) {
	sum, err := s.sealer.derive(text)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(sum), nil
}

// lock takes the project's lock and returns the function that releases it.
func (s *Store) lock(id vault.ProjectID) func() {
	s.mu.Lock()
	lock, ok := s.locks[id]
	if !ok {
		lock = &sync.Mutex{}
		s.locks[id] = lock
	}
	s.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}

// path returns a project's file.
func (s *Store) path(id vault.ProjectID) string {
	return filepath.Join(s.root, string(id)+".json")
}

// load reads a project's records while its lock is held.
func (s *Store) load(id vault.ProjectID) (map[string]record, error) {
	raw, err := os.ReadFile(s.path(id))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]record{}, nil
	}
	if err != nil {
		return nil, err
	}
	records := map[string]record{}
	if err := json.Unmarshal(raw, &records); err != nil {
		return nil, fmt.Errorf("parse protected secrets of %s: %w", id, err)
	}
	return records, nil
}

// save replaces a project's file while its lock is held, or removes it when
// there is nothing left to keep.
func (s *Store) save(id vault.ProjectID, records map[string]record) error {
	if len(records) == 0 {
		if err := os.Remove(s.path(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	err := corestorage.ReplaceFileWith(s.path(id), corestorage.FileMode, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(records)
	})
	if err != nil {
		return err
	}
	return corestorage.SyncDir(s.root)
}

// settings returns the secrets of records without their values.
func settings(records map[string]record) map[string]vault.Secret {
	secrets := make(map[string]vault.Secret, len(records))
	for key, stored := range records {
		secrets[key] = stored.Secret
	}
	return secrets
}

// destination names what a value may be used for. It is authenticated with
// the encrypted value, so a value copied to another project, key or site in
// the file no longer decrypts.
func destination(id vault.ProjectID, secret vault.Secret) []byte {
	// Keep the original associated data for existing HTTP records.
	if secret.Protocol != "" {
		// Preserve the two empty slots in the original SSH and database format.
		// App identity and editor metadata are not part of a project login.
		bound, _ := json.Marshal([]any{string(id), secret.Key, secret.Protocol, secret.Host, secret.Port,
			secret.Username, secret.Database, secret.HostKey, "", secret.SMTPPort, "", secret.Revision})
		return bound
	}
	bound, _ := json.Marshal([]string{string(id), secret.Key, secret.BaseURL})
	return bound
}
