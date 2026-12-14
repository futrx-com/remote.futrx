package tests

import (
	"context"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// TestAuthOpenCredentialsKeepsKeysAndAccountsInTheFolder checks that what
// one OpenCredentials saves is read back by another over the same folder.
func TestAuthOpenCredentialsKeepsKeysAndAccountsInTheFolder(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	first := auth.OpenCredentials(dir)
	if err := first.SaveHarnessAPIKey(ctx, "minimax", "key"); err != nil {
		t.Fatal(err)
	}
	accounts := auth.AccountSet{ActiveAccountID: "one", Accounts: []auth.AccountRecord{{ID: "one", Label: "One", Credential: []byte(`{}`)}}}
	if err := first.SaveHarnessAccounts(ctx, service.ProviderClaude, accounts); err != nil {
		t.Fatal(err)
	}

	second := auth.OpenCredentials(dir)
	if key, err := second.HarnessAPIKey(ctx, "minimax"); err != nil || key != "key" {
		t.Fatalf("API key = %q, %v", key, err)
	}
	if got, err := second.HarnessAccounts(ctx, service.ProviderClaude); err != nil || got.ActiveAccountID != "one" || len(got.Accounts) != 1 {
		t.Fatalf("accounts = %#v, %v", got, err)
	}
}
