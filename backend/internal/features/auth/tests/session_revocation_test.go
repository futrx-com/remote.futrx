package tests

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
)

func TestSessionRevocationCutoff(t *testing.T) {
	const email = "user@example.com"
	r := newTestSessionRegistry()
	if err := r.RevokeSessionsBefore(context.Background(), email, time.Unix(0, 100)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		iat  int64
		want error
	}{
		{"before", 99, auth.ErrSessionRevoked}, {"equal", 100, nil}, {"after", 101, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := r.IsActive(context.Background(), service.Session{Email: email, IssuedAtNano: tc.iat}); !errors.Is(err, tc.want) {
				t.Fatalf("IsActive = %v, want %v", err, tc.want)
			}
		})
	}
	// Revocation takes precedence when a session is also superseded.
	if err := r.SetPreferences(context.Background(), email, auth.SecurityPreferences{SingleSessionEnabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := r.IsActive(context.Background(), service.Session{Email: email, IssuedAtNano: 99, SID: "stale"}); !errors.Is(err, auth.ErrSessionRevoked) {
		t.Fatalf("IsActive = %v, want revoked", err)
	}
	if err := r.IsActive(context.Background(), service.Session{Email: email, IssuedAtNano: 100, SID: "stale"}); !errors.Is(err, auth.ErrSessionSuperseded) {
		t.Fatalf("IsActive = %v, want superseded", err)
	}
}

func TestRevocationPreservesAccountStateAndIsMonotonic(t *testing.T) {
	const email = "user@example.com"
	store := newAuthTestSessionRegistryStore()
	original := auth.SessionRegistryRecord{
		Preferences:     auth.SecurityPreferences{SingleSessionEnabled: true, HistoryEnabled: true, RecoveryCodeAlertEnabled: true},
		ActiveSessionID: "active", History: auth.SessionHistory{Entries: []auth.SessionRecord{{SID: "history"}}}, Alert: &auth.SecurityAlert{IP: "1.2.3.4"},
	}
	store.records[email] = original
	r := service.NewSessionRegistry(store, 20)
	for _, cutoff := range []int64{100, 90, 100} {
		if err := r.RevokeSessionsBefore(context.Background(), " USER@example.com ", time.Unix(0, cutoff)); err != nil {
			t.Fatal(err)
		}
	}
	want := original
	want.SessionsValidAfter = 100
	if got := store.records[email]; !reflect.DeepEqual(got, want) {
		t.Fatalf("record = %+v, want %+v", got, want)
	}
	if err := r.Revoke(context.Background(), email); err != nil {
		t.Fatal(err)
	}
	if got := store.records[email].SessionsValidAfter; got != 100 {
		t.Fatalf("logout cutoff = %d", got)
	}
	if err := r.SetPreferences(context.Background(), email, auth.SecurityPreferences{}); err != nil {
		t.Fatal(err)
	}
	if got := store.records[email].SessionsValidAfter; got != 100 {
		t.Fatalf("preferences cutoff = %d", got)
	}
}

type revocationSaveStore struct {
	*authTestSessionRegistryStore
	saveErr error
	saves   int
}

func (s *revocationSaveStore) Save(ctx context.Context, email string, record auth.SessionRegistryRecord) error {
	s.saves++
	if s.saveErr != nil {
		return s.saveErr
	}
	return s.authTestSessionRegistryStore.Save(ctx, email, record)
}

func TestRevocationOnlyRecordKeepsSessionIssuanceUntracked(t *testing.T) {

	store := &revocationSaveStore{authTestSessionRegistryStore: newAuthTestSessionRegistryStore()}
	svc := passwordTestService(t, &authTestStore{}, newAuthTestTwoFactorStore(), store)
	const email = "user@example.com"
	if err := service.NewSessionRegistry(store, 20).RevokeSessionsBefore(context.Background(), email, time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if prefs := store.records[email].Preferences; prefs != (auth.SecurityPreferences{}) {
		t.Fatalf("preferences = %+v", prefs)
	}
	cookie, err := svc.IssueSession(context.Background(), service.User{Email: email}, auth.SignInMethodPassword, "", "")
	if err != nil {
		t.Fatal(err)
	}
	session, err := svc.CurrentSession(context.Background(), cookie)
	if err != nil {
		t.Fatal(err)
	}
	if session.SID != "" || store.saves != 1 {
		t.Fatalf("untracked issuance: sid=%q saves=%d", session.SID, store.saves)
	}
}

func TestRevocationFailuresDoNotPublishCutoff(t *testing.T) {
	const email = "user@example.com"
	t.Run("read", func(t *testing.T) {
		r := service.NewSessionRegistry(failingSessionRegistryReadStore{newAuthTestSessionRegistryStore()}, 20)
		if err := r.RevokeSessionsBefore(context.Background(), email, time.Unix(0, 100)); err == nil {
			t.Fatal("expected read failure")
		}
		if _, err := r.Load(context.Background(), email); err == nil {
			t.Fatal("failed load was cached")
		}
	})
	t.Run("save", func(t *testing.T) {
		store := &revocationSaveStore{authTestSessionRegistryStore: newAuthTestSessionRegistryStore(), saveErr: errors.New("save failed")}
		r := service.NewSessionRegistry(store, 20)
		if err := r.RevokeSessionsBefore(context.Background(), email, time.Unix(0, 100)); !errors.Is(err, store.saveErr) {
			t.Fatalf("error = %v", err)
		}
		if err := r.IsActive(context.Background(), service.Session{Email: email, IssuedAtNano: 99}); err != nil {
			t.Fatalf("failed save revoked session: %v", err)
		}
		if len(store.records) != 0 {
			t.Fatal("failed save persisted a record")
		}
	})
}

// The first read captures the old record then pauses. The second read lets a
// revocation finish before the first reader tries to publish its stale result.
type coldRevocationRaceStore struct {
	mu      sync.Mutex
	calls   int
	record  *auth.SessionRegistryRecord
	started chan struct{}
	release chan struct{}
}

func (s *coldRevocationRaceStore) Get(context.Context, string) (*auth.SessionRegistryRecord, error) {
	s.mu.Lock()
	s.calls++
	first := s.calls == 1
	var captured *auth.SessionRegistryRecord
	if s.record != nil {
		copy := *s.record
		captured = &copy
	}
	s.mu.Unlock()
	if first {
		close(s.started)
		<-s.release
	}
	return captured, nil
}
func (s *coldRevocationRaceStore) Save(_ context.Context, _ string, record auth.SessionRegistryRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.record = &record
	return nil
}
func (s *coldRevocationRaceStore) Delete(context.Context, string) error { return nil }

func TestColdLoadCannotOverwriteRevocation(t *testing.T) {
	for _, initial := range []struct {
		name   string
		record *auth.SessionRegistryRecord
	}{
		{name: "missing"}, {name: "existing", record: &auth.SessionRegistryRecord{SessionsValidAfter: 50}},
	} {
		t.Run(initial.name, func(t *testing.T) {
			store := &coldRevocationRaceStore{record: initial.record, started: make(chan struct{}), release: make(chan struct{})}
			r := service.NewSessionRegistry(store, 20)
			result := make(chan error, 1)
			go func() {
				result <- r.IsActive(context.Background(), service.Session{Email: "user@example.com", IssuedAtNano: 99})
			}()
			<-store.started
			if err := r.RevokeSessionsBefore(context.Background(), "user@example.com", time.Unix(0, 100)); err != nil {
				close(store.release)
				t.Fatal(err)
			}
			close(store.release)
			if err := <-result; !errors.Is(err, auth.ErrSessionRevoked) {
				t.Fatalf("cold reader = %v, want revoked", err)
			}
			if err := r.IsActive(context.Background(), service.Session{Email: "user@example.com", IssuedAtNano: 99}); !errors.Is(err, auth.ErrSessionRevoked) {
				t.Fatalf("cached reader = %v, want revoked", err)
			}
		})
	}
}
