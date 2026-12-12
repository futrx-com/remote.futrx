package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
)

func TestMinimaxFactoryDeclaresProjectCodexHarnessFeatures(t *testing.T) {
	factory, err := minimax.NewFactory(minimaxTestHost())
	if err != nil {
		t.Fatal(err)
	}
	descriptor := factory.Descriptor()
	if descriptor.ID != service.ProviderMiniMax || descriptor.Label != "MiniMax (Codex)" || descriptor.Default {
		t.Fatalf("descriptor = %#v", descriptor)
	}
	if pairing := descriptor.Pairing; pairing == nil || *pairing != (module.Pairing{Family: "withcodex", FamilyLabel: "Codex", Vendor: "MiniMax"}) {
		t.Fatalf("descriptor = %#v", descriptor)
	}
	if len(descriptor.ExecutionScopes) != 1 || descriptor.ExecutionScopes[0] != module.ScopeProject {
		t.Fatalf("execution scopes = %#v", descriptor.ExecutionScopes)
	}
	if descriptor.Auth != module.AuthManagedAPIKey || descriptor.SatisfiesAccessGate {
		t.Fatalf("auth policy = %#v", descriptor)
	}
	if descriptor.APIKeyAuth == nil || descriptor.APIKeyAuth.CreateURL == "" ||
		descriptor.APIKeyAuth.CreateLabel == "" || descriptor.APIKeyAuth.CredentialLabel == "" {
		t.Fatalf("API key policy = %#v", descriptor.APIKeyAuth)
	}
	if !descriptor.Features.Sessions.Resume || !descriptor.Features.Sessions.Fork ||
		descriptor.Features.Skills != module.SkillsDollarMention ||
		!descriptor.Features.ApplicationTools ||
		!descriptor.Features.ExecutionPolicies {
		t.Fatalf("features = %#v", descriptor.Features)
	}

	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{})
	if err != nil {
		t.Fatal(err)
	}
	provider := runtime.Lookup(service.ProviderMiniMax)
	if provider == nil || provider.ID() != service.ProviderMiniMax {
		t.Fatalf("provider = %#v", provider)
	}
	binding, ok := runtime.AuthBinding(service.ProviderMiniMax)
	if !ok || binding.Flow() != auth.FlowAPIKey {
		t.Fatalf("binding = (%#v, %t)", binding, ok)
	}
}
