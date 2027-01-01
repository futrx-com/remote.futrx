// Package module defines the provider-neutral contract implemented by every
// harness integration. A module combines static behavior metadata with the
// factory that creates its runtime provider and optional auth binding.
package module

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/execution"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// ExecutionScope names where a provider may run a chat: on the host
// (ScopeHost) or inside a project's container (ScopeProject).
type ExecutionScope string

// AuthMode names how a provider's login is handled: a platform-managed code,
// device, or API-key flow, an external login the platform cannot observe, or
// no login at all.
type AuthMode string

// SkillStrategy names how a provider invokes skills: not at all, as slash
// commands, as $-mentions, or through its instructions.
type SkillStrategy string

// SessionSupport describes which provider-native conversation operations the
// orchestration layer may use. Fork implies resume support.
type SessionSupport struct {
	// BindsInstructions fixes the system prompt at native session creation.
	BindsInstructions bool
	Resume            bool
	Fork              bool
}

// Features describes optional behavior the platform may expose for a harness.
// The provider still owns the concrete CLI flags and protocol translation.
type Features struct {
	Sessions         SessionSupport
	Skills           SkillStrategy
	ApplicationTools bool
	// AppOverrides replaces instructions and removes ambient tools.
	AppOverrides bool
	// CustomTools permits app-supplied functions in an overridden turn.
	CustomTools       bool
	ExecutionPolicies bool
	// Empty selects token streaming for modules that do not opt into block reveal.
	StreamingPresentation StreamingPresentation
}

// StreamingPresentation names how a provider's reply is revealed while it
// streams: token by token (StreamingTokens) or block by block (StreamingBlocks).
type StreamingPresentation string

// APIKeyAuth is the presentation for a managed API-key login: the HTTPS page
// where the user creates a key, that link's label, and the label of the key
// field.
type APIKeyAuth struct {
	CreateURL       string
	CreateLabel     string
	CredentialLabel string
}

// Pairing names the CLI family and the model vendor of a module that runs
// one harness's CLI against a third-party vendor's models.
type Pairing struct {
	Family      string
	FamilyLabel string
	Vendor      string
}

// LimitResetGuide is what users should know about the usage-limit resets on
// their plan, and the labelled HTTPS page where they use them when Remote
// cannot.
type LimitResetGuide struct {
	Note  string
	URL   string
	Label string
}

// Descriptor is the stable, provider-neutral declaration consumed by runtime
// policy and presentation. Installation and filesystem policy is deliberately
// kept in the factory's separate provisioning profile.
type Descriptor struct {
	ID                  service.ProviderID
	Label               string
	Default             bool
	ExecutionScopes     []ExecutionScope
	Auth                AuthMode
	AuthInstructions    string
	APIKeyAuth          *APIKeyAuth
	SatisfiesAccessGate bool
	Features            Features
	// Options describes supported controls. Never serialize the internal
	// descriptor directly to clients, especially secret environment names.
	Options adapter.OptionSet `json:"-"`
	// Pairing is set for a module that runs one harness's CLI against a
	// third-party vendor's models.
	Pairing *Pairing
	// LimitResetGuide is set when the vendor gives plans usage-limit resets.
	LimitResetGuide *LimitResetGuide
}

// GlobalOptions reads the current non-secret values for one harness at
// launch. A nil reader leaves all settings at their manifest defaults.
type GlobalOptions func(context.Context, service.ProviderID) (adapter.OptionValues, error)

// BuildDependencies are application-owned collaborators supplied once when a
// catalog builds its runtime. Factory owns their provider-specific projection.
type BuildDependencies struct {
	Projects              service.ProjectResolver
	Containers            provisioning.ContainerDependencies
	APIKeys               auth.APIKeyStore
	Accounts              *auth.AccountVault
	AccountAuthorizer     auth.AccountAuthorizer
	CredentialSyncTimeout time.Duration
	GlobalOptions         GlobalOptions
	// Launcher runs the providers' login commands.
	Launcher auth.Launcher
}

