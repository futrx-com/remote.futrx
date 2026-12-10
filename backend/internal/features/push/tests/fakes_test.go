package tests

import (
	"context"
	"sync"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/push/service"
)

// memoryRepo is an in-memory service.Repository. err fails every
// operation; listErr fails listing one user; saveErr and deleteErr fail
// those operations alone.
type memoryRepo struct {
	mu        sync.Mutex
	rows      map[string][]service.Subscription
	err       error
	listErr   map[string]error
	saveErr   error
	deleteErr error
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{rows: map[string][]service.Subscription{}}
}

func (r *memoryRepo) List(_ context.Context, email string) ([]service.Subscription, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return nil, r.err
	}
	if err := r.listErr[email]; err != nil {
		return nil, err
	}
	return append([]service.Subscription(nil), r.rows[email]...), nil
}

func (r *memoryRepo) Save(_ context.Context, email string, subscription service.Subscription) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	if r.saveErr != nil {
		return r.saveErr
	}
	for index, existing := range r.rows[email] {
		if existing.Endpoint == subscription.Endpoint {
			r.rows[email][index] = subscription
			return nil
		}
	}
	r.rows[email] = append(r.rows[email], subscription)
	return nil
}

func (r *memoryRepo) Delete(_ context.Context, email, endpoint string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.deleteErr != nil {
		return r.deleteErr
	}
	kept := r.rows[email][:0]
	for _, subscription := range r.rows[email] {
		if subscription.Endpoint != endpoint {
			kept = append(kept, subscription)
		}
	}
	r.rows[email] = kept
	return nil
}

func (r *memoryRepo) DeleteAll(_ context.Context, email string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	delete(r.rows, email)
	return nil
}

// recordingSender is a service.Sender that records every delivery and fails
// the endpoints listed in fail.
type recordingSender struct {
	mu       sync.Mutex
	sent     []service.Subscription
	payloads [][]byte
	urgent   []bool
	fail     map[string]error
}

func newRecordingSender() *recordingSender {
	return &recordingSender{fail: map[string]error{}}
}

func (s *recordingSender) PublicKey() string { return "test-public-key" }

func (s *recordingSender) Send(_ context.Context, sub service.Subscription, payload []byte, urgent bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err, ok := s.fail[sub.Endpoint]; ok {
		return err
	}
	s.sent = append(s.sent, sub)
	s.payloads = append(s.payloads, append([]byte(nil), payload...))
	s.urgent = append(s.urgent, urgent)
	return nil
}

func (s *recordingSender) endpoints() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.sent))
	for _, sub := range s.sent {
		out = append(out, sub.Endpoint)
	}
	return out
}

func (s *recordingSender) sentPayloads() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]byte(nil), s.payloads...)
}

// validSubscription is a registration that passes Validate.
func validSubscription(endpoint string) service.Subscription {
	return service.Subscription{
		Endpoint: endpoint,
		// The encoded P-256 generator is a valid browser public key. The auth
		// value is a 16-byte test secret.
		P256dh: "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU",
		Auth:   "AAAAAAAAAAAAAAAAAAAAAA",
	}
}

// caller is a signed-in member with email.
func caller(email string) coreaccess.Caller {
	return coreaccess.Caller{Email: email}
}

func newTestService() (*service.Service, *memoryRepo, *recordingSender) {
	repo := newMemoryRepo()
	sender := newRecordingSender()
	return service.New(repo, sender), repo, sender
}
