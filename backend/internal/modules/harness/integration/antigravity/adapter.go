// Package antigravity connects Remote to Google's Antigravity CLI (agy)
// through the harness adapter contract: Adapter describes agy and translates
// between it and Remote, and the adapter bridge in integration/runner runs
// it.
package antigravity

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
)

// Adapter is agy's RemoteHarnessAdapter, its ExtensionManager for plugins,
// and its AccountKeeper for saved accounts.
type Adapter struct{}

var (
	_ adapter.RemoteHarnessAdapter = Adapter{}
	_ adapter.ExtensionManager     = Adapter{}
	_ adapter.LoginPlanReader      = Adapter{}
	_ adapter.CredentialChecker    = Adapter{}
	_ adapter.AccountKeeper        = Adapter{}
)

// Manifest returns agy's manifest.
func (Adapter) Manifest() adapter.Manifest {
	return manifest()
}

// Launch returns agy's arguments for run: stream-json input and output, the
// print timeout, plan mode or else no permission prompts, the model, the
// effort, the conversation to resume, and the options set. A project run
// with platform instructions also places them as an always-on rule file.
func (Adapter) Launch(run adapter.Run, at adapter.LaunchContext) (adapter.LaunchSpec, error) {
	req := run.Request
	timeout, ok := run.Options.String(optionPrintTimeout)
	if !ok {
		timeout = printTimeout
	}
	args := []string{"--input-format", "stream-json", "--output-format", "stream-json", "--print-timeout", timeout}
	if req.Mode == service.RunModePlan {
		// Plan uses agy's native mode and keeps its permission prompts.
		args = append(args, "--mode", string(service.RunModePlan))
	} else {
		args = append(args, "--dangerously-skip-permissions")
	}
	if model := strings.TrimSpace(req.Model); model != "" {
		args = append(args, "--model", model)
	}
	if effort := effortFlag(req.Preferences.ReasoningEffort); effort != "" {
		args = append(args, "--effort", effort)
	}
	if req.ResumeID != "" {
		args = append(args, "--conversation", req.ResumeID)
	}
	if sandbox, _ := run.Options.Bool(optionSandbox); sandbox {
		args = append(args, "--sandbox")
	}
	if agent, ok := run.Options.String(optionAgent); ok && strings.TrimSpace(agent) != "" {
		args = append(args, "--agent", strings.TrimSpace(agent))
	}
	if folders, ok := run.Options.List(optionAddDirs); ok {
		for _, folder := range folders {
			if folder = strings.TrimSpace(folder); folder != "" {
				args = append(args, "--add-dir", folder)
			}
		}
	}
	spec := adapter.LaunchSpec{Args: args}
	if at.Scope == adapter.ScopeProject {
		if rule := projectRule(req.Instructions.Platform); rule != nil {
			spec.Assets = append(spec.Assets, *rule)
		}
	}
	return spec, nil
}

// NewProtocol returns the stream-json protocol of one run.
func (Adapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return newProtocol(run.Request, promptWithSkills(run.Message.Skills(), run.Message.Text()))
}

// ClassifyFailure reads agy's stderr: a sign-in message is ErrNotSignedIn,
// and a full context window is service.ErrContextLimit.
func (Adapter) ClassifyFailure(failure adapter.Failure) error {
	switch {
	case isSignInError(failure.Stderr):
		return adapter.ErrNotSignedIn
	case compaction.LimitDiagnostic(failure.Stderr):
		return service.ErrContextLimit
	default:
		return nil
	}
}

// Capabilities reads agy's models from `agy models` and its effort and mode
// choices from `agy --help`, which prints to stderr. If both fail it returns
// the fallback catalog with a warning and the error. If only the models
// fail, usually because agy is not signed in, it returns the help-based
// catalog marked as fallback, with sign-in guidance, and that error.
func (Adapter) Capabilities(ctx context.Context, login adapter.Login) (service.Capabilities, error) {
	if login.Machine == nil {
		caps := fallbackCapabilities()
		caps.Warning = "Antigravity capabilities could not be read from the CLI"
		return caps, fmt.Errorf("antigravity capability discovery: nowhere to run agy")
	}
	models, modelsErr := login.Machine.Output(ctx, "models")
	help, helpErr := login.Machine.CombinedOutput(ctx, "--help")
	if modelsErr != nil && helpErr != nil {
		caps := fallbackCapabilities()
		caps.Warning = "Antigravity capabilities could not be read from the CLI"
		return caps, fmt.Errorf("antigravity capability discovery: models: %v; help: %w", modelsErr, helpErr)
	}
	caps := parseCLIOutputCatalog(string(models), string(help))
	if modelsErr != nil {
		caps.Source = service.CapabilitySourceFallback
		caps.Warning = "Sign in to Antigravity to load its model catalog"
		caps.UnavailableReason = "Sign in to Antigravity in Remote's harness settings, then refresh models."
		return caps, modelsErr
	}
	return caps, nil
}

