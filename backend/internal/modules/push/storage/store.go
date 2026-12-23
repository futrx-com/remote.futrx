// Package storage persists Web Push registrations, one file per user under
// DATA_DIR/push-subscriptions, and the server's VAPID key pair in
// DATA_DIR/webpush-vapid.json. Every file is replaced through a temporary copy.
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
	"sort"
	"strings"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/push"
)

// Store keeps each user's subscriptions in its own JSON file and the VAPID key
// pair beside them, and serializes every read and write. It implements
// service.Repository.
type Store struct {
	root    string
	dataDir string
	mu      sync.Mutex
}

// userRecord is the on-disk shape of one user's subscriptions file.
type userRecord struct {
	Email         string              `json:"email"`
	Subscriptions []push.Subscription `json:"subscriptions"`
}

// vapidRecord is the on-disk shape of the VAPID key file.
type vapidRecord struct {
	PrivateKey string `json:"privateKey"`
	PublicKey  string `json:"publicKey"`
}

// New returns a Store that keeps its files in dataDir, creating the
// subscriptions folder if it is missing.
func New(dataDir string) (*Store, error) {
	root := filepath.Join(dataDir, push.SubscriptionsDir)
	if err := os.MkdirAll(root, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create push subscriptions dir: %w", err)
	}
	return &Store{root: root, dataDir: dataDir}, nil
}

// List returns the user's subscriptions, or none when they have never
// registered a device.
func (s *Store) List(ctx context.Context, email string) ([]push.Subscription, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.read(email)
	if err != nil {
		return nil, err
	}
	active := record.Subscriptions[:0]
	for _, device := range record.Subscriptions {
		if device.IsExpo() {
			owner, err := os.ReadFile(s.expoOwnerPath(device.Endpoint))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if string(owner) != push.NormalizeEmail(email) {
				continue
			}
		}
		active = append(active, device)
	}
	return active, nil
}

// Save stores subscription for the user, replacing the one with the same
// endpoint, and keeps the file ordered by creation time.
func (s *Store) Save(ctx context.Context, email string, subscription push.Subscription) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.read(email)
	if err != nil {
		return err
	}
	record.Email = push.NormalizeEmail(email)

	replaced := false
	for index, existing := range record.Subscriptions {
		if existing.Endpoint == subscription.Endpoint {
			record.Subscriptions[index] = subscription
			replaced = true
			break
		}
	}
	if !replaced {
		record.Subscriptions = append(record.Subscriptions, subscription)
	}
	sort.SliceStable(record.Subscriptions, func(i, j int) bool {
		return record.Subscriptions[i].CreatedAt < record.Subscriptions[j].CreatedAt
	})
	if err := s.write(email, record); err != nil {
		return err
	}
	if subscription.IsExpo() {
		return corestorage.ReplaceFile(s.expoOwnerPath(subscription.Endpoint), []byte(record.Email), corestorage.FileMode)
	}
	return nil
}

// Delete removes the user's subscription with endpoint, and the user's file
// once it holds none. Deleting an unknown endpoint is not an error.
func (s *Store) Delete(ctx context.Context, email, endpoint string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	record, err := s.read(email)
	if err != nil {
		return err
	}
	kept := record.Subscriptions[:0]
	for _, subscription := range record.Subscriptions {
		if subscription.Endpoint != endpoint {
			kept = append(kept, subscription)
		}
	}
	if len(kept) == len(record.Subscriptions) {
		return nil
	}
	record.Subscriptions = kept

	if len(record.Subscriptions) == 0 {
		return s.removeUserRecord(email)
	}
	return s.write(email, record)
}

// DeleteAll removes every device registration for one account. The operation
// is idempotent so account-removal cleanup can be retried safely.
func (s *Store) DeleteAll(ctx context.Context, email string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.removeUserRecord(email)
}

// VAPIDKeys loads the application server key pair, minting one on first use.
// Both halves are base64url; the public half is handed to browsers. Only the
// wiring calls it, to build the Web Push client.
func (s *Store) VAPIDKeys(generate func() (private string, public string, err error)) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	path := filepath.Join(s.dataDir, push.VAPIDKeyFile)
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		var record vapidRecord
		if err := json.Unmarshal(data, &record); err != nil {
			return "", "", fmt.Errorf("parse vapid keys: %w", err)
		}
		if strings.TrimSpace(record.PrivateKey) == "" {
			return "", "", errors.New("vapid key file has no private key")
		}
		return record.PrivateKey, record.PublicKey, nil
	case !errors.Is(err, os.ErrNotExist):
		return "", "", fmt.Errorf("read vapid keys: %w", err)
	}

	private, public, err := generate()
	if err != nil {
		return "", "", err
	}
	encoded, err := json.MarshalIndent(vapidRecord{PrivateKey: private, PublicKey: public}, "", "  ")
	if err != nil {
		return "", "", fmt.Errorf("marshal vapid keys: %w", err)
	}
	if err := corestorage.ReplaceFile(path, encoded, corestorage.FileMode); err != nil {
		return "", "", fmt.Errorf("save vapid keys: %w", err)
	}
	return private, public, nil
}

// removeUserRecord deletes the user's file. A missing file is not an error.
func (s *Store) removeUserRecord(email string) error {
	path, err := s.path(email)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove push subscriptions: %w", err)
	}
	return nil
}

// read returns the user's record, or an empty one when the user has no file.
func (s *Store) read(email string) (userRecord, error) {
	path, err := s.path(email)
	if err != nil {
		return userRecord{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return userRecord{Email: push.NormalizeEmail(email)}, nil
		}
		return userRecord{}, fmt.Errorf("read push subscriptions: %w", err)
	}
	var record userRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return userRecord{}, fmt.Errorf("parse push subscriptions: %w", err)
	}
	return record, nil
}

// write replaces the user's file with record as indented JSON.
func (s *Store) write(email string, record userRecord) error {
	path, err := s.path(email)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal push subscriptions: %w", err)
	}
	if err := os.MkdirAll(s.root, corestorage.DirMode); err != nil {
		return fmt.Errorf("create push subscriptions dir: %w", err)
	}
	if err := corestorage.ReplaceFile(path, data, corestorage.FileMode); err != nil {
		return fmt.Errorf("save push subscriptions: %w", err)
	}
	return nil
}

// path hashes the email so a directory listing does not enumerate the users of
// this server, matching the user-settings store.
func (s *Store) path(email string) (string, error) {
	normalized := push.NormalizeEmail(email)
	if normalized == "" {
		return "", push.ErrInvalidIdentity
	}
	sum := sha256.Sum256([]byte(normalized))
	return filepath.Join(s.root, "sha256-"+hex.EncodeToString(sum[:])+".json"), nil
}

// Expo tokens are installation-wide. Only the most recently registered account
// on this server can receive notifications at a given token.
func (s *Store) expoOwnerPath(token string) string {
	sum := sha256.Sum256([]byte(token))
	return filepath.Join(s.root, "expo-owner-"+hex.EncodeToString(sum[:]))
}
