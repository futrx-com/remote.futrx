package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/storage"
)

func TestLocalAdminCredentialIsPrivateAndCreateOnly(t *testing.T) {
	dir := t.TempDir()
	store := storage.New(dir)
	credential := auth.LocalAdminCredential{
		Email: "admin@example.com", PasswordHash: "$argon2id$hash",
	}
	if err := store.CreateLocalAdmin(context.Background(), credential); err != nil {
		t.Fatalf("CreateLocalAdmin: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "local-admin.json"))
	if err != nil {
		t.Fatalf("stat local-admin.json: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("local-admin.json mode = %o, want 600", got)
	}
	if err := store.CreateLocalAdmin(context.Background(), credential); !errors.Is(err, auth.ErrLocalAdminAlreadyClaimed) {
		t.Fatalf("second CreateLocalAdmin error = %v", err)
	}
}

func TestDeleteLocalAdminRequiresExpectedCredential(t *testing.T) {
	dir := t.TempDir()
	store := storage.New(dir)
	credential := auth.LocalAdminCredential{
		Email: "admin@example.com", PasswordHash: "$argon2id$hash",
	}
	if err := store.CreateLocalAdmin(context.Background(), credential); err != nil {
		t.Fatalf("CreateLocalAdmin: %v", err)
	}

	changed := credential
	changed.PasswordHash = "$argon2id$different"
	if err := store.DeleteLocalAdmin(context.Background(), changed); !errors.Is(err, auth.ErrLocalAdminCredentialChanged) {
		t.Fatalf("DeleteLocalAdmin changed credential error = %v", err)
	}
	if persisted, err := store.LocalAdmin(context.Background()); err != nil || persisted == nil {
		t.Fatalf("credential after refused delete = %#v, %v", persisted, err)
	}

	if err := store.DeleteLocalAdmin(context.Background(), credential); err != nil {
		t.Fatalf("DeleteLocalAdmin: %v", err)
	}
	if persisted, err := store.LocalAdmin(context.Background()); err != nil || persisted != nil {
		t.Fatalf("credential after delete = %#v, %v", persisted, err)
	}
	if err := store.DeleteLocalAdmin(context.Background(), credential); err != nil {
		t.Fatalf("idempotent DeleteLocalAdmin: %v", err)
	}
}

func TestOAuthSecretIsPrivate(t *testing.T) {
	dir := t.TempDir()
	store := storage.New(dir)
	if err := store.SaveOAuthConfig(context.Background(), auth.OAuthConfig{
		GoogleClientID: "id", GoogleClientSecret: "secret",
	}); err != nil {
		t.Fatalf("SaveOAuthConfig: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "oauth.json"))
	if err != nil {
		t.Fatalf("stat oauth.json: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("oauth.json mode = %o, want 600", got)
	}
}

// The setup token is a bearer credential for the very first claim, so its
// record must be no more readable than the credential it protects.
func TestSetupTokenRecordIsPrivateAndRotates(t *testing.T) {
	dir := t.TempDir()
	store := storage.New(dir)
	ctx := context.Background()

	if record, err := store.SetupToken(ctx); err != nil || record != nil {
		t.Fatalf("SetupToken before any issue = %#v, %v; want nil, nil", record, err)
	}

	first := auth.SetupTokenRecord{
		Hash: "hash-one", ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := store.SaveSetupToken(ctx, first); err != nil {
		t.Fatalf("SaveSetupToken: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "setup-token.json"))
	if err != nil {
		t.Fatalf("stat setup-token.json: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("setup-token.json mode = %o, want 600", got)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "setup-token.json"))
	if err != nil {
		t.Fatalf("read setup-token.json: %v", err)
	}
	for _, field := range []string{`"hash"`, `"expiresAt"`, `"used"`} {
		if !strings.Contains(string(raw), field) {
			t.Fatalf("setup-token.json = %s; missing field %s", raw, field)
		}
	}

	// Saving again replaces rather than appends: a reissue must invalidate
	// whatever was printed before, never leave two live tokens.
	second := auth.SetupTokenRecord{
		Hash: "hash-two", ExpiresAt: time.Now().Add(time.Hour),
	}
	if err := store.SaveSetupToken(ctx, second); err != nil {
		t.Fatalf("SaveSetupToken rotate: %v", err)
	}
	persisted, err := store.SetupToken(ctx)
	if err != nil || persisted == nil || persisted.Hash != "hash-two" {
		t.Fatalf("rotated record = %#v, %v; want hash-two", persisted, err)
	}
}

func TestReplaceLocalAdminNormalizesAndKeepsPrivateMode(t *testing.T) {
	dir := t.TempDir()
	store := storage.New(dir)
	original := auth.LocalAdminCredential{Email: "admin@example.com", PasswordHash: "old-hash"}
	if err := store.CreateLocalAdmin(context.Background(), original); err != nil {
		t.Fatal(err)
	}
	expected := original
	expected.Email = " ADMIN@example.com "
	next := auth.LocalAdminCredential{Email: " ADMIN@example.com ", PasswordHash: "new-hash"}
	if err := store.ReplaceLocalAdmin(context.Background(), expected, next); err != nil {
		t.Fatal(err)
	}
	got, err := store.LocalAdmin(context.Background())
	next.Email = "admin@example.com"
	if err != nil || got == nil || *got != next {
		t.Fatalf("replacement = %#v, %v; want %#v", got, err, next)
	}
	info, err := os.Stat(filepath.Join(dir, "local-admin.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 600", got)
	}
}

func TestReplaceLocalAdminRefusesChangedOrMissingCredential(t *testing.T) {
	original := auth.LocalAdminCredential{Email: "admin@example.com", PasswordHash: "old-hash"}
	next := auth.LocalAdminCredential{Email: "admin@example.com", PasswordHash: "new-hash"}
	for _, tc := range []struct {
		name     string
		expected auth.LocalAdminCredential
		missing  bool
	}{
		{name: "wrong email", expected: auth.LocalAdminCredential{Email: "other@example.com", PasswordHash: "old-hash"}},
		{name: "wrong hash", expected: auth.LocalAdminCredential{Email: "admin@example.com", PasswordHash: "different"}},
		{name: "missing", expected: original, missing: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			store := storage.New(dir)
			path := filepath.Join(dir, "local-admin.json")
			var before []byte
			if !tc.missing {
				if err := store.CreateLocalAdmin(context.Background(), original); err != nil {
					t.Fatal(err)
				}
				var err error
				before, err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := store.ReplaceLocalAdmin(context.Background(), tc.expected, next); !errors.Is(err, auth.ErrLocalAdminCredentialChanged) {
				t.Fatalf("error = %v", err)
			}
			after, err := os.ReadFile(path)
			if tc.missing {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("missing file after refused replace: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(before) {
				t.Fatal("refused replacement changed file bytes")
			}
		})
	}
}

func TestReplaceLocalAdminRejectsInvalidInputWithoutMutation(t *testing.T) {
	original := auth.LocalAdminCredential{Email: "admin@example.com", PasswordHash: "old-hash"}
	next := auth.LocalAdminCredential{Email: "admin@example.com", PasswordHash: "new-hash"}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name           string
		ctx            context.Context
		expected, next auth.LocalAdminCredential
		want           error
	}{
		{name: "canceled", ctx: canceled, expected: original, next: next, want: context.Canceled},
		{name: "missing expected email", expected: auth.LocalAdminCredential{PasswordHash: "old-hash"}, next: next},
		{name: "missing expected hash", expected: auth.LocalAdminCredential{Email: original.Email}, next: next},
		{name: "missing next email", expected: original, next: auth.LocalAdminCredential{PasswordHash: "new-hash"}},
		{name: "missing next hash", expected: original, next: auth.LocalAdminCredential{Email: original.Email}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			store := storage.New(dir)
			if err := store.CreateLocalAdmin(context.Background(), original); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "local-admin.json")
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			ctx := tc.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			err = store.ReplaceLocalAdmin(ctx, tc.expected, tc.next)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("error = %v", err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != string(before) {
				t.Fatal("invalid input changed file bytes")
			}
		})
	}
}