// ListExtensions returns the plugins `agy plugin list --json` reports.
func (Adapter) ListExtensions(ctx context.Context, login adapter.Login) ([]adapter.Extension, error) {
	plugins, err := listPlugins(ctx, login.Machine)
	if err != nil {
		return nil, err
	}
	extensions := make([]adapter.Extension, 0, len(plugins))
	for _, plugin := range plugins {
		extensions = append(extensions, plugin.extension())
	}
	return extensions, nil
}

// InstallExtension installs the plugin source names, such as
// "name@marketplace", a folder, a .zip, or a URL, and returns it as agy then
// lists it: the plugin that appeared, or else the one named like source.
func (Adapter) InstallExtension(ctx context.Context, login adapter.Login, kind adapter.ExtensionKind, source string) (adapter.Extension, error) {
	if kind != adapter.ExtensionPlugin {
		return adapter.Extension{}, fmt.Errorf("%w: %s", ErrOnlyPlugins, kind)
	}
	before, err := listPlugins(ctx, login.Machine)
	if err != nil {
		return adapter.Extension{}, err
	}
	if _, err := login.Machine.Output(ctx, "plugin", "install", source); err != nil {
		return adapter.Extension{}, err
	}
	after, err := listPlugins(ctx, login.Machine)
	if err != nil {
		return adapter.Extension{}, err
	}
	installed, ok := installedPlugin(before, after, source)
	if !ok {
		return adapter.Extension{}, fmt.Errorf("%w: %s", ErrPluginNotInstalled, source)
	}
	return installed.extension(), nil
}

// RemoveExtension uninstalls the plugin id.
func (Adapter) RemoveExtension(ctx context.Context, login adapter.Login, kind adapter.ExtensionKind, id string) error {
	if kind != adapter.ExtensionPlugin {
		return fmt.Errorf("%w: %s", ErrOnlyPlugins, kind)
	}
	_, err := login.Machine.Output(ctx, "plugin", "uninstall", id)
	return err
}

// SetExtensionEnabled turns the plugin id on or off.
func (Adapter) SetExtensionEnabled(ctx context.Context, login adapter.Login, kind adapter.ExtensionKind, id string, enabled bool) error {
	if kind != adapter.ExtensionPlugin {
		return fmt.Errorf("%w: %s", ErrOnlyPlugins, kind)
	}
	command := "disable"
	if enabled {
		command = "enable"
	}
	_, err := login.Machine.Output(ctx, "plugin", command, id)
	return err
}

// LoginPlans reads the numbered menu printed by agy login --no-browser.
// Even a single plan needs an answer.
func (Adapter) LoginPlans(output string) []string {
	return loginPlans(output)
}

// CheckLogin accepts a legacy login or a unified login with its empty marker.
func (Adapter) CheckLogin(ctx context.Context, login adapter.Login) error {
	_, err := machineLogin(ctx, login.Machine)
	return err
}

// ReadLogin returns the saved account's login the credential files hold:
// agy's login file.
func (Adapter) ReadLogin(_ string, files map[string][]byte) (json.RawMessage, error) {
	return readLogin(files)
}

// WriteLogin returns files with login as agy's login file.
func (Adapter) WriteLogin(_ string, files map[string][]byte, login json.RawMessage) (map[string][]byte, error) {
	return writeLogin(files, login)
}

// AccountIdentity returns the Google account login signs in as; see
// accountIdentity.
func (Adapter) AccountIdentity(_ string, login json.RawMessage) map[string]string {
	return accountIdentity(login)
}

// DescribeAccount asks agy in the login's home whether its login is usable,
// and returns its email; see describeAccount.
func (Adapter) DescribeAccount(ctx context.Context, login adapter.Login) (adapter.AccountProfile, error) {
	return describeAccount(ctx, login.Machine)
}

// SessionFiles returns where agy keeps conversation id.
func (Adapter) SessionFiles(id string) []string {
	return []string{conversationsDir + "/" + id + conversationSuffix}
}
