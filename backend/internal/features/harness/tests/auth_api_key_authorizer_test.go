package tests

import (
	"context"
	"errors"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// authAPIKeyAccountAuthorizer adapts a function to auth.AccountAuthorizer.
type authAPIKeyAccountAuthorizer func(context.Context, rbac.Check) error

func (f authAPIKeyAccountAuthorizer) Require(ctx context.Context, check rbac.Check) error {
	return f(ctx, check)
}

// authNewAuthorizedAPIKeyService returns a MiniMax API key service holding
// "legacy-key" that checks access with authorizer and validates keys with
// validator, which may be nil. With named, it is switched to the saved
// accounts "work" (active, "work-key") and "home" ("home-key").
func authNewAuthorizedAPIKeyService(t *testing.T, authorizer auth.AccountAuthorizer, validator auth.APIKeyValidator, named bool) *auth.APIKeyService {
	t.Helper()
	store := &authAPIKeyTestStore{keys: map[service.ProviderID]string{service.ProviderID("minimax"): "legacy-key"}}
	svc, err := auth.NewAPIKeyService(context.Background(), service.ProviderID("minimax"), store, validator, authorizer)
	if err != nil {
		t.Fatal(err)
	}
	if named {
		accounts := &authFakeAccountStore{sets: map[service.ProviderID]auth.AccountSet{
			service.ProviderID("minimax"): {
				ActiveAccountID: "work",
				Accounts: []auth.AccountRecord{
					{ID: "work", Label: "Work", Credential: []byte(`"work-key"`)},
					{ID: "home", Label: "Home", Credential: []byte(`"home-key"`)},
				},
			},
		}}
		if err := svc.EnableAccounts(context.Background(), auth.NewAccountVault(accounts, authorizer), "MiniMax"); err != nil {
			t.Fatal(err)
		}
	}
	return svc
}

func TestAuthAPIKeyRunDenialDoesNotReturnCredentials(t *testing.T) {
	for _, named := range []bool{false, true} {
		deny := &authDenyAccountUse{}
		svc := authNewAuthorizedAPIKeyService(t, deny, nil, named)
		for _, id := range []string{"", "work", "home"} {
			credential, ok, err := svc.APIKeyForRun(context.Background(), id)
			if !errors.Is(err, rbac.ErrDenied) || ok || credential.Key != "" {
				t.Fatalf("named=%v account=%q: denied acquisition returned credential or wrong error: %v", named, id, err)
			}
		}
		resolved := ""
		if named {
			resolved = "work"
		}
		if got := deny.checks[0].Scope; got != rbac.ProviderAccountScope("minimax", resolved) {
			t.Fatalf("default authorization scope = %#v", got)
		}
		unauthorized := authNewAuthorizedAPIKeyService(t, nil, nil, named)
		if credential, ok, err := unauthorized.APIKeyForRun(context.Background(), ""); !errors.Is(err, rbac.ErrDenied) || ok || credential.Key != "" {
			t.Fatalf("missing authorizer returned a credential or wrong error: %v", err)
		}
	}
}

func TestAuthAPIKeyRunRechecksChangedDefault(t *testing.T) {
	authorizer := authAPIKeyAccountAuthorizer(func(_ context.Context, check rbac.Check) error {
		if check.Permission == auth.PermissionAccountsManage || check.Scope == rbac.ProviderAccountScope("minimax", "work") {
			return nil
		}
		return rbac.ErrDenied
	})
	svc := authNewAuthorizedAPIKeyService(t, authorizer, nil, true)
	credential, ok, err := svc.APIKeyForRun(context.Background(), "")
	if err != nil || !ok || credential.AccountID != "work" || credential.Key != "work-key" {
		t.Fatalf("authorized default acquisition failed: ok=%v err=%v", ok, err)
	}
	if err := svc.ActivateAccount(context.Background(), "home"); err != nil {
		t.Fatal(err)
	}
	if credential, ok, err := svc.APIKeyForRun(context.Background(), ""); !errors.Is(err, rbac.ErrDenied) || ok || credential.Key != "" {
		t.Fatalf("changed default bypassed authorization: %v", err)
	}
	if credential, ok, err := svc.APIKeyForRun(context.Background(), "work"); err != nil || !ok || credential.AccountID != "work" || credential.Key != "work-key" {
		t.Fatalf("pinned account changed with default: ok=%v err=%v", ok, err)
	}
}

func TestAuthAPIKeyRunAccessKeepsAcquiredDefaultScopeAfterAccountMigration(t *testing.T) {
	allowLegacy := true
	authorizer := authAPIKeyAccountAuthorizer(func(_ context.Context, check rbac.Check) error {
		if check.Scope == rbac.ProviderAccountScope("minimax", "") && !allowLegacy {
			return rbac.ErrDenied
		}
		return nil
	})
	svc := authNewAuthorizedAPIKeyService(t, authorizer, nil, false)
	credential, ok, err := svc.APIKeyForRun(context.Background(), "")
	if err != nil || !ok || credential.AccountID != "" {
		t.Fatalf("legacy acquisition failed: ok=%v err=%v", ok, err)
	}
	// A named default is configured during run setup. Its grant cannot
	// authorize the previously acquired key's now-denied default scope.
	accounts := &authFakeAccountStore{sets: map[service.ProviderID]auth.AccountSet{
		service.ProviderID("minimax"): {
			ActiveAccountID: "work",
			Accounts:        []auth.AccountRecord{{ID: "work", Label: "Work", Credential: []byte(`"work-key"`)}},
		},
	}}
	if err := svc.EnableAccounts(context.Background(), auth.NewAccountVault(accounts, authorizer), "MiniMax"); err != nil {
		t.Fatal(err)
	}
	allowLegacy = false
	if _, ok, err := svc.APIKeyForRun(context.Background(), ""); err != nil || !ok {
		t.Fatalf("new saved default should be permitted: ok=%v err=%v", ok, err)
	}
	if err := svc.RequireRunAccess(context.Background(), credential.AccountID); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("old credential was authorized using new default scope: %v", err)
	}
}

