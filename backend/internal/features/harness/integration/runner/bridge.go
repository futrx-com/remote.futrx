package runner

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// NewFactory is the bridge from the adapter contract to the platform: it
// turns harness into the module.Factory the catalog registers. The
// descriptor and provisioning profile come from the manifest, and the
// provider runs each turn through a Session.
//
// The bridge runs harnesses whose first sign-in method is external or a
// pasted code, or that need no sign-in. Device-code and API-key methods,
// saved accounts, and logins that runs refresh return ErrUnsupportedSignIn
// until the harnesses that use them move to the adapter.
func NewFactory(harness adapter.RemoteHarnessAdapter, host service.HostEnvironment, options ...module.FactoryOption) (module.Factory, error) {
	if err := adapter.Validate(harness); err != nil {
		return module.Factory{}, err
	}
	manifest := harness.Manifest()
	descriptor, err := descriptorOf(manifest)
	if err != nil {
		return module.Factory{}, err
	}
	profile := profileOf(manifest, host)
	return module.NewFactory(descriptor, &profile, func(deps module.Dependencies, validated *provisioning.Profile) (module.Components, error) {
		components := module.Components{Provider: newProvider(harness, manifest, host, deps, validated.CLI.Binary)}
		if binding, ok := signInBinding(manifest, host, deps.Launcher); ok {
			components.Auth = &binding
		}
		return components, nil
	}, options...)
}

// descriptorOf returns the module descriptor manifest describes. Its sign-in
// mode is the first method's; it returns ErrUnsupportedSignIn for a method
// the bridge cannot run yet.
func descriptorOf(manifest adapter.Manifest) (module.Descriptor, error) {
	descriptor := module.Descriptor{
		ID:                  manifest.ID,
		Label:               manifest.Label,
		Default:             manifest.Default,
		SatisfiesAccessGate: manifest.UnlocksOnboarding,
		LegacySkillRoots:    slices.Clone(manifest.Skills.LegacyRoots),
		Auth:                module.AuthNone,
		Features: module.Features{
			Sessions: module.SessionSupport{
				BindsInstructions: manifest.Features.Sessions.BindsInstructions,
				Resume:            manifest.Features.Sessions.Resume,
				Fork:              manifest.Features.Sessions.Fork,
			},
			Skills:                skillStrategy(manifest.Skills.Invocation),
			ApplicationTools:      manifest.Features.Platform.ApplicationTools,
			ExecutionPolicies:     manifest.Features.Turns.ExecutionPolicies,
			StreamingPresentation: module.StreamingPresentation(manifest.Features.Platform.Streaming),
		},
	}
	for _, scope := range manifest.Scopes {
		if scope == adapter.ScopeHost {
			descriptor.ExecutionScopes = append(descriptor.ExecutionScopes, module.ScopeHost)
		} else {
			descriptor.ExecutionScopes = append(descriptor.ExecutionScopes, module.ScopeProject)
		}
	}
	if len(manifest.Auth.Methods) > 0 {
		method := manifest.Auth.Methods[0]
		switch {
		case method.SavedAccounts || method.Credentials.Refreshed:
			return module.Descriptor{}, fmt.Errorf("%w: %s keeps saved accounts or a refreshed login", ErrUnsupportedSignIn, manifest.ID)
		case method.Kind == adapter.AuthExternal:
			descriptor.Auth = module.AuthExternal
		case method.Kind == adapter.AuthPastedCode:
			descriptor.Auth = module.AuthManagedCode
		default:
			return module.Descriptor{}, fmt.Errorf("%w: %s signs in with %s", ErrUnsupportedSignIn, manifest.ID, method.Kind)
		}
		descriptor.AuthInstructions = method.Instructions
	}
	return descriptor, nil
}

// profileOf returns the provisioning profile manifest describes: the CLI,
// named after the harness when the spec leaves it unnamed, the login files
// to copy into project containers, the persistent folders, and the
// workspace skill folders.
func profileOf(manifest adapter.Manifest, host service.HostEnvironment) provisioning.Profile {
	cli := manifest.Install
	if cli.Name == "" {
		cli.Name = string(manifest.ID)
	}
	if cli.ImageLabel == "" {
		cli.ImageLabel = string(manifest.ID)
	}
	cli.VersionArgs = slices.Clone(cli.VersionArgs)
	profile := provisioning.Profile{
		ID:              string(manifest.ID),
		CLI:             cli,
		Credentials:     credentialsOf(manifest, host),
		PersistentState: slices.Clone(manifest.PersistentState),
	}
	if manifest.Skills.WorkspaceDir != "" {
		profile.WorkspaceSkills = &provisioning.WorkspaceSkills{
			WorkspaceHome: path.Join(service.ProjectWorkspacePath, manifest.Skills.WorkspaceDir),
		}
		if manifest.Skills.HomeDir != "" {
			profile.WorkspaceSkills.HomeSkillsDir = path.Join(containerHome(manifest), manifest.Skills.HomeDir)
		}
	}
	return profile
}

// credentialsOf returns how a host login of the first sign-in method reaches
// project containers. A file-based login's files are copied from the host
// CLI home into the container's before every run, replacing the container's
// own: the login Remote holds wins. A file the host lacks is skipped, so
// without a Remote login a project keeps any login made inside it. Nothing
// is copied back.
func credentialsOf(manifest adapter.Manifest, host service.HostEnvironment) provisioning.CredentialSpec {
	spec := provisioning.CredentialSpec{Name: string(manifest.ID)}
	if len(manifest.Auth.Methods) == 0 || manifest.Auth.Methods[0].Kind != adapter.AuthPastedCode {
		return spec
	}
	for _, file := range manifest.Auth.Methods[0].Credentials.Files {
		spec.Files = append(spec.Files, provisioning.CredentialFile{
			HostPath:          filepath.Join(hostCLIHome(manifest, host), file),
			ContainerPath:     path.Join(containerHome(manifest), file),
			Mode:              credentialFileMode,
			HostAuthoritative: true,
		})
	}
	if len(spec.Files) > 0 {
		spec.ContainerDir = path.Dir(spec.Files[0].ContainerPath)
	}
	return spec
}

// skillStrategy returns the module's name for invocation.
func skillStrategy(invocation adapter.SkillInvocation) module.SkillStrategy {
	switch invocation {
	case adapter.SkillsSlashCommand:
		return module.SkillsSlashCommand
	case adapter.SkillsDollarMention:
		return module.SkillsDollarMention
	case adapter.SkillsInstructions:
		return module.SkillsInstructions
	default:
		return module.SkillsNone
	}
}

// containerHome returns the CLI home inside a project container.
func containerHome(manifest adapter.Manifest) string {
	return path.Join(containerUserHome, manifest.Home.Dir)
}
