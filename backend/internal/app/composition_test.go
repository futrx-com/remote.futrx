package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

type stubCLIProvisioner struct{}

func (stubCLIProvisioner) Ensure(context.Context, string, harnessprovisioning.CLISpec) error {
	return nil
}

type serviceTestProvider struct {
	id harnessservice.ProviderID
}

func (p serviceTestProvider) ID() harnessservice.ProviderID { return p.id }

func (p serviceTestProvider) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{Provider: p.id}, nil
}

func (p serviceTestProvider) Run(context.Context, harnessservice.RunRequest, func(harnessservice.Event)) error {
	return nil
}

func TestNewAuthAllowsLocalAdminWithoutGoogleOAuth(t *testing.T) {
	auth, err := NewAuth(
		context.Background(),
		t.TempDir(),
		nil,
		"https://remote.example.com",
		AuthOptions{
			PendingLoginTTL:     5 * time.Minute,
			EnrollmentTTL:       10 * time.Minute,
			RecoveryCodeCount:   10,
			SessionHistoryLimit: 20,
			SetupTokenTTL:       30 * time.Minute,
		},
	)
	if err != nil {
		t.Fatalf("NewAuth: %v", err)
	}
	if auth.GoogleOAuthEnabled() {
		t.Fatal("Google OAuth unexpectedly enabled")
	}
	if got := auth.SetupTokenTTL(); got != 30*time.Minute {
		t.Fatalf("setup token TTL = %s, want 30m", got)
	}
}

func TestNewRejectsPartialAgentContainerDependencies(t *testing.T) {
	_, err := NewServices(context.Background(), ServiceDependencies{
		DataDir:           t.TempDir(),
		HarnessContainers: harnessprovisioning.ContainerDependencies{CLI: stubCLIProvisioner{}},
	})
	if err == nil {
		t.Fatal("expected partial agent container dependencies to fail")
	}
	if !strings.Contains(err.Error(), "incomplete container dependencies") {
		t.Fatalf("New error = %q, want incomplete dependency error", err)
	}
}

func TestNewRejectsAuthenticatedDeploymentWithoutAgentAccessGate(t *testing.T) {
	descriptor := harnessmodule.Descriptor{
		ID:               "external-agent",
		Label:            "External Agent",
		ExecutionScopes:  []harnessmodule.ExecutionScope{harnessmodule.ScopeHost},
		Auth:             harnessmodule.AuthExternal,
		AuthInstructions: "Authenticate outside Remote.",
		Features:         harnessmodule.Features{Skills: harnessmodule.SkillsNone},
	}
	factory, err := harnessmodule.NewFactory(descriptor, nil, func(harnessmodule.Dependencies, *harnessprovisioning.Profile) (harnessmodule.Components, error) {
		binding := harnessauth.NewExternalBinding(descriptor.ID)
		return harnessmodule.Components{
			Provider: serviceTestProvider{id: descriptor.ID},
			Auth:     &binding,
		}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := harnessmodule.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}

	auth, err := NewAuth(
		context.Background(), t.TempDir(), nil, "https://remote.example.com", AuthOptions{
			PendingLoginTTL: time.Minute, EnrollmentTTL: time.Minute, RecoveryCodeCount: 10,
			SessionHistoryLimit: 20, SetupTokenTTL: time.Minute,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewServices(context.Background(), ServiceDependencies{
		DataDir:        t.TempDir(),
		Auth:           auth,
		HarnessModules: catalog,
	})
	if !errors.Is(err, harnessmodule.ErrNoAccessGate) {
		t.Fatalf("New error = %v, want ErrNoAccessGate", err)
	}
}
