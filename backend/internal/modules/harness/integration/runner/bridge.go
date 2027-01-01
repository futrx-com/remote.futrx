package runner

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// NewFactory is the bridge from the adapter contract to the platform: it
// turns harness into the module.Factory the catalog registers. The
// descriptor and provisioning profile come from the manifest, and the
// provider runs each turn through a Session.
//
// The bridge runs harnesses whose first sign-in method is external, a
// pasted code, or a device code, or that need no sign-in. A file-based
// login is copied into project containers before each run, and one that
// runs refresh is copied back after each one. A pasted-code login kept in
// files may keep saved accounts, each run in its own isolated home; with
// Platform.Quota, the provider also reads every account's plan limits.
// API-key methods, saved accounts of a device-code login or of a login kept
// in a folder, and a login kept in both files and a folder return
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
	if profile.WorkspaceSkills != nil && slices.Contains(manifest.Scopes, adapter.ScopeProject) {
		// The CLI sees the project's skills only through the link, so a run
		// cannot go without it. The caller's own policy comes after.
		options = append([]module.FactoryOption{module.WithProjectPreparation(module.ProjectPreparationPolicy{SkillLinksRequired: true})}, options...)
	}
	return module.NewFactory(descriptor, &profile, func(deps module.Dependencies, validated *provisioning.Profile) (module.Components, error) {
		return build(harness, manifest, host, deps, *validated)
	}, options...)
}

// build returns the provider and sign-in binding of harness for deps: the
// host sign-in of its first method and, when a file-based method keeps saved
// accounts and the platform has an account vault, the account service its
// sign-in, runs, and plan-limit reads share; an api-key method's keys.
func build(harness adapter.RemoteHarnessAdapter, manifest adapter.Manifest, host service.HostEnvironment, deps module.Dependencies, profile provisioning.Profile) (module.Components, error) {
	signIn := newHostSignIn(harness, manifest, host, deps.Launcher)
	if signIn.method.Kind == adapter.AuthAPIKey {
		keys, err := openKeys(harness, manifest, signIn.method, deps)
		if err != nil {
			return module.Components{}, err
		}
		signIn.keys = keys
	}
	var store *accountStore
	if signIn.method.SavedAccounts && managedLogin(signIn.method.Kind) && deps.Accounts != nil {
		store = newAccountStore(harness.(adapter.AccountKeeper), manifest, host, signIn)
		config := auth.AccountConfig{
			Provider:            manifest.ID,
			Label:               manifest.Label,
			Credentials:         store,
			ExclusiveRotation:   signIn.method.Credentials.Exclusive,
			Login:               accountLoginFlow{store: store},
			ReplacePendingLogin: signIn.replacesPendingLogin(),
			// Account logins write to a private home, so runs may continue
			// during one.
			LoginMayWriteHost: false,
			Changed:           signIn.broadcast,
		}
		if signIn.method.Kind == adapter.AuthImported {
			config.Login = nil
			config.Changed = nil // The import binding publishes directly on commit.
			config.Import = store.importCredential
			config.ModelProvider = harness.(adapter.ImportedLogin).ModelProvider
		}
		if sharing, ok := harness.(adapter.ConcurrentLogin); ok {
			config.AccessOnly = sharing.AccessOnly
			config.Renew = store.renew
		}
		accounts, err := deps.Accounts.Open(context.Background(), config)
		if err != nil {
			return module.Components{}, fmt.Errorf("open saved %s accounts: %w", manifest.Label, err)
		}
		signIn.accounts = accounts
		store.accounts = accounts
	}
	p := newProvider(harness, manifest, host, deps, profile, store, signIn)
	components := module.Components{Provider: p}
	if reader, ok := harness.(adapter.QuotaReader); ok && manifest.Features.Platform.Quota {
		components.Provider = &quotaProvider{provider: p, usage: newPlanUsage(reader, p, store)}
	}
	if binding, ok := signIn.binding(); ok {
		components.Auth = &binding
	}
	return components, nil
}

// openKeys returns the keys of method, an api-key method: the one key the
// platform stores for the harness, or, when the method keeps saved
// accounts, its named keys. The adapter checks each key.
func openKeys(harness adapter.RemoteHarnessAdapter, manifest adapter.Manifest, method adapter.SignInMethod, deps module.Dependencies) (*auth.APIKeyService, error) {
	validator := keyValidator{validator: harness.(adapter.KeyValidator), method: method}
	keys, err := auth.NewAPIKeyService(context.Background(), manifest.ID, deps.APIKeys, validator, deps.AccountAuthorizer)
	if err != nil {
		return nil, fmt.Errorf("open the %s key: %w", manifest.Label, err)
	}
	if method.SavedAccounts {
		if err := keys.EnableAccounts(context.Background(), deps.Accounts, manifest.Label); err != nil {
			return nil, fmt.Errorf("open saved %s keys: %w", manifest.Label, err)
		}
	}
	return keys, nil
}

