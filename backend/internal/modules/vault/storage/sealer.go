package storage

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/vault"
)

// sealer encrypts values with AES-256-GCM under the key in its file. It reads
// the file each time: a value must never be encrypted with a key that is only
// left in memory, because it would be lost with the next restart.
type sealer struct {
	path string
	mu   sync.Mutex
}

// seal encrypts value, bound to the destination it may be used for. It
// creates the key file when there is none yet.
func (s *sealer) seal(value string, destination []byte) ([]byte, error) {
	aead, err := s.cipher(true)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("encrypt protected secret: %w", err)
	}
	return aead.Seal(nonce, nonce, []byte(value), destination), nil
}

// open decrypts what seal returned for the same destination.
func (s *sealer) open(sealed, destination []byte) (string, error) {
	aead, err := s.cipher(false)
	if errors.Is(err, os.ErrNotExist) {
		return "", vault.ErrUnreadable
	}
	if err != nil {
		return "", err
	}
	if len(sealed) < aead.NonceSize() {
		return "", vault.ErrUnreadable
	}
	value, err := aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], destination)
	if err != nil {
		return "", vault.ErrUnreadable
	}
	return string(value), nil
}

// cipher returns the cipher over the key file. With create it writes a new
// key when the file does not exist.
func (s *sealer) cipher(create bool) (cipher.AEAD, error) {
	key, err := s.key(create)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("vault key: %w", err)
	}
	return cipher.NewGCM(block)
}

// derive returns a secret that only this server can compute for label and that
// stays the same as long as the key file does. With create it writes a new key
// when the file does not exist.
func (s *sealer) derive(label string, create bool) ([]byte, error) {
	key, err := s.key(create)
	if errors.Is(err, os.ErrNotExist) {
		return nil, vault.ErrUnreadable
	}
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(label))
	return mac.Sum(nil), nil
}

// key returns the key in the file, or with create a new one when there is none.
func (s *sealer) key(create bool) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key, err := s.readKey()
	if create && errors.Is(err, os.ErrNotExist) {
		return s.createKey()
	}
	return key, err
}

// readKey reads the 32-byte key.
func (s *sealer) readKey() ([]byte, error) {
	text, err := os.ReadFile(s.path)
	if err != nil {
		return nil, fmt.Errorf("read vault key: %w", err)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(text)))
	if err != nil || len(key) != 32 {
		return nil, fmt.Errorf("vault key %s is damaged; restore it from a backup", s.path)
	}
	return key, nil
}

// createKey writes a random key and makes sure it survives a crash, because
// everything encrypted with it is lost with it.
func (s *sealer) createKey() ([]byte, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("create vault key: %w", err)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, corestorage.DirMode); err != nil {
		return nil, fmt.Errorf("create vault key folder: %w", err)
	}
	text := base64.StdEncoding.EncodeToString(key) + "\n"
	if err := corestorage.ReplaceFile(s.path, []byte(text), corestorage.FileMode); err != nil {
		return nil, fmt.Errorf("write vault key: %w", err)
	}
	return key, corestorage.SyncDir(dir)
}
