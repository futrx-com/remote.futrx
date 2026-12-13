package tests

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

type moduleTestProvider struct {
	id service.ProviderID
}

func (p moduleTestProvider) ID() service.ProviderID { return p.id }

func (p moduleTestProvider) Capabilities(context.Context, service.CapabilityRequest) (service.Capabilities, error) {
	return service.Capabilities{Provider: p.id}, nil
}

func (p moduleTestProvider) Run(context.Context, service.RunRequest, func(service.Event)) error {
	return nil
}

func TestModuleCatalogBuildsFakeFifthHarnessWithoutProviderSwitches(t *testing.T) {
	factory := moduleNewTestFactory(t, "minimax")
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}

	runtime, err := catalog.Build(module.BuildDependencies{})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.Lookup("minimax") == nil {
		t.Fatal("fake fifth provider was not registered")
	}
	if binding, ok := runtime.AuthBinding("minimax"); !ok || binding.Flow() != auth.FlowExternal {
		t.Fatalf("fake fifth auth binding = (%#v, %t)", binding, ok)
	}
	profiles := catalog.Profiles()
	if len(profiles) != 1 || profiles[0].ID != "minimax" {
		t.Fatalf("profiles = %#v", profiles)
	}
}

func TestModuleFactoryBuildReceivesValidatedProfileSnapshot(t *testing.T) {
	descriptor := moduleTestDescriptor("future-agent")
	profile := moduleTestProfile(descriptor.ID)
	var received *provisioning.Profile
	factory, err := module.NewFactory(descriptor, &profile, func(_ module.Dependencies, profile *provisioning.Profile) (module.Components, error) {
		received = profile
		binding := auth.NewExternalBinding(descriptor.ID)
		return module.Components{Provider: moduleTestProvider{id: descriptor.ID}, Auth: &binding}, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	profile.CLI.Binary = "changed-after-registration"
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Build(module.BuildDependencies{}); err != nil {
		t.Fatal(err)
	}
	if received == nil || received.CLI.Binary != "future-agent" {
		t.Fatalf("build profile = %#v", received)
	}
	received.CLI.Binary = "changed-by-provider"
	if got := catalog.Profiles()[0].CLI.Binary; got != "future-agent" {
		t.Fatalf("provider mutated catalog profile: %q", got)
	}
}

func TestModuleFactoryProjectsApplicationDependenciesBeforeProviderBuild(t *testing.T) {
	descriptor := moduleTestDescriptor("future-agent")
	profile := moduleTestProfile(descriptor.ID)
	var received module.Dependencies
	factory, err := module.NewFactory(
		descriptor,
		&profile,
		func(deps module.Dependencies, _ *provisioning.Profile) (module.Components, error) {
			received = deps
			binding := auth.NewExternalBinding(descriptor.ID)
			return module.Components{Provider: moduleTestProvider{id: descriptor.ID}, Auth: &binding}, nil
		},
		module.WithProjectPreparation(module.ProjectPreparationPolicy{SkillLinksRequired: true}),
	)
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Build(module.BuildDependencies{
		Projects:              moduleTestProjects{},
		CredentialSyncTimeout: 45 * time.Second,
	}); err != nil {
		t.Fatal(err)
	}
	if received.ProjectPreparer == nil {
		t.Fatal("project provider did not receive the factory-owned preparer")
	}
	if received.CredentialSyncTimeout != 45*time.Second {
		t.Fatalf("credential sync timeout = %s", received.CredentialSyncTimeout)
	}
}

func TestModuleNewFactoryRejectsInvalidProjectPreparationPolicy(t *testing.T) {
	t.Run("nil option", func(t *testing.T) {
		descriptor := moduleTestDescriptor("future-agent")
		profile := moduleTestProfile(descriptor.ID)
		if _, err := module.NewFactory(descriptor, &profile, moduleTestBuild(descriptor.ID), nil); !errors.Is(err, module.ErrInvalidFactory) {
			t.Fatalf("NewFactory error = %v, want ErrInvalidFactory", err)
		}
	})

	t.Run("host-only provider", func(t *testing.T) {
		descriptor := moduleTestDescriptor("future-agent")
		descriptor.ExecutionScopes = []module.ExecutionScope{module.ScopeHost}
		profile := moduleTestProfile(descriptor.ID)
		profile.CLI.ImageLabel = ""
		_, err := module.NewFactory(
			descriptor,
			&profile,
			moduleTestBuild(descriptor.ID),
			module.WithProjectPreparation(module.ProjectPreparationPolicy{SkillLinksRequired: true}),
		)
		if !errors.Is(err, module.ErrInvalidFactory) {
			t.Fatalf("NewFactory error = %v, want ErrInvalidFactory", err)
		}
	})

	t.Run("credential hook without credentials", func(t *testing.T) {
		descriptor := moduleTestDescriptor("future-agent")
		profile := moduleTestProfile(descriptor.ID)
		_, err := module.NewFactory(
			descriptor,
			&profile,
			moduleTestBuild(descriptor.ID),
			module.WithProjectPreparation(module.ProjectPreparationPolicy{
				BeforeCredentials: func(provisioning.Profile) error { return nil },
			}),
		)
		if !errors.Is(err, module.ErrInvalidFactory) {
			t.Fatalf("NewFactory error = %v, want ErrInvalidFactory", err)
		}
	})
}

func TestModuleNewFactoryRejectsInvalidDeclarations(t *testing.T) {
	valid := moduleTestDescriptor("future-agent")
	validProfile := moduleTestProfile(valid.ID)
	tests := map[string]module.Descriptor{
		"empty ID": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.ID = ""
			return descriptor
		}(),
		"unsafe ID": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.ID = "Future Agent"
			return descriptor
		}(),
		"blank label": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.Label = "  "
			return descriptor
		}(),
		"managed auth without instructions": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.Auth = module.AuthManagedCode
			descriptor.AuthInstructions = ""
			return descriptor
		}(),
		"managed API key without policy": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.Auth = module.AuthManagedAPIKey
			return descriptor
		}(),
		"managed API key with unsafe URL": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.Auth = module.AuthManagedAPIKey
			descriptor.APIKeyAuth = &module.APIKeyAuth{
				CreateURL: "http://example.com/keys", CreateLabel: "Get a key", CredentialLabel: "API key",
			}
			return descriptor
		}(),
		"managed API key without link label": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.Auth = module.AuthManagedAPIKey
			descriptor.APIKeyAuth = &module.APIKeyAuth{CreateURL: "https://example.com/keys", CredentialLabel: "API key"}
			return descriptor
		}(),
		"managed API key without credential label": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.Auth = module.AuthManagedAPIKey
			descriptor.APIKeyAuth = &module.APIKeyAuth{CreateURL: "https://example.com/keys", CreateLabel: "Get a key"}
			return descriptor
		}(),
		"external auth with API key policy": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.APIKeyAuth = &module.APIKeyAuth{
				CreateURL: "https://example.com/keys", CreateLabel: "Get a key", CredentialLabel: "API key",
			}
			return descriptor
		}(),
		"external auth gate": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.SatisfiesAccessGate = true
			return descriptor
		}(),
		"project-only default": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.Default = true
			descriptor.ExecutionScopes = []module.ExecutionScope{module.ScopeProject}
			return descriptor
		}(),
		"missing scope": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.ExecutionScopes = nil
			return descriptor
		}(),
		"duplicate scope": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.ExecutionScopes = []module.ExecutionScope{module.ScopeProject, module.ScopeProject}
			return descriptor
		}(),
		"fork without resume": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.Features.Sessions = module.SessionSupport{Fork: true}
			return descriptor
		}(),
		"unknown streaming presentation": func() module.Descriptor {
			descriptor := moduleTestDescriptor(valid.ID)
			descriptor.Features.StreamingPresentation = "unknown"
			return descriptor
		}(),
	}
	for name, descriptor := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := module.NewFactory(descriptor, &validProfile, moduleTestBuild(descriptor.ID)); !errors.Is(err, module.ErrInvalidFactory) {
				t.Fatalf("NewFactory error = %v, want ErrInvalidFactory", err)
			}
		})
	}
	profileTests := map[string]func(*provisioning.Profile){
		"profile mismatch":                    func(profile *provisioning.Profile) { profile.ID = "other" },
		"incomplete CLI":                      func(profile *provisioning.Profile) { profile.CLI.Binary = "" },
		"invalid CLI version":                 func(profile *provisioning.Profile) { profile.CLI.Version = "latest" },
		"zero CLI install timeout":            func(profile *provisioning.Profile) { profile.CLI.InstallTimeout = 0 },
		"negative CLI wait timeout":           func(profile *provisioning.Profile) { profile.CLI.WaitTimeout = -time.Second },
		"checked CLI without version command": func(profile *provisioning.Profile) { profile.CLI.VersionArgs = nil },
		"project CLI without image label":     func(profile *provisioning.Profile) { profile.CLI.ImageLabel = "" },
		"unsafe persistent host": func(profile *provisioning.Profile) {
			profile.PersistentState = []provisioning.PersistentDirectory{{
				Device: "future-home", HostDirectory: "../future", ContainerPath: "/root/.future",
			}}
		},
		"relative persistent target": func(profile *provisioning.Profile) {
			profile.PersistentState = []provisioning.PersistentDirectory{{
				Device: "future-home", HostDirectory: "future", ContainerPath: "root/.future",
			}}
		},
		"unsafe runtime template target": func(profile *provisioning.Profile) {
			profile.RuntimeAssets = []provisioning.RuntimeAsset{{
				Path: "/root/.future/../escaped", HashPath: "/root/.future/.asset.sha256",
			}}
		},
		"invalid runtime template mode": func(profile *provisioning.Profile) {
			profile.RuntimeAssets = []provisioning.RuntimeAsset{{
				Path: "/root/.future/asset", HashPath: "/root/.future/.asset.sha256", Mode: "u+x",
			}}
		},
	}
	for name, mutate := range profileTests {
		t.Run(name, func(t *testing.T) {
			profile := validProfile.Clone()
			mutate(&profile)
			if _, err := module.NewFactory(valid, &profile, moduleTestBuild(valid.ID)); !errors.Is(err, module.ErrInvalidFactory) {
				t.Fatalf("NewFactory error = %v, want ErrInvalidFactory", err)
			}
		})
	}
	if _, err := module.NewFactory(valid, nil, moduleTestBuild(valid.ID)); !errors.Is(err, module.ErrInvalidFactory) {
		t.Fatalf("missing project profile error = %v, want ErrInvalidFactory", err)
	}
	if _, err := module.NewFactory(valid, &validProfile, nil); !errors.Is(err, module.ErrInvalidFactory) {
		t.Fatalf("nil builder error = %v, want ErrInvalidFactory", err)
	}
}

