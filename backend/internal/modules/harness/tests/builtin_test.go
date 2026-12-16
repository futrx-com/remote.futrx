package tests

import (
	"maps"
	"slices"
	"testing"

	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/builtin"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/withclaude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/withcodex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

func TestBuiltinCatalogBuildsEveryDeclaredHarnessInStableOrder(t *testing.T) {
	catalog, err := builtin.NewCatalog(coreconfig.Host{})
	if err != nil {
		t.Fatal(err)
	}
	descriptors := catalog.Descriptors()
	profiles := catalog.Profiles()
	ids := make([]service.ProviderID, len(descriptors))
	for index, descriptor := range descriptors {
		ids[index] = descriptor.ID
		if descriptor.Features.StreamingPresentation != module.StreamingBlocks {
			t.Fatalf("provider %q should reveal formatted blocks", descriptor.ID)
		}
		if index >= len(profiles) || profiles[index].ID != string(descriptor.ID) {
			t.Fatalf("descriptor %q has no aligned profile", descriptor.ID)
		}
	}
	want := []service.ProviderID{service.ProviderClaude, service.ProviderCodex, service.ProviderKimi, service.ProviderOpenCode, service.ProviderDeepSeek, service.ProviderPi, service.ProviderAntigravity}
	for _, vendor := range withclaude.Vendors() {
		want = append(want, service.ProviderID("withclaude-"+vendor.ID))
	}
	for _, vendor := range withcodex.Vendors() {
		want = append(want, service.ProviderID("withcodex-"+vendor.ID))
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("agent order = %v, want %v", ids, want)
	}
	if !catalog.HasProvider("claude") || catalog.HasProvider("future-agent") {
		t.Fatal("catalog provider membership is incorrect")
	}
	if got := catalog.DefaultProvider(module.ScopeHost); got != service.ProviderCodex {
		t.Fatalf("host default = %q, want codex", got)
	}
	if !catalog.SupportsNativeFork(string(service.ProviderClaude)) ||
		!catalog.SupportsNativeFork(string(service.ProviderCodex)) ||
		!catalog.SupportsNativeFork("withcodex-minimax") ||
		catalog.SupportsNativeFork(string(service.ProviderKimi)) ||
		catalog.SupportsNativeFork(string(service.ProviderAntigravity)) {
		t.Fatal("catalog native-fork policies do not match provider behavior")
	}
	hostProfiles := catalog.HostProfiles()
	hostIDs := make([]string, len(hostProfiles))
	for index, profile := range hostProfiles {
		hostIDs[index] = profile.ID
	}
	if !slices.Equal(hostIDs, []string{"claude", "codex", "kimi", "opencode", "pi", "antigravity"}) {
		t.Fatalf("host profile order = %v", hostIDs)
	}
	antigravityCLI := hostProfiles[len(hostProfiles)-1].CLI
	if antigravityCLI.Binary != "agy" || antigravityCLI.InstallMode != provisioning.InstallWithScript || antigravityCLI.InstallScript == "" {
		t.Fatalf("Antigravity host CLI policy = %#v", antigravityCLI)
	}

	runtime, err := catalog.Build(module.BuildDependencies{})
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		provider := runtime.Lookup(descriptor.ID)
		if provider == nil || provider.ID() != descriptor.ID {
			t.Fatalf("provider %q was not built consistently", descriptor.ID)
		}
		binding, ok := runtime.AuthBinding(descriptor.ID)
		if !ok || binding.ID() != descriptor.ID {
			t.Fatalf("auth binding %q was not built consistently", descriptor.ID)
		}
	}
	// Only a CLI that does not read the project's .agents/skills gets its
	// own workspace folder linked to it: Claude Code's, which every harness
	// running it shares.
	homes := map[string]string{}
	for _, profile := range catalog.Profiles() {
		if profile.WorkspaceSkills != nil {
			homes[profile.ID] = profile.WorkspaceSkills.WorkspaceHome
		}
	}
	wantHomes := map[string]string{"claude": "/workspace/.claude"}
	for _, vendor := range withclaude.Vendors() {
		wantHomes["withclaude-"+vendor.ID] = "/workspace/.claude"
	}
	if !maps.Equal(homes, wantHomes) {
		t.Fatalf("linked workspace skill homes = %v, want %v", homes, wantHomes)
	}
	if runtime.AnyAuthenticated() != runtime.AccessReady() {
		t.Fatal("built-in access gate drifted from managed auth readiness")
	}
}

func TestBuiltinCatalogProfilesAreDefensiveCopies(t *testing.T) {
	catalog, err := builtin.NewCatalog(coreconfig.Host{})
	if err != nil {
		t.Fatal(err)
	}
	first := catalog.Profiles()
	first[0].Credentials.Files[0].HostPath = "/changed"

	second := catalog.Profiles()
	if second[0].Credentials.Files[0].HostPath == "/changed" {
		t.Fatal("credential policy mutation escaped the catalog")
	}

	hostFirst := catalog.HostProfiles()
	hostFirst[0].CLI.Binary = "changed"
	if got := catalog.HostProfiles()[0].CLI.Binary; got == "changed" {
		t.Fatal("host CLI policy mutation escaped the catalog")
	}
}