// Dependencies are the already-projected collaborators exposed to one
// provider build callback. Project adapters receive a shared preparer rather
// than the resolver and provisioning workflow separately.
type Dependencies struct {
	ProjectPreparer       service.ProjectPreparer
	CredentialCollector   provisioning.CredentialCollector
	RuntimeAssets         provisioning.RuntimeAssetProvisioner
	APIKeys               auth.APIKeyStore
	Accounts              *auth.AccountVault
	AccountAuthorizer     auth.AccountAuthorizer
	CredentialSyncTimeout time.Duration
	GlobalOptions         GlobalOptions
	// Launcher runs the provider's login commands.
	Launcher auth.Launcher
}

// ProjectPreparationPolicy declares the few provider-specific choices in the
// otherwise shared project lifecycle and provisioning workflow.
type ProjectPreparationPolicy struct {
	// CLIErrorOperation and CredentialErrorOperation retain established
	// provider-specific error prefixes instead of the shared defaults.
	CLIErrorOperation        string
	CredentialErrorOperation string
	// BeforeCredentials receives an isolated profile snapshot immediately before
	// the factory-owned preparer invokes the generic credential provisioner.
	BeforeCredentials func(provisioning.Profile) error
	// SkillLinksRequired makes compatibility-link migration fatal. It is best
	// effort by default.
	SkillLinksRequired bool
}

// Components are the runtime objects produced by a module. Auth is nil only
// when the descriptor explicitly declares AuthNone.
type Components struct {
	Provider service.Provider
	Auth     *auth.Binding
}

// BuildFunc creates one provider runtime from projected provider dependencies
// and the exact provisioning profile already validated by the factory. The
// profile is nil only for a host-only module with no local CLI installation.
type BuildFunc func(Dependencies, *provisioning.Profile) (Components, error)

// FactoryBuilder is the compile-time constructor contract implemented by each
// provider package and consumed by the explicit config composition root.
type FactoryBuilder func(host service.HostEnvironment) (Factory, error)

// Factory is immutable after construction. Descriptor and provisioning profile
// data are cloned at the boundary so callers cannot mutate registered policy.
type Factory struct {
	descriptor         Descriptor
	profile            *provisioning.Profile
	projectPreparation ProjectPreparationPolicy
	build              BuildFunc
}

// FactoryOption declares optional provider policy without exposing mutable
// factory state to provider packages.
type FactoryOption func(*Factory) error

// WithProjectPreparation declares provider-specific choices applied when the
// factory constructs its shared ProjectPreparer. Project modules receive the
// common default policy when this option is omitted.
func WithProjectPreparation(policy ProjectPreparationPolicy) FactoryOption {
	return func(factory *Factory) error {
		factory.projectPreparation = policy
		return nil
	}
}

// NewFactory returns a Factory holding copies of descriptor and profile, after
// applying options and validating the descriptor, profile, and project
// preparation policy. It fails with ErrInvalidFactory on a nil option, a
// failing option, an invalid declaration, or a nil build.
func NewFactory(
	descriptor Descriptor,
	profile *provisioning.Profile,
	build BuildFunc,
	options ...FactoryOption,
) (Factory, error) {
	factory := Factory{
		descriptor: cloneDescriptor(descriptor),
		profile:    cloneProfile(profile),
		build:      build,
	}
	for _, option := range options {
		if option == nil {
			return Factory{}, fmt.Errorf("%w: provider %q has a nil option", ErrInvalidFactory, factory.descriptor.ID)
		}
		if err := option(&factory); err != nil {
			return Factory{}, fmt.Errorf("%w: provider %q option: %v", ErrInvalidFactory, factory.descriptor.ID, err)
		}
	}
	if err := validateDescriptor(factory.descriptor, factory.profile); err != nil {
		return Factory{}, err
	}
	if err := validateProjectPreparation(factory.descriptor, factory.profile, factory.projectPreparation); err != nil {
		return Factory{}, err
	}
	if factory.build == nil {
		return Factory{}, fmt.Errorf("%w: provider %q has no builder", ErrInvalidFactory, factory.descriptor.ID)
	}
	return factory, nil
}

// Descriptor returns a copy of the factory's descriptor that callers may
// modify freely.
func (f Factory) Descriptor() Descriptor {
	return cloneDescriptor(f.descriptor)
}