func TestModuleCatalogRejectsPersistentStateCollisions(t *testing.T) {
	first := moduleTestDescriptor("first-agent")
	firstProfile := moduleTestProfile(first.ID)
	firstProfile.PersistentState = []provisioning.PersistentDirectory{{
		Device: "shared-home", HostDirectory: "first", ContainerPath: "/root/.first",
	}}
	second := moduleTestDescriptor("second-agent")
	secondProfile := moduleTestProfile(second.ID)
	secondProfile.PersistentState = []provisioning.PersistentDirectory{{
		Device: "shared-home", HostDirectory: "second", ContainerPath: "/root/.second",
	}}
	firstFactory, err := module.NewFactory(first, &firstProfile, moduleTestBuild(first.ID))
	if err != nil {
		t.Fatal(err)
	}
	secondFactory, err := module.NewFactory(second, &secondProfile, moduleTestBuild(second.ID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.NewCatalog(firstFactory, secondFactory); !errors.Is(err, module.ErrInvalidCatalog) {
		t.Fatalf("NewCatalog error = %v, want ErrInvalidCatalog", err)
	}
}

// Harnesses of one CLI family share a persistent folder by declaring it
// alike; one declared differently still collides.
func TestModuleCatalogSharesAFolderDeclaredAlike(t *testing.T) {
	shared := provisioning.PersistentDirectory{Device: "family-home", HostDirectory: "family", ContainerPath: "/root/.family"}
	factory := func(id string, state provisioning.PersistentDirectory) module.Factory {
		descriptor := moduleTestDescriptor(service.ProviderID(id))
		profile := moduleTestProfile(descriptor.ID)
		profile.PersistentState = []provisioning.PersistentDirectory{state}
		built, err := module.NewFactory(descriptor, &profile, moduleTestBuild(descriptor.ID))
		if err != nil {
			t.Fatal(err)
		}
		return built
	}
	if _, err := module.NewCatalog(factory("first-agent", shared), factory("second-agent", shared)); err != nil {
		t.Fatalf("NewCatalog(shared folder) = %v", err)
	}
	moved := shared
	moved.ContainerPath = "/root/.elsewhere"
	if _, err := module.NewCatalog(factory("first-agent", shared), factory("second-agent", moved)); !errors.Is(err, module.ErrInvalidCatalog) {
		t.Fatalf("NewCatalog(device declared differently) = %v, want ErrInvalidCatalog", err)
	}
}

func TestModuleCatalogRejectsDuplicateFactories(t *testing.T) {
	factory := moduleNewTestFactory(t, "future-agent")
	if _, err := module.NewCatalog(factory, factory); !errors.Is(err, module.ErrInvalidCatalog) {
		t.Fatalf("NewCatalog error = %v, want ErrInvalidCatalog", err)
	}
}

func TestModuleCatalogRejectsMultipleDefaultProviders(t *testing.T) {
	first := moduleTestDescriptor("first-agent")
	first.Default = true
	second := moduleTestDescriptor("second-agent")
	second.Default = true
	firstProfile := moduleTestProfile(first.ID)
	firstFactory, err := module.NewFactory(first, &firstProfile, moduleTestBuild(first.ID))
	if err != nil {
		t.Fatal(err)
	}
	secondProfile := moduleTestProfile(second.ID)
	secondFactory, err := module.NewFactory(second, &secondProfile, moduleTestBuild(second.ID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := module.NewCatalog(firstFactory, secondFactory); !errors.Is(err, module.ErrInvalidCatalog) {
		t.Fatalf("NewCatalog error = %v, want ErrInvalidCatalog", err)
	}
}

func TestModuleFactoryRejectsRuntimeIdentityAndAuthMismatches(t *testing.T) {
	tests := map[string]module.BuildFunc{
		"provider ID": func(module.Dependencies, *provisioning.Profile) (module.Components, error) {
			binding := auth.NewExternalBinding("future-agent")
			return module.Components{Provider: moduleTestProvider{id: "other"}, Auth: &binding}, nil
		},
		"auth ID": func(module.Dependencies, *provisioning.Profile) (module.Components, error) {
			binding := auth.NewExternalBinding("other")
			return module.Components{Provider: moduleTestProvider{id: "future-agent"}, Auth: &binding}, nil
		},
		"auth flow": func(module.Dependencies, *provisioning.Profile) (module.Components, error) {
			binding := auth.NewCodeBinding("future-agent", auth.NewCodeService(auth.CodeConfig{}))
			return module.Components{Provider: moduleTestProvider{id: "future-agent"}, Auth: &binding}, nil
		},
		"missing auth": func(module.Dependencies, *provisioning.Profile) (module.Components, error) {
			return module.Components{Provider: moduleTestProvider{id: "future-agent"}}, nil
		},
	}
	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			descriptor := moduleTestDescriptor("future-agent")
			profile := moduleTestProfile(descriptor.ID)
			factory, err := module.NewFactory(descriptor, &profile, build)
			if err != nil {
				t.Fatal(err)
			}
			catalog, err := module.NewCatalog(factory)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := catalog.Build(module.BuildDependencies{}); !errors.Is(err, module.ErrInvalidFactory) {
				t.Fatalf("Build error = %v, want ErrInvalidFactory", err)
			}
		})
	}
}

func TestModuleFactoryRejectsUnavailableManagedAuth(t *testing.T) {
	descriptor := moduleTestDescriptor("future-agent")
	descriptor.Auth = module.AuthManagedCode
	descriptor.AuthInstructions = "Complete the code flow."
	profile := moduleTestProfile(descriptor.ID)
	factory, err := module.NewFactory(descriptor, &profile, func(module.Dependencies, *provisioning.Profile) (module.Components, error) {
		binding := auth.NewCodeBinding("future-agent", nil)
		return module.Components{Provider: moduleTestProvider{id: "future-agent"}, Auth: &binding}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Build(module.BuildDependencies{}); !errors.Is(err, module.ErrInvalidFactory) {
		t.Fatalf("Build error = %v, want ErrInvalidFactory", err)
	}
}

func TestModuleCatalogSelectsDefaultsAndEvaluatesAccessGate(t *testing.T) {
	authenticated := false
	managed := moduleTestDescriptor("managed-agent")
	managed.Default = true
	managed.Auth = module.AuthManagedDevice
	managed.AuthInstructions = "Complete the device flow."
	managed.SatisfiesAccessGate = true
	managedProfile := moduleTestProfile(managed.ID)
	managedFactory, err := module.NewFactory(managed, &managedProfile, func(module.Dependencies, *provisioning.Profile) (module.Components, error) {
		svc := auth.NewDeviceService(auth.DeviceConfig[moduleBindingTestAuthStatus]{
			Authenticated: func() bool { return authenticated },
			BuildStatus: func() auth.DeviceStatusBuilder[moduleBindingTestAuthStatus] {
				return func(state auth.DeviceState) moduleBindingTestAuthStatus {
					return moduleBindingTestAuthStatus{Authenticated: authenticated, DeviceLogin: state}
				}
			},
		})
		binding := auth.NewDeviceBinding(managed.ID, svc)
		return module.Components{Provider: moduleTestProvider{id: managed.ID}, Auth: &binding}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	externalFactory := moduleNewTestFactory(t, "external-agent")
	catalog, err := module.NewCatalog(externalFactory, managedFactory)
	if err != nil {
		t.Fatal(err)
	}
	if got := catalog.DefaultProvider(module.ScopeHost); got != managed.ID {
		t.Fatalf("default provider = %q, want %q", got, managed.ID)
	}
	runtime, err := catalog.Build(module.BuildDependencies{})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.AccessReady() {
		t.Fatal("access gate opened before managed authentication")
	}
	authenticated = true
	if !runtime.AccessReady() {
		t.Fatal("access gate stayed closed after managed authentication")
	}

	noAuth := moduleTestDescriptor("no-auth-agent")
	noAuth.Auth = module.AuthNone
	noAuth.AuthInstructions = ""
	noAuth.SatisfiesAccessGate = true
	noAuthProfile := moduleTestProfile(noAuth.ID)
	noAuthFactory, err := module.NewFactory(noAuth, &noAuthProfile, func(module.Dependencies, *provisioning.Profile) (module.Components, error) {
		return module.Components{Provider: moduleTestProvider{id: noAuth.ID}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	noAuthCatalog, err := module.NewCatalog(noAuthFactory)
	if err != nil {
		t.Fatal(err)
	}
	noAuthRuntime, err := noAuthCatalog.Build(module.BuildDependencies{})
	if err != nil {
		t.Fatal(err)
	}
	if !noAuthRuntime.AccessReady() {
		t.Fatal("no-auth gate provider was not immediately ready")
	}
	if err := noAuthCatalog.ValidateAccessGate(); err != nil {
		t.Fatalf("ValidateAccessGate with no-auth gate = %v", err)
	}
}

func TestModuleCatalogRejectsMissingAccessGateWhenRequested(t *testing.T) {
	catalog, err := module.NewCatalog(moduleNewTestFactory(t, "external-agent"))
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.ValidateAccessGate(); !errors.Is(err, module.ErrNoAccessGate) {
		t.Fatalf("ValidateAccessGate error = %v, want ErrNoAccessGate", err)
	}
}

type moduleBindingTestAuthStatus struct {
	Authenticated bool             `json:"authenticated"`
	DeviceLogin   auth.DeviceState `json:"deviceLogin"`
}

type moduleTestProjects struct{}

func (moduleTestProjects) Get(context.Context, service.ProjectID) (service.Project, error) {
	return service.Project{}, nil
}

func (moduleTestProjects) Start(context.Context, service.ProjectID) (service.Project, error) {
	return service.Project{}, nil
}

func (moduleTestProjects) ListSecrets(context.Context, service.ProjectID) ([]service.ProjectSecret, error) {
	return nil, nil
}

func TestModuleCatalogReturnsDefensiveOrderedSnapshots(t *testing.T) {
	firstDescriptor := moduleTestDescriptor("first-agent")
	firstProfile := moduleTestProfile(firstDescriptor.ID)
	firstProfile.Credentials.Files = []provisioning.CredentialFile{{HostPath: "original"}}
	firstProfile.PersistentState = []provisioning.PersistentDirectory{{
		Device: "first-home", HostDirectory: "first", ContainerPath: "/root/.first",
	}}
	firstProfile.RuntimeAssets = []provisioning.RuntimeAsset{{
		Content:  []byte("runtime-original"),
		Path:     "/root/.first/runtime.json",
		HashPath: "/root/.first/.runtime.sha256",
	}}
	firstFactory, err := module.NewFactory(firstDescriptor, &firstProfile, moduleTestBuild(firstDescriptor.ID))
	if err != nil {
		t.Fatal(err)
	}
	secondFactory := moduleNewTestFactory(t, "second-agent")
	catalog, err := module.NewCatalog(firstFactory, secondFactory)
	if err != nil {
		t.Fatal(err)
	}

	firstDescriptor.ExecutionScopes[0] = "changed"
	firstProfile.Credentials.Files[0].HostPath = "changed"
	firstProfile.PersistentState[0].ContainerPath = "/changed"
	firstProfile.RuntimeAssets[0].Content[0] = 'x'

	descriptors := catalog.Descriptors()
	if got := []service.ProviderID{descriptors[0].ID, descriptors[1].ID}; !slices.Equal(got, []service.ProviderID{"first-agent", "second-agent"}) {
		t.Fatalf("descriptor order = %v", got)
	}
	descriptors[0].ExecutionScopes[0] = "changed-again"

	fresh := catalog.Descriptors()[0]
	if fresh.ExecutionScopes[0] != module.ScopeHost {
		t.Fatalf("catalog descriptor mutated through a snapshot: %#v", fresh)
	}
	profiles := catalog.Profiles()
	if profiles[0].Credentials.Files[0].HostPath != "original" ||
		profiles[0].PersistentState[0].ContainerPath != "/root/.first" ||
		string(profiles[0].RuntimeAssets[0].Content) != "runtime-original" {
		t.Fatalf("catalog profile mutated before snapshot: %#v", profiles[0])
	}
	profiles[0].Credentials.Files[0].HostPath = "profile-change"
	profiles[0].RuntimeAssets[0].Content[0] = 'x'
	if got := catalog.Profiles()[0].Credentials.Files[0].HostPath; got != "original" {
		t.Fatalf("catalog profile mutated through a snapshot: %q", got)
	}
	if got := string(catalog.Profiles()[0].RuntimeAssets[0].Content); got != "runtime-original" {
		t.Fatalf("catalog runtime template mutated through a snapshot: %q", got)
	}
}

func TestModuleCatalogEnforcesDeclaredExecutionScopes(t *testing.T) {
	host := moduleTestDescriptor("host-agent")
	host.ExecutionScopes = []module.ExecutionScope{module.ScopeHost}
	project := moduleTestDescriptor("project-agent")
	project.ExecutionScopes = []module.ExecutionScope{module.ScopeProject}
	hostFactory, err := module.NewFactory(host, nil, moduleTestBuild(host.ID))
	if err != nil {
		t.Fatal(err)
	}
	projectProfile := moduleTestProfile(project.ID)
	projectFactory, err := module.NewFactory(project, &projectProfile, moduleTestBuild(project.ID))
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(hostFactory, projectFactory)
	if err != nil {
		t.Fatal(err)
	}
	if !catalog.SupportsScope("host-agent", module.ScopeHost) || catalog.SupportsScope("host-agent", module.ScopeProject) {
		t.Fatal("host-agent scope policy is incorrect")
	}
	if !catalog.SupportsScope("project-agent", module.ScopeProject) || catalog.SupportsScope("project-agent", module.ScopeHost) {
		t.Fatal("project-agent scope policy is incorrect")
	}
}

func TestModuleCatalogSeparatesHostAndProjectProvisioningProfiles(t *testing.T) {
	hostOnly := moduleTestDescriptor("host-agent")
	hostOnly.ExecutionScopes = []module.ExecutionScope{module.ScopeHost}
	hostProfile := moduleTestProfile(hostOnly.ID)
	hostProfile.CLI.ImageLabel = ""
	projectOnly := moduleTestDescriptor("project-agent")
	projectOnly.ExecutionScopes = []module.ExecutionScope{module.ScopeProject}
	projectProfile := moduleTestProfile(projectOnly.ID)
	both := moduleTestDescriptor("both-agent")
	bothProfile := moduleTestProfile(both.ID)
	remoteHost := moduleTestDescriptor("remote-host-agent")
	remoteHost.ExecutionScopes = []module.ExecutionScope{module.ScopeHost}

	definitions := []struct {
		descriptor module.Descriptor
		profile    *provisioning.Profile
	}{
		{hostOnly, &hostProfile},
		{projectOnly, &projectProfile},
		{both, &bothProfile},
		{remoteHost, nil},
	}
	factories := make([]module.Factory, 0, len(definitions))
	for _, definition := range definitions {
		factory, err := module.NewFactory(definition.descriptor, definition.profile, moduleTestBuild(definition.descriptor.ID))
		if err != nil {
			t.Fatalf("NewFactory(%q): %v", definition.descriptor.ID, err)
		}
		factories = append(factories, factory)
	}
	catalog, err := module.NewCatalog(factories...)
	if err != nil {
		t.Fatal(err)
	}

	projectProfiles := catalog.Profiles()
	if got := []string{projectProfiles[0].ID, projectProfiles[1].ID}; !slices.Equal(got, []string{"project-agent", "both-agent"}) {
		t.Fatalf("project profiles = %v", got)
	}
	hostProfiles := catalog.HostProfiles()
	if got := []string{hostProfiles[0].ID, hostProfiles[1].ID}; !slices.Equal(got, []string{"host-agent", "both-agent"}) {
		t.Fatalf("host profiles = %v", got)
	}

	hostProfiles[0].CLI.Binary = "changed"
	if got := catalog.HostProfiles()[0].CLI.Binary; got != "future-agent" {
		t.Fatalf("host profile mutation escaped catalog: %q", got)
	}
}

func moduleNewTestFactory(t *testing.T, id service.ProviderID) module.Factory {
	t.Helper()
	descriptor := moduleTestDescriptor(id)
	profile := moduleTestProfile(id)
	factory, err := module.NewFactory(descriptor, &profile, moduleTestBuild(id))
	if err != nil {
		t.Fatal(err)
	}
	return factory
}

func moduleTestBuild(id service.ProviderID) module.BuildFunc {
	return func(module.Dependencies, *provisioning.Profile) (module.Components, error) {
		binding := auth.NewExternalBinding(id)
		return module.Components{Provider: moduleTestProvider{id: id}, Auth: &binding}, nil
	}
}

func moduleTestDescriptor(id service.ProviderID) module.Descriptor {
	return module.Descriptor{
		ID:               id,
		Label:            strings.ToUpper(string(id[:1])) + string(id[1:]),
		ExecutionScopes:  []module.ExecutionScope{module.ScopeHost, module.ScopeProject},
		Auth:             module.AuthExternal,
		AuthInstructions: "Run the provider login command.",
		Features: module.Features{
			Sessions:         module.SessionSupport{Resume: true},
			Skills:           module.SkillsInstructions,
			ApplicationTools: true,
		},
	}
}

func moduleTestProfile(id service.ProviderID) provisioning.Profile {
	return provisioning.Profile{
		ID: string(id),
		CLI: provisioning.CLISpec{
			Name:           "Future Agent",
			ImageLabel:     "future-agent",
			Binary:         "future-agent",
			VersionArgs:    []string{"version"},
			PackageName:    "future-agent-cli",
			Version:        "1.0.0",
			CheckVersion:   true,
			InstallMode:    provisioning.InstallWithNPM,
			InstallTimeout: time.Minute,
			WaitTimeout:    time.Minute,
		},
	}
}