// descriptorOf returns the module descriptor manifest describes. Its sign-in
// mode is the first method's; it returns ErrUnsupportedSignIn for a method
// the bridge cannot run yet.
func descriptorOf(manifest adapter.Manifest) (module.Descriptor, error) {
	descriptor := module.Descriptor{
		ID:                  manifest.ID,
		Options:             manifest.Options,
		Label:               manifest.Label,
		Default:             manifest.Default,
		SatisfiesAccessGate: manifest.UnlocksOnboarding,
		Auth:                module.AuthNone,
		Features: module.Features{
			Sessions: module.SessionSupport{
				BindsInstructions: manifest.Features.Sessions.BindsInstructions,
				Resume:            manifest.Features.Sessions.Resume,
				Fork:              manifest.Features.Sessions.Fork,
			},
			Skills:                skillStrategy(manifest.Skills.Invocation),
			ApplicationTools:      manifest.Features.Platform.ApplicationTools,
			AppOverrides:          manifest.Features.Platform.AppOverrides,
			CustomTools:           manifest.Features.Platform.CustomTools,
			ExecutionPolicies:     manifest.Features.Turns.ExecutionPolicies,
			StreamingPresentation: module.StreamingPresentation(manifest.Features.Platform.Streaming),
		},
	}
	if pairing := manifest.Pairing; pairing != nil {
		descriptor.Pairing = &module.Pairing{Family: pairing.Family, FamilyLabel: pairing.FamilyLabel, Vendor: pairing.Vendor}
	}
	if guide := manifest.LimitResetGuide; guide != nil {
		descriptor.LimitResetGuide = &module.LimitResetGuide{Note: guide.Note, URL: guide.URL, Label: guide.Label}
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
		case method.SavedAccounts && method.Kind != adapter.AuthAPIKey && !managedLogin(method.Kind):
			return module.Descriptor{}, fmt.Errorf("%w: %s keeps saved accounts of a %s login", ErrUnsupportedSignIn, manifest.ID, method.Kind)
		case len(method.Credentials.Files) > 0 && method.Credentials.Directory != "":
			// Containers take a login's files or its folder, not both.
			return module.Descriptor{}, fmt.Errorf("%w: %s keeps its login in files and a folder", ErrUnsupportedSignIn, manifest.ID)
		case method.Kind == adapter.AuthImported:
			descriptor.Auth = module.AuthManagedAPIKey
			descriptor.APIKeyAuth = &module.APIKeyAuth{
				CreateURL: method.Key.CreateURL, CreateLabel: method.Key.CreateLabel, CredentialLabel: "provider:key or one auth.json entry",
			}
		case method.Kind == adapter.AuthExternal:
			descriptor.Auth = module.AuthExternal
		case method.Kind == adapter.AuthPastedCode:
			descriptor.Auth = module.AuthManagedCode
		case method.Kind == adapter.AuthDeviceCode:
			descriptor.Auth = module.AuthManagedDevice
		case method.Kind == adapter.AuthAPIKey && (len(method.Key.Fields) != 1 || !method.Key.Fields[0].Secret || method.Key.CreateURL == ""):
			// Remote stores one secret key per harness or saved account, and
			// shows where to get it.
			return module.Descriptor{}, fmt.Errorf("%w: %s asks for a key form other than one secret field with a link to get it", ErrUnsupportedSignIn, manifest.ID)
		case method.Kind == adapter.AuthAPIKey:
			descriptor.Auth = module.AuthManagedAPIKey
			descriptor.APIKeyAuth = &module.APIKeyAuth{
				CreateURL: method.Key.CreateURL, CreateLabel: method.Key.CreateLabel, CredentialLabel: method.Key.Fields[0].Label,
			}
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
	if dir := manifest.Skills.LinkedWorkspaceDir(); dir != "" {
		profile.WorkspaceSkills = &provisioning.WorkspaceSkills{WorkspaceHome: path.Join(service.ProjectWorkspacePath, dir)}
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
// refreshed the container's, and is copied back after each run into a host
// folder kept private. A file the host lacks is skipped, so without a
// Remote login a project keeps any login made inside it. A file kept beside
// the home (Home.Beside) is copied from beside the host home, unless the
// server moved that home with Home.EnvVar, to beside the container's.
//
// A credential folder is copied file by file the same way, newer copy
// winning, and copied back after each run while the host has a login. A
// project run with no login on the host or in the container fails before
// the CLI starts, telling the user to sign in.
//
// SeedOnLaunch also copies the login into every container when it starts.
func credentialsOf(manifest adapter.Manifest, host service.HostEnvironment) provisioning.CredentialSpec {
	spec := provisioning.CredentialSpec{Name: string(manifest.ID)}
	if len(manifest.Auth.Methods) == 0 {
		return spec
	}
	method := manifest.Auth.Methods[0]
	if method.Kind == adapter.AuthImported || !managedLogin(method.Kind) {
		return spec
	}
	hostHome, home := hostCLIHome(manifest, host), containerHome(manifest)
	hostFiles := hostLoginFiles(manifest, method, host)
	for _, file := range method.Credentials.Files {
		spec.Files = append(spec.Files, provisioning.CredentialFile{
			HostPath:          hostFiles.paths[file],
			ContainerPath:     containerLoginPath(manifest, home, file, len(manifest.Home.Beside) == 0),
			Mode:              credentialFileMode,
			HostAuthoritative: !method.Credentials.Refreshed,
		})
	}
	if folder := homeFolderOf(manifest, method.Credentials.Files); folder != "" {
		spec.ContainerDir = path.Join(home, folder)
		if method.Credentials.Refreshed {
			spec.HostDir = filepath.Join(hostHome, folder)
		}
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
	if !spec.Empty() {
		spec.SeedOnLaunch = method.Credentials.SeedOnLaunch
	}
	return spec
}

// homeFolderOf returns the folder, relative to the CLI home, of the first
// of files kept in the home rather than beside it: "." for one directly in
// the home, or empty when every file is kept beside it.
func homeFolderOf(manifest adapter.Manifest, files []string) string {
	for _, file := range files {
		if !slices.Contains(manifest.Home.Beside, file) {
			return path.Dir(file)
		}
	}
	return ""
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

// managedLogin reports whether the account service manages native files.
func managedLogin(kind adapter.AuthKind) bool {
	return kind == adapter.AuthPastedCode || kind == adapter.AuthDeviceCode || kind == adapter.AuthImported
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