func TestAuthAPIKeyRunAccessRejectsDeletedCredential(t *testing.T) {
	for _, named := range []bool{false, true} {
		svc := authNewAuthorizedAPIKeyService(t, authAllowAccountUse{}, nil, named)
		credential, ok, err := svc.APIKeyForRun(context.Background(), "")
		if err != nil || !ok {
			t.Fatalf("acquisition failed: ok=%v err=%v", ok, err)
		}
		if err := svc.Delete(context.Background()); err != nil {
			t.Fatal(err)
		}
		if err := svc.RequireRunAccess(context.Background(), credential.AccountID); !errors.Is(err, auth.ErrAccountNotFound) {
			t.Fatalf("named=%v deleted credential remained usable: %v", named, err)
		}
	}
}

func TestAuthAPIKeyManagementDenialPrecedesValidationAndMutation(t *testing.T) {
	for _, named := range []bool{false, true} {
		deny := &authDenyAccountUse{}
		validated := false
		validator := auth.APIKeyValidatorFunc(func(context.Context, string) error {
			validated = true
			return nil
		})
		svc := authNewAuthorizedAPIKeyService(t, deny, validator, named)
		operations := []func() error{
			func() error { return svc.Set(context.Background(), "replacement-key") },
			func() error { return svc.Delete(context.Background()) },
		}
		if named {
			operations = append(operations,
				func() error { return svc.SetAccount(context.Background(), "New", "", "new-key") },
				func() error { return svc.ActivateAccount(context.Background(), "home") },
				func() error { return svc.DeleteAccount(context.Background(), "home") },
			)
		}
		for _, operation := range operations {
			if err := operation(); !errors.Is(err, rbac.ErrDenied) {
				t.Fatalf("named=%v management denial = %v", named, err)
			}
		}
		if validated {
			t.Fatal("denied mutation called the provider validator")
		}
		for _, check := range deny.checks {
			if check.Permission != auth.PermissionAccountsManage || check.Scope != rbac.PlatformScope() {
				t.Fatalf("management checked wrong permission: %#v", check)
			}
		}
		wantKey := "legacy-key"
		if named {
			wantKey = "work-key"
			if snapshot := svc.AccountsSnapshot(); snapshot.ActiveAccountID != "work" || len(snapshot.Items) != 2 {
				t.Fatalf("denied operation changed accounts: %#v", snapshot)
			}
		}
		if key, ok := svc.APIKey(); !ok || key != wantKey {
			t.Fatal("denied operation changed the stored key")
		}
	}
}
