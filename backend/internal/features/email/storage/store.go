// Package storage is file-backed storage for the server's single SMTP
// configuration, at <dataDir>/smtp.json, mode 0600. The file's absence -
// Configuration returns (nil, nil) - is the correct "not configured" state,
// not an error.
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
	"github.com/futrx-com/remote.futrx.com/internal/features/email"
	"github.com/futrx-com/remote.futrx.com/internal/features/email/service"
)

var _ service.ConfigurationStore = (*Store)(nil)

// Store keeps the SMTP configuration in one JSON file and serializes every
// read and write of it.
type Store struct {
	dataDir string
	mu      sync.Mutex
}

// configurationRecord is the private on-disk shape of the SMTP
// configuration. It is intentionally not exported: the application model is
// the public contract, and this record is an implementation detail mapped
// to and from it only at this store's boundary.
type configurationRecord struct {
	Version        int    `json:"version"`
	Host           string `json:"host"`
	Port           uint16 `json:"port"`
	TLSMode        string `json:"tlsMode"`
	Authentication string `json:"authentication"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	FromAddress    string `json:"fromAddress"`
}

// New returns a Store that keeps the configuration in dataDir.
func New(dataDir string) *Store {
	return &Store{dataDir: dataDir}
}

// Configuration reads the stored configuration, or returns (nil, nil) when
// none has been saved.
func (s *Store) Configuration(ctx context.Context) (*service.SMTPConfiguration, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := os.ReadFile(filepath.Join(s.dataDir, email.ConfigurationFile))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var record configurationRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, fmt.Errorf("fileemail: malformed configuration record: %w", err)
	}
	if record.Version != email.ConfigurationRecordVersion {
		return nil, fmt.Errorf("fileemail: unsupported configuration record version %d", record.Version)
	}
	return &service.SMTPConfiguration{
		Host:           record.Host,
		Port:           record.Port,
		TLSMode:        service.TLSMode(record.TLSMode),
		Authentication: service.AuthenticationMode(record.Authentication),
		Username:       record.Username,
		Password:       record.Password,
		FromAddress:    record.FromAddress,
	}, nil
}

// Save replaces the stored configuration with cfg.
func (s *Store) Save(ctx context.Context, cfg service.SMTPConfiguration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeJSONLocked(configurationRecord{
		Version:        email.ConfigurationRecordVersion,
		Host:           cfg.Host,
		Port:           cfg.Port,
		TLSMode:        string(cfg.TLSMode),
		Authentication: string(cfg.Authentication),
		Username:       cfg.Username,
		Password:       cfg.Password,
		FromAddress:    cfg.FromAddress,
	})
}

// Delete removes the stored configuration. Deleting when nothing is stored
// is not an error.
func (s *Store) Delete(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.Remove(filepath.Join(s.dataDir, email.ConfigurationFile)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// writeJSONLocked replaces the configuration file with value as indented
// JSON. The caller holds s.mu.
func (s *Store) writeJSONLocked(value any) error {
	if err := os.MkdirAll(s.dataDir, corestorage.DirMode); err != nil {
		return err
	}
	return corestorage.ReplaceFileWith(filepath.Join(s.dataDir, email.ConfigurationFile), corestorage.FileMode, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		return encoder.Encode(value)
	})
}
