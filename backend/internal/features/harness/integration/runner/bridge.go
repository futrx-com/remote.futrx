package runner

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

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
// The bridge runs harnesses whose first sign-in method is external, a
// pasted code, or a device code, or that need no sign-in. A file-based
// login is copied into project containers before each run, and one that
// runs refresh is copied back after each one. API-key methods, saved
// accounts, and a login kept in both files and a folder return
// ErrUnsupportedSignIn until the harnesses that use them move to the
// adapter.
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
		components := module.Components{Provider: newProvider(harness, manifest, host, deps, *validated)}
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
		case method.SavedAccounts:
			return module.Descriptor{}, fmt.Errorf("%w: %s keeps saved accounts", ErrUnsupportedSignIn, manifest.ID)
		case len(method.Credentials.Files) > 0 && method.Credentials.Directory != "":
			// Containers take a login's files or its folder, not both.
			return module.Descriptor{}, fmt.Errorf("%w: %s keeps its login in files and a folder", ErrUnsupportedSignIn, manifest.ID)
		case method.Kind == adapter.AuthExternal:
			descriptor.Auth = module.AuthExternal
		case method.Kind == adapter.AuthPastedCode:
			descriptor.Auth = module.AuthManagedCode
		case method.Kind == adapter.AuthDeviceCode:
			descriptor.Auth = module.AuthManagedDevice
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

// credentialsOf returns how a host login of the first sign-in method, when
// it is file-based (a pasted or device code), reaches project containers.
//
// Its files are copied from the host CLI home into the container's before
// every run. A login no run refreshes replaces the container's copy: the
// login Remote holds wins. One that runs refresh (Credentials.Refreshed) is
// copied only when the host's copy is newer, since a run may have
// refreshed the container's, and is copied back after each run. A file the
// host lacks is skipped, so without a Remote login a project keeps any
// login made inside it.
//
// A credential folder is copied file by file the same way, newer copy
// winning, and copied back after each run while the host has a login. A
// project run with no login on the host or in the container fails before
// the CLI starts, telling the user to sign in.
func credentialsOf(manifest adapter.Manifest, host service.HostEnvironment) provisioning.CredentialSpec {
	spec := provisioning.CredentialSpec{Name: string(manifest.ID)}
	if len(manifest.Auth.Methods) == 0 {
		return spec
	}
	method := manifest.Auth.Methods[0]
	if method.Kind != adapter.AuthPastedCode && method.Kind != adapter.AuthDeviceCode {
		return spec
	}
	hostHome, home := hostCLIHome(manifest, host), containerHome(manifest)
	for _, file := range method.Credentials.Files {
		spec.Files = append(spec.Files, provisioning.CredentialFile{
			HostPath:          filepath.Join(hostHome, file),
			ContainerPath:     path.Join(home, file),
			Mode:              credentialFileMode,
			HostAuthoritative: !method.Credentials.Refreshed,
		})
	}
	if len(spec.Files) > 0 {
		spec.ContainerDir = path.Dir(spec.Files[0].ContainerPath)
	}
	if folder := method.Credentials.Directory; folder != "" {
		spec.Directory = &provisioning.CredentialDirectory{
			HostPath:                 filepath.Join(hostHome, folder),
			ContainerPath:            path.Join(home, folder),
			ContainerDirs:            foldersDownTo(home, folder),
			AllowContainerOnly:       true,
			MissingErrorFormat:       missingLoginFormat(manifest, method),
			SyncOnlyWhenHostHasFiles: true,
			SyncUnavailableIsNoop:    true,
		}
	}
	return spec
}

// foldersDownTo returns root and every folder from it down to folder,
// relative to root, so each is created private.
func foldersDownTo(root, folder string) []string {
	folders := []string{root}
	current := root
	for _, part := range strings.Split(folder, "/") {
		current = path.Join(current, part)
		folders = append(folders, current)
	}
	return folders
}

// missingLoginFormat returns the message, with %s for the container, of a
// project run that finds no login of method on the host or in the
// container: it names the login command.
func missingLoginFormat(manifest adapter.Manifest, method adapter.SignInMethod) string {
	command := strings.Join(append([]string{manifest.Install.Binary}, method.Login.Args...), " ")
	message := fmt.Sprintf("%s not authenticated — run `%s` on the host or in container ", manifest.Install.Binary, command)
	return strings.ReplaceAll(message, "%", "%%") + "%s"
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
