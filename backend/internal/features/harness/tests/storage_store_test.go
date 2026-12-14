package tests

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/storage"
)

func TestStorageAPIKeysArePrivateAndReplaceable(t *testing.T) {
	dir := t.TempDir()
	store := storage.New(dir)
	ctx := context.Background()

	if key, err := store.HarnessAPIKey(ctx, "minimax"); err != nil || key != "" {
		t.Fatalf("initial HarnessAPIKey = %q, %v", key, err)
	}
	if err := store.SaveHarnessAPIKey(ctx, "minimax", "first-key"); err != nil {
		t.Fatalf("SaveHarnessAPIKey: %v", err)
	}
	if err := store.SaveHarnessAPIKey(ctx, "minimax", "replacement-key"); err != nil {
		t.Fatalf("replace HarnessAPIKey: %v", err)
	}
	if key, err := store.HarnessAPIKey(ctx, "minimax"); err != nil || key != "replacement-key" {
		t.Fatalf("stored HarnessAPIKey = %q, %v", key, err)
	}

	info, err := os.Stat(filepath.Join(dir, harness.APIKeysFile))
	if err != nil {
		t.Fatalf("stat %s: %v", harness.APIKeysFile, err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("%s mode = %o, want 600", harness.APIKeysFile, got)
	}

	if err := store.DeleteHarnessAPIKey(ctx, "minimax"); err != nil {
		t.Fatalf("DeleteHarnessAPIKey: %v", err)
	}
	if key, err := store.HarnessAPIKey(ctx, "minimax"); err != nil || key != "" {
		t.Fatalf("HarnessAPIKey after delete = %q, %v", key, err)
	}
}

func TestStorageAccountsArePrivateAndRoundTripOpaqueCredentials(t *testing.T) {
	dir := t.TempDir()
	store := storage.New(dir)
	want := harness.AccountSet{
		ActiveAccountID: "account-one",
		Accounts: []harness.AccountRecord{{
			ID: "account-one", Label: "Personal", Email: "person@example.test",
			Credential: []byte(`{"auth_mode":"chatgpt","token":"secret"}`),
		}},
	}
	if err := store.SaveHarnessAccounts(context.Background(), service.ProviderCodex, want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, harness.AccountsFile))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("%s mode = %o, want 600", harness.AccountsFile, got)
	}
	got, err := store.HarnessAccounts(context.Background(), service.ProviderCodex)
	if err != nil {
		t.Fatal(err)
	}
	var credential map[string]string
	if len(got.Accounts) == 1 {
		_ = json.Unmarshal(got.Accounts[0].Credential, &credential)
	}
	if got.ActiveAccountID != want.ActiveAccountID || len(got.Accounts) != 1 || credential["token"] != "secret" {
		t.Fatalf("round trip = %#v", got)
	}
}

func TestStorageAccountsRejectAnotherVersion(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, harness.AccountsFile), []byte(`{"version":2,"providers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.New(dir).HarnessAccounts(context.Background(), service.ProviderCodex); err == nil {
		t.Fatal("HarnessAccounts read a file of another version")
	}
}
