package tests

import (
	"context"
	"errors"
	"testing"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

// kimiRunAccountAuthorizer records every permission check and allows only the
// first allowChecks of them.
type kimiRunAccountAuthorizer struct {
	checks      []rbac.Check
	allowChecks int
}

func (a *kimiRunAccountAuthorizer) Require(_ context.Context, check rbac.Check) error {
	a.checks = append(a.checks, check)
	if len(a.checks) <= a.allowChecks {
		return nil
	}
	return rbac.ErrDenied
}

func TestKimiRuntimeFactoryRequiresDefaultAccountUse(t *testing.T) {
	factory, err := kimi.NewFactory(kimiTestHost())
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	deny := &kimiRunAccountAuthorizer{}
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
	// A provider built without an authorizer denies every run.
	unauthorized := kimiNewProvider(t, module.BuildDependencies{})
	if err := unauthorized.Run(context.Background(), service.RunRequest{}, nil); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("missing authorizer = %v", err)
	}
}

func TestKimiRunRechecksDefaultAccountBeforeProcessStart(t *testing.T) {
	authorizer := &kimiRunAccountAuthorizer{allowChecks: 1}
	provider := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: authorizer})
	if err := provider.Run(context.Background(), service.RunRequest{Cwd: t.TempDir()}, nil); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("revoked permission reached process start: %v", err)
	}
	if len(authorizer.checks) != 2 {
		t.Fatalf("account checks = %#v", authorizer.checks)
	}
}

func TestKimiRunRejectsSavedAccountIDsWithoutUsingDefaultLogin(t *testing.T) {
	authorizer := &kimiRunAccountAuthorizer{allowChecks: 1}
	provider := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: authorizer})
	if err := provider.Run(context.Background(), service.RunRequest{AccountID: "invented-account"}, nil); !errors.Is(err, auth.ErrAccountNotFound) {
		t.Fatalf("unsupported saved account = %v", err)
	}
	if len(authorizer.checks) != 1 || authorizer.checks[0].Scope != rbac.ProviderAccountScope("kimi", "") {
		t.Fatalf("account checks = %#v", authorizer.checks)
	}
}
