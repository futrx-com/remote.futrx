package accountaccess

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/service/harness/auth"
	"github.com/futrx-com/remote.futrx.com/internal/stores/filepermissions"
)

type identities struct{}

func (identities) IsAdmin(_ context.Context, email string) (bool, error) {
	return email == "admin@example.com", nil
}
func (identities) IsRegistered(_ context.Context, email string) (bool, error) {
	return email == "admin@example.com" || email == "member@example.com", nil
}

type accountSource struct {
	harnessauth.AccountController
	snapshot harnessauth.AccountsSnapshot
}

func (s *accountSource) AccountsSnapshot() harnessauth.AccountsSnapshot { return s.snapshot }
func actor(email string) context.Context {
	return rbac.ContextWithActor(context.Background(), rbac.UserActor(email))
}
func TestAccountPolicyUsesExistingRolesScopesAndPersistence(t *testing.T) {
	for _, provider := range []harness.ProviderID{harness.ProviderClaude, harness.ProviderCodex, harness.ProviderMiniMax} {
		t.Run(string(provider), func(t *testing.T) { testSavedAccountPolicy(t, provider) })
	}
}
func testSavedAccountPolicy(t *testing.T, provider harness.ProviderID) {
	dir := t.TempDir()
	repo, err := filepermissions.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	registry := rbac.MustRegistry(rbac.ManagementDefinitions(), harnessauth.PermissionDefinitions())
	policy, err := rbac.NewService(context.Background(), registry, repo, identities{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	source := &accountSource{snapshot: harnessauth.AccountsSnapshot{ActiveAccountID: "private", Items: []harnessauth.Account{{ID: "private", Label: "Private label", Email: "private@example.com", Active: true}, {ID: "team", Label: "Team"}}}}
	binding := harnessauth.NewExternalBinding(provider).WithAccounts(source)
	access := New(policy, []harnessauth.Binding{binding})
	member, admin := actor("member@example.com"), actor("admin@example.com")
	if _, err := access.Resolve(member, provider, ""); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("default without grant: %v", err)
	}
	role, err := policy.CreateRole(admin, rbac.RoleInput{Name: "Account user", Rules: []rbac.RoleRule{{Permission: harnessauth.PermissionAccountUse, Effect: rbac.Allow}}})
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
	other := harness.ProviderCodex
	if provider == other {
		other = harness.ProviderMiniMax
	}
	if err := harnessauth.RequireAccountUse(member, policy, other, "team"); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("provider scope isolation: %v", err)
	}
	reopened, err := filepermissions.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := rbac.NewService(context.Background(), registry, reopened, identities{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := harnessauth.RequireAccountUse(member, reloaded, provider, "team"); err != nil {
		t.Fatalf("persisted binding: %v", err)
	}
	if _, err := policy.SetAssignment(admin, rbac.AssignmentInput{UserEmail: "member@example.com", Permission: harnessauth.PermissionAccountUse, Effect: rbac.Deny, Scope: scope}); err != nil {
		t.Fatal(err)
	}
	if _, err := access.Resolve(member, provider, "team"); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("deny must override role: %v", err)
	}
	visible, err = access.Visible(member, provider, snapshot)
	if err != nil || len(visible.Accounts.Items) != 0 {
		t.Fatalf("revoked metadata: %+v %v", visible, err)
	}
	if id, err := access.Resolve(admin, provider, "private"); err != nil || id != "private" {
		t.Fatalf("admin recovery: %q %v", id, err)
	}
	if _, err := access.Resolve(admin, provider, "forged"); !errors.Is(err, harnessauth.ErrAccountNotFound) {
		t.Fatalf("unknown account: %v", err)
	}
	source.snapshot = harnessauth.AccountsSnapshot{Items: []harnessauth.Account{}}
	defaultScope := rbac.ProviderAccountScope(string(provider), "")
	if _, err := policy.SetAssignment(admin, rbac.AssignmentInput{UserEmail: "member@example.com", Permission: harnessauth.PermissionAccountUse, Effect: rbac.Allow, Scope: defaultScope}); err != nil {
		t.Fatal(err)
	}
	if id, err := access.Resolve(member, provider, ""); err != nil || id != "" {
		t.Fatalf("default host grant: %q %v", id, err)
	}
}
func TestAccountAccessFailsClosedWithoutPolicy(t *testing.T) {
	access := New(nil, []harnessauth.Binding{harnessauth.NewExternalBinding(harness.ProviderClaude)})
	if _, err := access.Resolve(actor("member@example.com"), harness.ProviderClaude, ""); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("missing policy: %v", err)
	}
	for _, id := range []string{"claude:", "claude:../bad", "claude:a:b", "CLAUDE:one"} {
		if err := (rbac.Scope{Kind: rbac.ScopeProviderAccount, ID: id}).Validate(); err == nil {
			t.Fatalf("accepted malformed scope %q", id)
		}
	}
}
