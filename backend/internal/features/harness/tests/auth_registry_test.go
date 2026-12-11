package tests

import (
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
)

func TestAuthRegistryPreservesOrderAndReturnsDefensiveCopies(t *testing.T) {
	registry := auth.NewRegistry()
	claude := auth.NewCodeBinding(service.ProviderClaude, nil)
	codex := auth.NewDeviceBinding[authBindingTestStatus](service.ProviderCodex, nil)
	for _, binding := range []auth.Binding{claude, codex} {
		if err := registry.Register(binding); err != nil {
			t.Fatalf("Register(%q): %v", binding.ID(), err)
		}
	}

	bindings := registry.Bindings()
	if len(bindings) != 2 || bindings[0].ID() != service.ProviderClaude || bindings[1].ID() != service.ProviderCodex {
		t.Fatalf("Bindings = %#v", bindings)
	}
	bindings[0] = auth.Binding{}
	if got := registry.Bindings()[0].ID(); got != service.ProviderClaude {
		t.Fatalf("registry mutated through returned slice: first ID = %q", got)
	}
	if got, ok := registry.Lookup(service.ProviderCodex); !ok || got.ID() != service.ProviderCodex {
		t.Fatalf("Lookup(codex) = (%q, %v)", got.ID(), ok)
	}
}

func TestAuthRegistryRejectsInvalidAndDuplicateBindings(t *testing.T) {
	registry := auth.NewRegistry()
	if err := registry.Register(auth.Binding{}); !errors.Is(err, auth.ErrInvalidBinding) {
		t.Fatalf("Register(empty) error = %v", err)
	}
	binding := auth.NewCodeBinding(service.ProviderClaude, nil)
	if err := registry.Register(binding); err != nil {
		t.Fatalf("Register(claude): %v", err)
	}
	if err := registry.Register(binding); !errors.Is(err, auth.ErrInvalidBinding) {
		t.Fatalf("Register(duplicate) error = %v", err)
	}
}

func TestAuthRegistryRequiresAtLeastOneAuthenticatedProvider(t *testing.T) {
	registry := auth.NewRegistry()
	authenticated := false
	svc := auth.NewDeviceService(auth.DeviceConfig[authBindingTestStatus]{
		Authenticated: func() bool { return authenticated },
		BuildStatus: func() auth.DeviceStatusBuilder[authBindingTestStatus] {
			return func(state auth.DeviceState) authBindingTestStatus {
				return authBindingTestStatus{Authenticated: authenticated, DeviceLogin: state}
			}
		},
	})
	if err := registry.Register(auth.NewDeviceBinding(service.ProviderCodex, svc)); err != nil {
		t.Fatalf("Register(codex): %v", err)
	}
	if registry.AnyAuthenticated() {
		t.Fatal("registry opened without a provider login")
	}
	authenticated = true
	if !registry.AnyAuthenticated() {
		t.Fatal("registry stayed closed after a provider login")
	}
}