// buildComponents projects deps for this provider (adding a shared
// execution.Preparer when it runs in projects), calls the build callback with a
// copy of the profile, and checks that the result has a provider with the
// descriptor's ID and an auth binding matching the declared AuthMode.
func (f Factory) buildComponents(deps BuildDependencies) (Components, error) {
	if f.build == nil {
		return Components{}, fmt.Errorf("%w: provider %q has no builder", ErrInvalidFactory, f.descriptor.ID)
	}
	var profile *provisioning.Profile
	if f.profile != nil {
		cloned := f.profile.Clone()
		profile = &cloned
	}
	providerDependencies := Dependencies{
		CredentialCollector:   deps.Containers.Credentials,
		RuntimeAssets:         deps.Containers.RuntimeAssets,
		APIKeys:               deps.APIKeys,
		Accounts:              deps.Accounts,
		AccountAuthorizer:     deps.AccountAuthorizer,
		CredentialSyncTimeout: deps.CredentialSyncTimeout,
		Launcher:              deps.Launcher,
		GlobalOptions:         deps.GlobalOptions,
	}
	if supportsExecutionScope(f.descriptor, ScopeProject) {
		providerDependencies.ProjectPreparer = execution.New(
			deps.Projects,
			deps.Containers,
			execution.Options{
				Provider:                 f.descriptor.ID,
				Profile:                  *profile,
				CLIErrorOperation:        f.projectPreparation.CLIErrorOperation,
				CredentialErrorOperation: f.projectPreparation.CredentialErrorOperation,
				BeforeCredentials:        f.projectPreparation.BeforeCredentials,
				SkillLinksRequired:       f.projectPreparation.SkillLinksRequired,
			},
		)
	}
	components, err := f.build(providerDependencies, profile)
	if err != nil {
		return Components{}, fmt.Errorf("build agent %q: %w", f.descriptor.ID, err)
	}
	if components.Provider == nil {
		return Components{}, fmt.Errorf("%w: provider %q builder returned nil", ErrInvalidFactory, f.descriptor.ID)
	}
	if components.Provider.ID() != f.descriptor.ID {
		return Components{}, fmt.Errorf(
			"%w: descriptor %q built provider %q",
			ErrInvalidFactory,
			f.descriptor.ID,
			components.Provider.ID(),
		)
	}
	if err := validateAuth(f.descriptor, components.Auth); err != nil {
		return Components{}, err
	}
	return components, nil
}

// validateProjectPreparation rejects a preparation policy on a host-only
// provider, and credential customizations on a project provider whose profile
// has no credentials to seed.
func validateProjectPreparation(
	descriptor Descriptor,
	profile *provisioning.Profile,
	policy ProjectPreparationPolicy,
) error {
	projectScoped := supportsExecutionScope(descriptor, ScopeProject)
	if !projectScoped && hasProjectPreparationPolicy(policy) {
		return fmt.Errorf("%w: host-only provider %q declares project preparation", ErrInvalidFactory, descriptor.ID)
	}
	if !projectScoped {
		return nil
	}
	if profile != nil && profile.Credentials.Empty() &&
		(policy.CredentialErrorOperation != "" || policy.BeforeCredentials != nil) {
		return fmt.Errorf("%w: provider %q customizes credentials without credential policy", ErrInvalidFactory, descriptor.ID)
	}
	return nil
}

// hasProjectPreparationPolicy reports whether policy sets any field.
func hasProjectPreparationPolicy(policy ProjectPreparationPolicy) bool {
	return policy.CLIErrorOperation != "" ||
		policy.CredentialErrorOperation != "" ||
		policy.BeforeCredentials != nil ||
		policy.SkillLinksRequired
}

// supportsExecutionScope reports whether descriptor lists scope among its
// execution scopes.
func supportsExecutionScope(descriptor Descriptor, scope ExecutionScope) bool {
	for _, candidate := range descriptor.ExecutionScopes {
		if candidate == scope {
			return true
		}
	}
	return false
}

