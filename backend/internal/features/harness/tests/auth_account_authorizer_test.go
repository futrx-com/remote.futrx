package tests

import (
	"context"
	"errors"
	"sync"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

// authAllowAccountUse allows every check. Existing credential lifecycle tests
// explicitly allow access; policy tests inject real RBAC or a denying
// authorizer instead.
type authAllowAccountUse struct{}

func (authAllowAccountUse) Require(context.Context, rbac.Check) error { return nil }

// authDenyAccountUse denies every check and records the checks it saw.
type authDenyAccountUse struct{ checks []rbac.Check }

func (a *authDenyAccountUse) Require(_ context.Context, c rbac.Check) error {
	a.checks = append(a.checks, c)
	return rbac.ErrDenied
}

func TestAuthCredentialAcquisitionChecksResolvedDefaultBeforeReturningSecrets(t *testing.T) {
	deny := &authDenyAccountUse{}
	h := authNewAccountFakes(authTwoAccounts(), authTestCredential("w", "t1"))
	h.authorizer = deny
	h.open(t)
	writes := h.credentials.writeCount()
	for _, id := range []string{"", "work", "home"} {
		credential, ok, err := h.service.CredentialForRun(context.Background(), id)
		if !errors.Is(err, rbac.ErrDenied) || ok || len(credential.Credential) != 0 {
			t.Fatalf("denied credential %q: ok=%v err=%v", id, ok, err)
		}
		release, err := h.service.BeginRunFor(context.Background(), id)
		if !errors.Is(err, rbac.ErrDenied) || release != nil {
			t.Fatalf("denied lease %q: %v", id, err)
		}
	}
	// WithIdleHostLogin refuses while a run holds a lease, so it reads the
	// host login only when every denied BeginRunFor left no lease behind.
	if h.credentials.writeCount() != writes || !h.service.WithIdleHostLogin("work", func() {}) || h.store.saveCount() != 0 {
		t.Fatal("denied account use changed credentials or leases")
	}
	if deny.checks[0].Scope != rbac.ProviderAccountScope(string(authTestAccountProvider), "work") {
		t.Fatalf("default was not resolved before authorization: %v", deny.checks)
	}
	unauthorized, err := auth.NewAccountVault(h.store, nil).Open(context.Background(), h.config())
	if err != nil {
		t.Fatalf("Open without an authorizer: %v", err)
	}
	if _, _, err := unauthorized.CredentialForRun(context.Background(), "work"); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("missing authorizer: %v", err)
	}
}

// authScopedAccountUse lets work@example.com use the work account and
// home@example.com the home account, and lets admin@example.com manage
// accounts. It denies everything else.
type authScopedAccountUse struct{}

func (authScopedAccountUse) Require(ctx context.Context, c rbac.Check) error {
	actor, ok := rbac.ActorFromContext(ctx)
	if !ok {
		return rbac.ErrActorRequired
	}
	if c.Permission == auth.PermissionAccountUse && ((actor.Email == "work@example.com" && c.Scope.ID == "codex:work") || (actor.Email == "home@example.com" && c.Scope.ID == "codex:home")) {
		return nil
	}
	if c.Permission == auth.PermissionAccountsManage && actor.Email == "admin@example.com" {
		return nil
	}
	return rbac.ErrDenied
}

func TestAuthAuthorizedAccountsKeepIndependentConcurrentCredentials(t *testing.T) {
	h := authNewAccountFakes(authTwoAccounts(), authTestCredential("w", "t1"))
	h.authorizer = authScopedAccountUse{}
	h.open(t)
	var wg sync.WaitGroup
	failures := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := "work"
			if i%2 != 0 {
				id = "home"
			}
			ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor(id+"@example.com"))
			credential, ok, err := h.service.CredentialForRun(ctx, id)
			if err != nil {
				failures <- err
				return
			}
			if !ok || credential.AccountID != id {
				failures <- errors.New("wrong account snapshot")
				return
			}
			release := h.service.BeginIsolatedRun(id)
			defer release()
		}(i)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	h.requireActive(t, "work")
	h.requireNoSaves(t)
}

func TestAuthDefaultSelectionRechecksTheActualAccount(t *testing.T) {
	h := authNewAccountFakes(authTwoAccounts(), authTestCredential("w", "t1"))
	h.authorizer = authScopedAccountUse{}
	h.open(t)
	ctx := rbac.ContextWithActor(context.Background(), rbac.UserActor("work@example.com"))
	if selected, ok, err := h.service.CredentialForRun(ctx, ""); err != nil || !ok || selected.AccountID != "work" {
		t.Fatalf("initial default: ok=%v err=%v", ok, err)
	}
	// An administrator changes the default after an earlier selection
	// preflight; acquiring with an empty ID must authorize the new actual ID.
	admin := rbac.ContextWithActor(context.Background(), rbac.UserActor("admin@example.com"))
	if err := h.service.ActivateAccount(admin, "home"); err != nil {
		t.Fatalf("administrator ActivateAccount(home): %v", err)
	}
	h.requireActive(t, "home")
	if _, _, err := h.service.CredentialForRun(ctx, ""); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("changed default: %v", err)
	}
	if release, err := h.service.BeginRunFor(ctx, ""); !errors.Is(err, rbac.ErrDenied) || release != nil {
		t.Fatalf("changed default lease: %v", err)
	}
}

func TestAuthAccountManagementDenialPrecedesCredentialChanges(t *testing.T) {
	h := authNewAccountFakes(authTwoAccounts(), authTestCredential("w", "t1"))
	h.authorizer = &authDenyAccountUse{}
	h.open(t)
	for _, operation := range []func() error{
		func() error { return h.service.ImportCurrent(context.Background(), "label") },
		func() error { _, err := h.service.StartAccountLogin(context.Background(), "label", ""); return err },
		func() error { return h.service.ActivateAccount(context.Background(), "home") },
		func() error { return h.service.DeleteAccount(context.Background(), "home") },
	} {
		if err := operation(); !errors.Is(err, rbac.ErrDenied) {
			t.Fatalf("management denial: %v", err)
		}
	}
	h.requireActive(t, "work")
	h.requireNoSaves(t)
}
