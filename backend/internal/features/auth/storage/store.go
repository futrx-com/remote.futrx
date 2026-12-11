package storage

import (
	"context"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// Store keeps the auth files in DATA_DIR: the Google OAuth configuration,
// the local administrator's credential, the first-boot setup token, and the
// session signing key. It implements service.Store.
type Store struct {
	dataDir string
	mu      sync.Mutex
}

// setupTokenRecord is the file-owned representation of auth's setup-token
// state. JSON field names are persistence details and do not leak into the
// service model.
type setupTokenRecord struct {
	Hash      string    `json:"hash"`
	ExpiresAt time.Time `json:"expiresAt"`
	Used      bool      `json:"used"`
}

// New returns a Store over dataDir.
func New(dataDir string) *Store {
	return &Store{dataDir: dataDir}
}

// OAuthConfig returns the saved Google OAuth configuration, or
// ErrOAuthConfigNotFound when none has been saved.
func (s *Store) OAuthConfig(ctx context.Context) (service.OAuthConfig, error) {
	select {
	case <-ctx.Done():
		return service.OAuthConfig{}, ctx.Err()
	default:
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.oauthConfigLocked()
}

// oauthConfigLocked reads oauth.json. The caller holds s.mu.
func (s *Store) oauthConfigLocked() (service.OAuthConfig, error) {
	data, err := os.ReadFile(filepath.Join(s.dataDir, "oauth.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return service.OAuthConfig{}, auth.ErrOAuthConfigNotFound
		}
		return service.OAuthConfig{}, fmt.Errorf("read oauth.json: %w", err)
	}
	var cfg service.OAuthConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return service.OAuthConfig{}, fmt.Errorf("parse oauth.json: %w", err)
	}
	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
		return service.OAuthConfig{}, errors.New("oauth.json present but missing googleClientId or googleClientSecret")
	}
	return cfg, nil
}

// SaveOAuthConfig replaces the Google OAuth configuration.
func (s *Store) SaveOAuthConfig(ctx context.Context, cfg service.OAuthConfig) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	cfg.GoogleClientID = strings.TrimSpace(cfg.GoogleClientID)
	cfg.GoogleClientSecret = strings.TrimSpace(cfg.GoogleClientSecret)
	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
		return auth.ErrInvalidOAuthConfig
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeJSONLocked("oauth.json", cfg)
}

// LocalAdmin returns the local administrator's credential, or nil when
// nobody has claimed the server.
func (s *Store) LocalAdmin(ctx context.Context) (*service.LocalAdminCredential, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.localAdminLocked()
}

// localAdminLocked reads local-admin.json. The caller holds s.mu.
func (s *Store) localAdminLocked() (*service.LocalAdminCredential, error) {
	data, err := os.ReadFile(filepath.Join(s.dataDir, "local-admin.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read local-admin.json: %w", err)
	}
	var credential service.LocalAdminCredential
	if err := json.Unmarshal(data, &credential); err != nil {
		return nil, fmt.Errorf("parse local-admin.json: %w", err)
	}
	credential.Email = strings.ToLower(strings.TrimSpace(credential.Email))
	if credential.Email == "" || credential.PasswordHash == "" {
		return nil, errors.New("local-admin.json is incomplete")
	}
	return &credential, nil
}

// CreateLocalAdmin saves the local administrator's credential, or returns
// ErrLocalAdminAlreadyClaimed when one already exists.
func (s *Store) CreateLocalAdmin(ctx context.Context, credential service.LocalAdminCredential) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	credential.Email = strings.ToLower(strings.TrimSpace(credential.Email))
	if credential.Email == "" || credential.PasswordHash == "" {
		return errors.New("local admin credential is incomplete")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(filepath.Join(s.dataDir, "local-admin.json")); err == nil {
		return auth.ErrLocalAdminAlreadyClaimed
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return s.writeJSONLocked("local-admin.json", credential)
}

// DeleteLocalAdmin removes the local administrator's credential only when it
// still equals expected, to compensate a failed claim.
func (s *Store) DeleteLocalAdmin(ctx context.Context, expected service.LocalAdminCredential) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	expected.Email = strings.ToLower(strings.TrimSpace(expected.Email))
	if expected.Email == "" || expected.PasswordHash == "" {
		return errors.New("expected local admin credential is incomplete")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.localAdminLocked()
	if err != nil {
		return err
	}
	if current == nil {
		return nil
	}
	if current.Email != expected.Email || current.PasswordHash != expected.PasswordHash {
		return auth.ErrLocalAdminCredentialChanged
	}
	if err := os.Remove(filepath.Join(s.dataDir, "local-admin.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete local-admin.json: %w", err)
	}
	return nil
}

// SetupToken returns the first-boot setup token record, or nil when none has
// been issued.
func (s *Store) SetupToken(ctx context.Context) (*service.SetupTokenRecord, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(s.dataDir, "setup-token.json"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read setup-token.json: %w", err)
	}
	var record setupTokenRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, fmt.Errorf("parse setup-token.json: %w", err)
	}
	if record.Hash == "" {
		return nil, errors.New("setup-token.json is incomplete")
	}
	return &service.SetupTokenRecord{
		Hash:      record.Hash,
		ExpiresAt: record.ExpiresAt,
		Used:      record.Used,
	}, nil
}

// SaveSetupToken overwrites any existing record, which is what makes a
// restart or a CLI reissue rotate the token rather than accumulate several
// live ones.
func (s *Store) SaveSetupToken(ctx context.Context, record service.SetupTokenRecord) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if record.Hash == "" {
		return errors.New("setup token record is incomplete")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeJSONLocked("setup-token.json", setupTokenRecord{
		Hash:      record.Hash,
		ExpiresAt: record.ExpiresAt,
		Used:      record.Used,
	})
}

// SessionKey returns the key that signs sessions, generating and saving it
// on first use.
func (s *Store) SessionKey(ctx context.Context) ([]byte, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dataDir, corestorage.DirMode); err != nil {
		return nil, err
	}
	keyPath := filepath.Join(s.dataDir, "session.key")
	sessionKey, err := os.ReadFile(keyPath)
	if err == nil {
		return sessionKey, nil
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read session.key: %w", err)
	}

	sessionKey = make([]byte, 32)
	if _, err := crand.Read(sessionKey); err != nil {
		return nil, fmt.Errorf("gen session key: %w", err)
	}
	if err := os.WriteFile(keyPath, sessionKey, corestorage.FileMode); err != nil {
		return nil, fmt.Errorf("write session.key: %w", err)
	}
	return sessionKey, nil
}

// writeJSONLocked replaces the named file in DATA_DIR with value as indented
// JSON. The caller holds s.mu.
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