// validateDescriptor checks a provider declaration: a valid ID and a label,
// valid scopes and profile, a consistent auth mode, fork only with resume, and
// known streaming and skill settings with non-empty skill roots (none when
// skills are off). Errors wrap ErrInvalidFactory.
func validateDescriptor(descriptor Descriptor, profile *provisioning.Profile) error {
	id := string(descriptor.ID)
	if !service.ValidProviderID(descriptor.ID) {
		return fmt.Errorf("%w: provider ID %q is invalid", ErrInvalidFactory, id)
	}
	if strings.TrimSpace(descriptor.Label) == "" {
		return fmt.Errorf("%w: provider %q has no label", ErrInvalidFactory, descriptor.ID)
	}
	if err := validateScopes(descriptor, profile); err != nil {
		return err
	}
	if err := validateAuthMode(descriptor); err != nil {
		return err
	}
	if descriptor.Features.Sessions.Fork && !descriptor.Features.Sessions.Resume {
		return fmt.Errorf("%w: provider %q declares fork without resume", ErrInvalidFactory, descriptor.ID)
	}
	switch descriptor.Features.StreamingPresentation {
	case "", StreamingTokens, StreamingBlocks:
	default:
		return fmt.Errorf("%w: provider %q has unknown streaming presentation %q", ErrInvalidFactory, descriptor.ID, descriptor.Features.StreamingPresentation)
	}
	switch descriptor.Features.Skills {
	case SkillsNone, SkillsSlashCommand, SkillsDollarMention, SkillsInstructions:
	default:
		return fmt.Errorf("%w: provider %q has unknown skill strategy %q", ErrInvalidFactory, descriptor.ID, descriptor.Features.Skills)
	}
	return nil
}

// validateScopes checks that the descriptor lists at least one known scope
// without repeats, that a default provider can run on the host, and that a
// project provider has a profile; it then validates any profile.
func validateScopes(descriptor Descriptor, profile *provisioning.Profile) error {
	if len(descriptor.ExecutionScopes) == 0 {
		return fmt.Errorf("%w: provider %q has no execution scope", ErrInvalidFactory, descriptor.ID)
	}
	seen := make(map[ExecutionScope]bool, len(descriptor.ExecutionScopes))
	projectScoped := false
	for _, scope := range descriptor.ExecutionScopes {
		if scope != ScopeHost && scope != ScopeProject {
			return fmt.Errorf("%w: provider %q has unknown execution scope %q", ErrInvalidFactory, descriptor.ID, scope)
		}
		if seen[scope] {
			return fmt.Errorf("%w: provider %q repeats execution scope %q", ErrInvalidFactory, descriptor.ID, scope)
		}
		seen[scope] = true
		projectScoped = projectScoped || scope == ScopeProject
	}
	if descriptor.Default && !seen[ScopeHost] {
		return fmt.Errorf("%w: default provider %q does not support host execution", ErrInvalidFactory, descriptor.ID)
	}
	if projectScoped && profile == nil {
		return fmt.Errorf("%w: project provider %q has no profile", ErrInvalidFactory, descriptor.ID)
	}
	if profile != nil {
		return validateProfile(descriptor.ID, profile, projectScoped)
	}
	return nil
}

