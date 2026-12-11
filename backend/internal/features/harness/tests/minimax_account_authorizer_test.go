package tests

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// minimaxRunAccountAuthorizer records each permission check and denies it.
type minimaxRunAccountAuthorizer struct{ checks []rbac.Check }

// Require records check and denies it.
func (a *minimaxRunAccountAuthorizer) Require(_ context.Context, check rbac.Check) error {
	a.checks = append(a.checks, check)
	return rbac.ErrDenied
}

func TestMinimaxFactoryRequiresMiniMaxAccountUseBeforeModelDiscovery(t *testing.T) {
	factory, err := minimax.NewFactory(minimaxTestHost())
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	deny := &minimaxRunAccountAuthorizer{}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: deny})
	if err != nil {
		t.Fatal(err)
	}
	provider := runtime.Lookup(service.ProviderMiniMax)
	if err := provider.Run(context.Background(), service.RunRequest{ProjectID: "project"}, nil); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("denied run reached model discovery: %v", err)
	}
	if len(deny.checks) != 1 || deny.checks[0].Permission != auth.PermissionAccountUse || deny.checks[0].Scope != rbac.ProviderAccountScope("minimax", "") {
		t.Fatalf("account checks = %#v", deny.checks)
	}
}

// A run without an account takes the active saved account's key under an
// account-use check, prepares with that key, and checks the same account
// again before it starts the app server.
func TestMinimaxRunPinsResolvedMiniMaxAccountAndRechecksBeforeProcessStart(t *testing.T) {
	env := minimaxNewEnv(t)
	env.keys.key = ""
	env.accounts = &minimaxAccountStore{set: auth.AccountSet{
		ActiveAccountID: "work",
		Accounts:        []auth.AccountRecord{{ID: "work", Label: "Work", Credential: json.RawMessage(`"sk-cp-work"`)}},
	}}
	// Access is revoked after the key is acquired.
	env.authorizer.deny = func(index int, _ rbac.Check) bool { return index > 0 }
	if _, err := env.run(context.Background(), service.RunRequest{ProjectID: "project"}, nil); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("revoked permission reached process start: %v", err)
	}
	work := rbac.Check{Permission: auth.PermissionAccountUse, Scope: rbac.ProviderAccountScope("minimax", "work")}
	if checks := env.authorizer.recorded(); !slices.Equal(checks, []rbac.Check{work, work}) {
		t.Fatalf("account was not pinned for the execution recheck: %#v", checks)
	}
	if calls := env.api.calls(); !slices.Equal(calls, []string{"/v1/models Bearer sk-cp-work"}) {
		t.Fatalf("preparation did not use the pinned account's key: %q", calls)
	}
	if args := env.lxcArgs(); args != nil {
		t.Fatalf("the app server started after access was revoked: %q", args)
	}
}
