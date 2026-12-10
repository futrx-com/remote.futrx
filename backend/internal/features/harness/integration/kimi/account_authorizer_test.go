package kimi

import (
	"context"
	"errors"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

type runAccountAuthorizer struct {
	checks      []rbac.Check
	allowChecks int
}

func (a *runAccountAuthorizer) Require(_ context.Context, check rbac.Check) error {
	a.checks = append(a.checks, check)
	if len(a.checks) <= a.allowChecks {
		return nil
	}
	return rbac.ErrDenied
}

func TestRuntimeFactoryRequiresDefaultAccountUse(t *testing.T) {
	factory, err := NewFactory(testHost())
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	deny := &runAccountAuthorizer{}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: deny})
	if err != nil {
		t.Fatal(err)
	}
	provider := runtime.Lookup(service.ProviderKimi)
	if err := provider.Run(context.Background(), service.RunRequest{ProjectID: "project"}, nil); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("denied run reached preparation: %v", err)
	}
	if len(deny.checks) != 1 || deny.checks[0].Permission != auth.PermissionAccountUse || deny.checks[0].Scope != rbac.ProviderAccountScope("kimi", "") {
		t.Fatalf("account checks = %#v", deny.checks)
	}
	if err := (&Provider{host: testHost()}).Run(context.Background(), service.RunRequest{}, nil); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("missing authorizer = %v", err)
	}
}

func TestRunRechecksDefaultAccountBeforeProcessStart(t *testing.T) {
	authorizer := &runAccountAuthorizer{allowChecks: 1}
	provider := &Provider{host: testHost(), accountAuthorizer: authorizer}
	if err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir()}, nil); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("revoked permission reached process start: %v", err)
	}
	if len(authorizer.checks) != 2 {
		t.Fatalf("account checks = %#v", authorizer.checks)
	}
}

func TestRunRejectsSavedAccountIDsWithoutUsingDefaultLogin(t *testing.T) {
	authorizer := &runAccountAuthorizer{allowChecks: 1}
	provider := &Provider{host: testHost(), accountAuthorizer: authorizer}
	if err := provider.Run(context.Background(), service.RunRequest{AccountID: "invented-account"}, nil); !errors.Is(err, auth.ErrAccountNotFound) {
		t.Fatalf("unsupported saved account = %v", err)
	}
	if len(authorizer.checks) != 1 || authorizer.checks[0].Scope != rbac.ProviderAccountScope("kimi", "") {
		t.Fatalf("account checks = %#v", authorizer.checks)
	}
}
