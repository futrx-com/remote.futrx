package tests

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

type accountaccessIdentities struct{}

func (accountaccessIdentities) IsAdmin(_ context.Context, email string) (bool, error) {
	return email == "admin@example.com", nil
}
func (accountaccessIdentities) IsRegistered(_ context.Context, email string) (bool, error) {
	return email == "admin@example.com" || email == "member@example.com", nil
}

type accountaccessAccountSource struct {
	auth.AccountController
	snapshot auth.AccountsSnapshot
}

func (s *accountaccessAccountSource) AccountsSnapshot() auth.AccountsSnapshot { return s.snapshot }
func accountaccessActor(email string) context.Context {
	return rbac.ContextWithActor(context.Background(), rbac.UserActor(email))
}
func TestAccountaccessAccountPolicyUsesExistingRolesScopesAndPersistence(t *testing.T) {
	for _, provider := range []service.ProviderID{service.ProviderClaude, service.ProviderCodex, service.ProviderID("minimax")} {
		t.Run(string(provider), func(t *testing.T) { accountaccessTestSavedAccountPolicy(t, provider) })
	}
}
func accountaccessTestSavedAccountPolicy(t *testing.T, provider service.ProviderID) {
	dir := t.TempDir()
	repo, err := rbac.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	registry := rbac.MustRegistry(rbac.ManagementDefinitions(), auth.PermissionDefinitions())
	policy, err := rbac.NewService(context.Background(), registry, repo, accountaccessIdentities{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	source := &accountaccessAccountSource{snapshot: auth.AccountsSnapshot{ActiveAccountID: "private", Items: []auth.Account{{ID: "private", Label: "Private label", Email: "private@example.com", Active: true}, {ID: "team", Label: "Team"}}}}
	binding := auth.NewExternalBinding(provider).WithAccounts(source)
	access := accountaccess.New(policy, []auth.Binding{binding})
	member, admin := accountaccessActor("member@example.com"), accountaccessActor("admin@example.com")
	if _, err := access.Resolve(member, provider, ""); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("default without grant: %v", err)
	}
	role, err := policy.CreateRole(admin, rbac.RoleInput{Name: "Account user", Rules: []rbac.RoleRule{{Permission: auth.PermissionAccountUse, Effect: rbac.Allow}}})
	if err != nil {
		t.Fatal(err)
	}
	scope := rbac.ProviderAccountScope(string(provider), "team")
	if _, err := policy.BindRole(admin, rbac.BindingInput{RoleID: role.ID, UserEmail: "member@example.com", Scope: scope}); err != nil {
		t.Fatal(err)
	}
	if id, err := access.Resolve(member, provider, "team"); err != nil || id != "team" {
		t.Fatalf("role grant: %q %v", id, err)
	}
	for _, id := range []string{"", "private", "forged"} {
		if _, err := access.Resolve(member, provider, id); !errors.Is(err, rbac.ErrDenied) {
			t.Fatalf("%q: %v", id, err)
		}
	}
	if choices := access.Usable(member, provider); len(choices) != 1 || choices["team"] != "Team" {
		t.Fatalf("unexpected CLI catalog: %v", choices)
	}
	snapshot := binding.Snapshot()
	snapshot.Warning = "private diagnostic"
	snapshot.Login.URL = "private login URL"
	visible, err := access.Visible(member, provider, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(visible)
	if strings.Contains(string(encoded), "private") || visible.Accounts.DefaultOnly || len(visible.Accounts.Items) != 1 || visible.Accounts.Items[0].ID != "team" || *visible.Accounts.DefaultAllowed {
		t.Fatalf("visible metadata: %s", encoded)
	}
	// Sharing an account ID or harness must never share the grant.
	other := service.ProviderCodex
	if provider == other {
		other = service.ProviderID("minimax")
	}
	if err := auth.RequireAccountUse(member, policy, other, "team"); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("provider scope isolation: %v", err)
	}
	reopened, err := rbac.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := rbac.NewService(context.Background(), registry, reopened, accountaccessIdentities{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.RequireAccountUse(member, reloaded, provider, "team"); err != nil {
		t.Fatalf("persisted binding: %v", err)
	}
	if _, err := policy.SetAssignment(admin, rbac.AssignmentInput{UserEmail: "member@example.com", Permission: auth.PermissionAccountUse, Effect: rbac.Deny, Scope: scope}); err != nil {
		t.Fatal(err)
	}
	if _, err := access.Resolve(member, provider, "team"); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("deny must override role: %v", err)
	}
	if choices := access.Usable(member, provider); len(choices) != 0 {
		t.Fatal("revoked login still listed")
	}
	visible, err = access.Visible(member, provider, snapshot)
	if err != nil || len(visible.Accounts.Items) != 0 {
		t.Fatalf("revoked metadata: %+v %v", visible, err)
	}
	if id, err := access.Resolve(admin, provider, "private"); err != nil || id != "private" {
		t.Fatalf("admin recovery: %q %v", id, err)
	}
	if _, err := access.Resolve(admin, provider, "forged"); !errors.Is(err, auth.ErrAccountNotFound) {
		t.Fatalf("unknown account: %v", err)
	}
	source.snapshot = auth.AccountsSnapshot{Items: []auth.Account{}}
	defaultScope := rbac.ProviderAccountScope(string(provider), "")
	if _, err := policy.SetAssignment(admin, rbac.AssignmentInput{UserEmail: "member@example.com", Permission: auth.PermissionAccountUse, Effect: rbac.Allow, Scope: defaultScope}); err != nil {
		t.Fatal(err)
	}
	if id, err := access.Resolve(member, provider, ""); err != nil || id != "" {
		t.Fatalf("default host grant: %q %v", id, err)
	}
}
func TestAccountaccessAccountAccessFailsClosedWithoutPolicy(t *testing.T) {
	access := accountaccess.New(nil, []auth.Binding{auth.NewExternalBinding(service.ProviderClaude)})
	if _, err := access.Resolve(accountaccessActor("member@example.com"), service.ProviderClaude, ""); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("missing policy: %v", err)
	}
	for _, id := range []string{"claude:", "claude:../bad", "claude:a:b", "CLAUDE:one"} {
		if err := (rbac.Scope{Kind: rbac.ScopeProviderAccount, ID: id}).Validate(); err == nil {
			t.Fatalf("accepted malformed scope %q", id)
		}
	}
}