// validateProfile checks that a provisioning profile belongs to provider id
// and is complete: CLI name, binary, valid version, positive timeouts, version
// arguments when needed, an image label for project providers, a package or
// script for its install mode, unique and valid persistent-state mounts, and
// valid runtime assets. Errors wrap ErrInvalidFactory.
func validateProfile(id service.ProviderID, profile *provisioning.Profile, projectScoped bool) error {
	if profile.ID != string(id) {
		return fmt.Errorf("%w: provider %q has profile %q", ErrInvalidFactory, id, profile.ID)
	}
	cli := profile.CLI
	if strings.TrimSpace(cli.Name) == "" || strings.TrimSpace(cli.Binary) == "" || strings.TrimSpace(cli.Version) == "" {
		return fmt.Errorf("%w: provider %q has incomplete CLI policy", ErrInvalidFactory, id)
	}
	if !provisioning.ValidCLIVersion(cli.Version) {
		return fmt.Errorf("%w: provider %q has invalid CLI version %q", ErrInvalidFactory, id, cli.Version)
	}
	if cli.InstallTimeout <= 0 {
		return fmt.Errorf("%w: provider %q has a non-positive CLI install timeout", ErrInvalidFactory, id)
	}
	if cli.WaitTimeout <= 0 {
		return fmt.Errorf("%w: provider %q has a non-positive CLI wait timeout", ErrInvalidFactory, id)
	}
	if (cli.CheckVersion || cli.ReportVersion) && len(cli.VersionArgs) == 0 {
		return fmt.Errorf("%w: provider %q has no CLI version arguments", ErrInvalidFactory, id)
	}
	for _, argument := range cli.VersionArgs {
		if strings.TrimSpace(argument) == "" || strings.ContainsRune(argument, '\x00') {
			return fmt.Errorf("%w: provider %q has an invalid CLI version argument", ErrInvalidFactory, id)
		}
	}
	if projectScoped && strings.TrimSpace(cli.ImageLabel) == "" {
		return fmt.Errorf("%w: project provider %q has no image label", ErrInvalidFactory, id)
	}
	switch cli.InstallMode {
	case provisioning.InstallWithNPM, provisioning.InstallWithImageRepair:
		if strings.TrimSpace(cli.PackageName) == "" {
			return fmt.Errorf("%w: provider %q has no CLI package", ErrInvalidFactory, id)
		}
	case provisioning.InstallWithScript:
		if strings.TrimSpace(cli.InstallScript) == "" {
			return fmt.Errorf("%w: provider %q has no install script", ErrInvalidFactory, id)
		}
	default:
		return fmt.Errorf("%w: provider %q has unknown install mode %q", ErrInvalidFactory, id, cli.InstallMode)
	}
	seenDevices := make(map[string]bool, len(profile.PersistentState))
	seenHosts := make(map[string]bool, len(profile.PersistentState))
	seenTargets := make(map[string]bool, len(profile.PersistentState))
	for _, state := range profile.PersistentState {
		if err := state.Validate(); err != nil {
			return fmt.Errorf("%w: provider %q has invalid persistent state: %v", ErrInvalidFactory, id, err)
		}
		if seenDevices[state.Device] || seenHosts[state.HostDirectory] || seenTargets[state.ContainerPath] {
			return fmt.Errorf("%w: provider %q repeats a persistent-state mount", ErrInvalidFactory, id)
		}
		seenDevices[state.Device] = true
		seenHosts[state.HostDirectory] = true
		seenTargets[state.ContainerPath] = true
	}
	for _, asset := range profile.RuntimeAssets {
		if err := asset.Validate(); err != nil {
			return fmt.Errorf("%w: provider %q has an invalid runtime template: %v", ErrInvalidFactory, id, err)
		}
	}
	return nil
}

// validateAuthMode checks that the descriptor's auth mode is known and
// consistent: managed and external modes need instructions, only API-key mode
// has (complete, HTTPS) API-key settings, external auth cannot satisfy the
// access gate, and AuthNone has neither instructions nor API-key settings.
func validateAuthMode(descriptor Descriptor) error {
	switch descriptor.Auth {
	case AuthManagedCode, AuthManagedDevice, AuthManagedAPIKey, AuthExternal:
		if strings.TrimSpace(descriptor.AuthInstructions) == "" {
			return fmt.Errorf("%w: provider %q auth has no instructions", ErrInvalidFactory, descriptor.ID)
		}
		if descriptor.Auth == AuthManagedAPIKey {
			if descriptor.APIKeyAuth == nil {
				return fmt.Errorf("%w: provider %q API-key auth has no configuration", ErrInvalidFactory, descriptor.ID)
			}
			createURL, err := url.ParseRequestURI(strings.TrimSpace(descriptor.APIKeyAuth.CreateURL))
			if err != nil || createURL.Scheme != "https" || createURL.Host == "" {
				return fmt.Errorf("%w: provider %q API-key URL must be absolute HTTPS", ErrInvalidFactory, descriptor.ID)
			}
			if strings.TrimSpace(descriptor.APIKeyAuth.CreateLabel) == "" {
				return fmt.Errorf("%w: provider %q API-key link has no label", ErrInvalidFactory, descriptor.ID)
			}
			if strings.TrimSpace(descriptor.APIKeyAuth.CredentialLabel) == "" {
				return fmt.Errorf("%w: provider %q API-key credential has no label", ErrInvalidFactory, descriptor.ID)
			}
		} else if descriptor.APIKeyAuth != nil {
			return fmt.Errorf("%w: provider %q has API-key configuration for auth mode %q", ErrInvalidFactory, descriptor.ID, descriptor.Auth)
		}
		if descriptor.Auth == AuthExternal && descriptor.SatisfiesAccessGate {
			return fmt.Errorf("%w: provider %q external auth cannot satisfy the access gate", ErrInvalidFactory, descriptor.ID)
		}
	case AuthNone:
		if strings.TrimSpace(descriptor.AuthInstructions) != "" || descriptor.APIKeyAuth != nil {
			return fmt.Errorf("%w: provider %q has instructions for auth mode %q", ErrInvalidFactory, descriptor.ID, descriptor.Auth)
		}
	default:
		return fmt.Errorf("%w: provider %q has unknown auth mode %q", ErrInvalidFactory, descriptor.ID, descriptor.Auth)
	}
	return nil
}

