package tests

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project/storage"
)

const secretProjectID = project.ID("abcd1234")

func newSecretStore(t *testing.T, dataDir string) *storage.SecretStore {
	t.Helper()
	store, err := storage.NewSecretStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func listSecret(t *testing.T, store *storage.SecretStore, id project.ID) []project.Secret {
	t.Helper()
	secrets, err := store.List(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return secrets
}

func TestSetStoresAndOverwritesValuesSortedByKey(t *testing.T) {
	store := newSecretStore(t, t.TempDir())
	ctx := context.Background()

	for _, secret := range [][2]string{{"TOKEN", "first"}, {"API_URL", "https://example.com"}, {"TOKEN", "second"}} {
		saved, err := store.Set(ctx, secretProjectID, secret[0], secret[1])
		if err != nil {
			t.Fatalf("Set(%s) error = %v", secret[0], err)
		}
		if saved.Key != secret[0] || saved.Value != secret[1] || saved.UpdatedAt <= 0 {
			t.Fatalf("Set(%s) = %#v", secret[0], saved)
		}
	}

	got := listSecret(t, store, secretProjectID)
	if len(got) != 2 || got[0].Key != "API_URL" || got[1].Key != "TOKEN" || got[1].Value != "second" {
		t.Fatalf("List() = %#v, want API_URL then TOKEN=second", got)
	}
}

func TestMultilineValuesRoundTripUnchanged(t *testing.T) {
	dataDir := t.TempDir()
	value := "-----BEGIN KEY-----\nline one\nline two\n-----END KEY-----\n"
	if _, err := newSecretStore(t, dataDir).Set(context.Background(), secretProjectID, "SSH_KEY", value); err != nil {
		t.Fatal(err)
	}

	got := listSecret(t, newSecretStore(t, dataDir), secretProjectID)
	if len(got) != 1 || got[0].Value != value {
		t.Fatalf("List() after reopening = %#v, want the value byte for byte", got)
	}
}

func TestDeletingTheLastSecretDeletesTheFile(t *testing.T) {
	dataDir := t.TempDir()
	store := newSecretStore(t, dataDir)
	ctx := context.Background()
	file := filepath.Join(dataDir, "projectsecrets", string(secretProjectID)+".json")

	if _, err := store.Set(ctx, secretProjectID, "TOKEN", "value"); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, secretProjectID, "MISSING"); err != nil {
		t.Fatalf("Delete(unknown) error = %v, want nil", err)
	}
	if err := store.Delete(ctx, secretProjectID, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("secrets file after deleting the last key: stat error = %v, want not exist", err)
	}
	if got := listSecret(t, store, secretProjectID); len(got) != 0 {
		t.Fatalf("List() = %#v, want empty", got)
	}
}

func TestSecretsFileIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes")
	}
	dataDir := t.TempDir()
	if _, err := newSecretStore(t, dataDir).Set(context.Background(), secretProjectID, "TOKEN", "value"); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{
		filepath.Join(dataDir, "projectsecrets"):                                  0o700,
		filepath.Join(dataDir, "projectsecrets", string(secretProjectID)+".json"): 0o600,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Fatalf("%s mode = %o, want %o", path, got, want)
		}
	}
}

func TestSecretStoresAreIndependentAndDeleteAllIsIdempotent(t *testing.T) {
	store := newSecretStore(t, t.TempDir())
	ctx := context.Background()
	other := project.ID("ffff0000")
	if _, err := store.Set(ctx, secretProjectID, "TOKEN", "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Set(ctx, other, "TOKEN", "b"); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if err := store.DeleteAll(ctx, secretProjectID); err != nil {
			t.Fatalf("DeleteAll() error = %v", err)
		}
	}

	if got := listSecret(t, store, secretProjectID); len(got) != 0 {
		t.Fatalf("List(deleted project) = %#v, want empty", got)
	}
	if got := listSecret(t, store, other); len(got) != 1 || got[0].Value != "b" {
		t.Fatalf("List(other project) = %#v, want it untouched", got)
	}
}

func TestSecretCorruptFileIsReportedNotOverwritten(t *testing.T) {
	dataDir := t.TempDir()
	store := newSecretStore(t, dataDir)
	file := filepath.Join(dataDir, "projectsecrets", string(secretProjectID)+".json")
	if err := os.WriteFile(file, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := store.List(context.Background(), secretProjectID); err == nil {
		t.Fatal("List() error = nil, want a parse error")
	}
	if _, err := store.Set(context.Background(), secretProjectID, "TOKEN", "value"); err == nil {
		t.Fatal("Set() error = nil, want the parse error rather than replacing every secret")
	}
	if raw, _ := os.ReadFile(file); string(raw) != "{not json" {
		t.Fatalf("secrets file = %q, want it left as it was", raw)
	}
}

func TestConcurrentSetsKeepEveryKey(t *testing.T) {
	store := newSecretStore(t, t.TempDir())
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := store.Set(context.Background(), secretProjectID, fmt.Sprintf("KEY_%02d", i), "value"); err != nil {
				t.Errorf("Set() error = %v", err)
			}
		}()
	}
	wg.Wait()

	if got := listSecret(t, store, secretProjectID); len(got) != 20 {
		t.Fatalf("List() has %d keys, want 20", len(got))
	}
}

func TestDelegatedCredentialSurvivesReopenAndCannotBeForged(t *testing.T) {
	dir := t.TempDir()
	ctx := t.Context()
	s := newSecretStore(t, dir)
	const key = "REMOTE_CLI_TOKEN_abcd"
	const owner = "member@example.com"
	if _, err := s.SetDelegated(ctx, secretProjectID, key, "test-value", owner); err != nil {
		t.Fatal(err)
	}
	s = newSecretStore(t, dir)
	if s.DelegatedOwner(secretProjectID, key, "test-value") != owner || s.DelegatedOwner(secretProjectID, key, "other") != "" {
		t.Fatal("unexpected credential lookup after reopen")
	}
	if _, err := s.Set(ctx, secretProjectID, key, "test-value"); err != nil {
		t.Fatal(err)
	}
	if s.DelegatedOwner(secretProjectID, key, "test-value") != "" {
		t.Fatal("ordinary edit restored a grant")
	}
	if err := s.DeleteDelegated(secretProjectID, key); !errors.Is(err, project.ErrInvalidSecretKey) {
		t.Fatal("expected protection for user variable")
	}
}
