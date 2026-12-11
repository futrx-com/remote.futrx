package httpmiddleware

import (
	"context"
	"strings"
	"sync"

	authservice "github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

// memoryAccountRecords keeps one record per account in memory. It stands in
// for the auth feature's two-factor and session registry stores, which only
// the wiring may open from disk.
type memoryAccountRecords[T any] struct {
	mu      sync.Mutex
	records map[string]T
}

// memoryTwoFactorStore returns an empty in-memory two-factor store.
func memoryTwoFactorStore() (*memoryAccountRecords[authservice.TwoFactorRecord], error) {
	return &memoryAccountRecords[authservice.TwoFactorRecord]{records: map[string]authservice.TwoFactorRecord{}}, nil
}

// memorySessionStore returns an empty in-memory session registry store.
func memorySessionStore() (*memoryAccountRecords[authservice.SessionRegistryRecord], error) {
	return &memoryAccountRecords[authservice.SessionRegistryRecord]{records: map[string]authservice.SessionRegistryRecord{}}, nil
}

// Get returns a copy of the record for email, or nil when there is none.
func (m *memoryAccountRecords[T]) Get(_ context.Context, email string) (*T, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	record, ok := m.records[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return nil, nil
	}
	return &record, nil
}

// Save replaces the record for email.
func (m *memoryAccountRecords[T]) Save(_ context.Context, email string, record T) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records[strings.ToLower(strings.TrimSpace(email))] = record
	return nil
}

// Delete forgets the record for email.
func (m *memoryAccountRecords[T]) Delete(_ context.Context, email string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.records, strings.ToLower(strings.TrimSpace(email)))
	return nil
}
