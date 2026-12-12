package fileauth

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

func TestAgentAPIKeysArePrivateAndReplaceable(t *testing.T) {
	dir := t.TempDir()
	store := New(dir)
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

	info, err := os.Stat(filepath.Join(dir, agentAPIKeysFile))
	if err != nil {
		t.Fatalf("stat %s: %v", agentAPIKeysFile, err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("%s mode = %o, want 600", agentAPIKeysFile, got)
	}

	if err := store.DeleteHarnessAPIKey(ctx, "minimax"); err != nil {
		t.Fatalf("DeleteHarnessAPIKey: %v", err)
	}
	if key, err := store.HarnessAPIKey(ctx, "minimax"); err != nil || key != "" {
		t.Fatalf("HarnessAPIKey after delete = %q, %v", key, err)
	}
}

func TestAgentAccountsArePrivateAndRoundTripOpaqueCredentials(t *testing.T) {
	dir := t.TempDir()
	store := New(dir)
	want := harnessauth.AccountSet{
		ActiveAccountID: "account-one",
		Accounts: []harnessauth.AccountRecord{{
			ID: "account-one", Label: "Personal", Email: "person@example.test",
			Credential: []byte(`{"auth_mode":"chatgpt","token":"secret"}`),
		}},
	}
	if err := store.SaveHarnessAccounts(context.Background(), harnessservice.ProviderCodex, want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, agentAccountsFile))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("%s mode = %o, want 600", agentAccountsFile, got)
	}
	got, err := store.HarnessAccounts(context.Background(), harnessservice.ProviderCodex)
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