// validateAuth checks the auth binding a build returned against the
// descriptor: none for AuthNone, otherwise one with the provider's ID and the
// flow for its AuthMode that exposes a managed login service (status and
// subscribe) exactly when the mode is not AuthExternal.
func validateAuth(descriptor Descriptor, binding *auth.Binding) error {
	if descriptor.Auth == AuthNone {
		if binding != nil {
			return fmt.Errorf("%w: provider %q declares no auth but built a binding", ErrInvalidFactory, descriptor.ID)
		}
		return nil
	}
	if binding == nil {
		return fmt.Errorf("%w: provider %q did not build an auth binding", ErrInvalidFactory, descriptor.ID)
	}
	if binding.ID() != descriptor.ID {
		return fmt.Errorf("%w: provider %q built auth binding %q", ErrInvalidFactory, descriptor.ID, binding.ID())
	}
	wantFlow := map[AuthMode]auth.Flow{
		AuthManagedCode:   auth.FlowCode,
		AuthManagedDevice: auth.FlowDevice,
		AuthManagedAPIKey: auth.FlowAPIKey,
		AuthExternal:      auth.FlowExternal,
	}[descriptor.Auth]
	if binding.Flow() != wantFlow {
		return fmt.Errorf("%w: provider %q auth flow is %q, want %q", ErrInvalidFactory, descriptor.ID, binding.Flow(), wantFlow)
	}
	if descriptor.Auth == AuthExternal && binding.Available() {
		return fmt.Errorf("%w: provider %q external auth exposes a managed service", ErrInvalidFactory, descriptor.ID)
	}
	if descriptor.Auth != AuthExternal && !binding.Available() {
		return fmt.Errorf("%w: provider %q managed auth is unavailable", ErrInvalidFactory, descriptor.ID)
	}
	return nil
}

// cloneDescriptor returns a copy of descriptor that shares no slices or
// pointers with it.
func cloneDescriptor(descriptor Descriptor) Descriptor {
	descriptor.Options = slices.Clone(descriptor.Options)
	for i := range descriptor.Options {
		o := &descriptor.Options[i]
		o.Choices = slices.Clone(o.Choices)
		o.Default = slices.Clone(o.Default)
		if o.Min != nil {
			min := *o.Min
			o.Min = &min
		}
		if o.Max != nil {
			max := *o.Max
			o.Max = &max
		}
	}
	descriptor.ExecutionScopes = append([]ExecutionScope(nil), descriptor.ExecutionScopes...)
	if descriptor.APIKeyAuth != nil {
		apiKeyAuth := *descriptor.APIKeyAuth
		descriptor.APIKeyAuth = &apiKeyAuth
	}
	if descriptor.Pairing != nil {
		pairing := *descriptor.Pairing
		descriptor.Pairing = &pairing
	}
	if descriptor.LimitResetGuide != nil {
		guide := *descriptor.LimitResetGuide
		descriptor.LimitResetGuide = &guide
	}
	return descriptor
}

// cloneProfile returns a deep copy of profile, or nil when it is nil.
func cloneProfile(profile *provisioning.Profile) *provisioning.Profile {
	if profile == nil {
		return nil
	}
	cloned := profile.Clone()
	return &cloned
}
