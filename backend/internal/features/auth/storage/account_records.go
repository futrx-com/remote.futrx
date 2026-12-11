package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
)

// accountRecords owns the common file lifecycle for account-scoped records,
// one typed JSON record per account named by its normalized, hashed email. The
// directory and record names keep capability-specific paths and error text
// intact while centralizing the persistence mechanics.
type accountRecords[T any] struct {
	root       string
	directory  string
	recordName string
	mu         sync.Mutex
}

// newAccountRecords returns account records kept in dataDir/directory,
// creating the folder if it is missing. recordName names the record in errors.
func newAccountRecords[T any](dataDir, directory, recordName string) (*accountRecords[T], error) {
	root := filepath.Join(dataDir, directory)
	if err := os.MkdirAll(root, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create %s dir: %w", directory, err)
	}
	return &accountRecords[T]{
		root:       root,
		directory:  directory,
		recordName: recordName,
	}, nil
}

// Get returns the record for email, or nil when the account has none.
func (s *accountRecords[T]) Get(ctx context.Context, email string) (*T, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	path, err := s.path(email)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read %s: %w", s.recordName, err)
	}
	var record T
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.recordName, err)
	}
	return &record, nil
}

// Save replaces the record for email through a temporary file.
func (s *accountRecords[T]) Save(ctx context.Context, email string, record T) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	path, err := s.path(email)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", s.recordName, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(s.root, corestorage.DirMode); err != nil {
		return fmt.Errorf("create %s dir: %w", s.directory, err)
	}
	if err := corestorage.ReplaceFile(path, data, corestorage.FileMode); err != nil {
		return fmt.Errorf("save %s: %w", s.recordName, err)
	}
	return nil
}

// Delete removes the record for email. A missing record is not an error.
func (s *accountRecords[T]) Delete(ctx context.Context, email string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	path, err := s.path(email)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete %s: %w", s.recordName, err)
	}
	return nil
}

// path returns the file that holds the record for email, named by the
// SHA-256 of the normalized address.
func (s *accountRecords[T]) path(email string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(email))
	if value == "" {
		return "", errors.New("email is required")
	}
	sum := sha256.Sum256([]byte(value))
	return filepath.Join(s.root, hex.EncodeToString(sum[:])+".json"), nil
}
