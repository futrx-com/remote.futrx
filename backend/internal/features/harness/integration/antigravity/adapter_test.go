package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// helpText is the part of `agy --help` (1.5.29) the catalog reads.
const helpText = `Usage of antigravity:
  --effort                        Reasoning effort for the current CLI session (none|low|medium|high|xhigh|max)
  --mode                          Set the agent execution mode for this session (accept-edits, auto, plan)
  --model                         Model for the current CLI session
`

// scriptedMachine is a Machine whose CLI answers each command from a
// script, and records the commands it ran.
type scriptedMachine struct {
	answers  map[string]string
	failures map[string]error
	workDir  string
	commands []string
}

// Home returns agy's home.
func (m *scriptedMachine) Home() string { return "/root/.gemini" }

// WorkDir returns the working folder.
func (m *scriptedMachine) WorkDir() string { return m.workDir }

// Output answers from the script.
func (m *scriptedMachine) Output(_ context.Context, args ...string) ([]byte, error) {
	command := strings.Join(args, " ")
	m.commands = append(m.commands, command)
	if err := m.failures[command]; err != nil {
		return nil, err
	}
	return []byte(m.answers[command]), nil
}

// CombinedOutput answers from the script.
func (m *scriptedMachine) CombinedOutput(ctx context.Context, args ...string) ([]byte, error) {
	return m.Output(ctx, args...)
}

// Converse is not used.
func (m *scriptedMachine) Converse(context.Context, adapter.Protocol, ...string) error {
	return errors.New("not scripted")
}

// ReadFile is not used.
func (m *scriptedMachine) ReadFile(context.Context, string, int64) ([]byte, error) {
	return nil, errors.New("not scripted")
}

// Glob is not used.
func (m *scriptedMachine) Glob(context.Context, string) ([]string, error) {
	return nil, errors.New("not scripted")
}

// Remove is not used.
func (m *scriptedMachine) Remove(context.Context, string) error { return errors.New("not scripted") }

// PrivateDir is not used.
func (m *scriptedMachine) PrivateDir(context.Context) (string, func(), error) {
	return "", nil, errors.New("not scripted")
}

// TestManifestIsValidAndRegistrable checks that the manifest passes the
// adapter's rules, the interfaces it claims are there, and the bridge builds
// a factory from it.
func TestManifestIsValidAndRegistrable(t *testing.T) {
	if err := adapter.Validate(Adapter{}); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if _, err := NewFactory(service.HostEnvironment{}); err != nil {
		t.Fatalf("NewFactory() = %v", err)
	}
}

// TestLaunchArguments checks agy's arguments: stream-json both ways with no
// prompt in argv, permission handling per mode, the model, effort,
// conversation, and options, and the project rule file.
func TestLaunchArguments(t *testing.T) {
	a := Adapter{}
	base, err := a.Launch(adapter.Run{Request: service.RunRequest{Prompt: "do the thing"}}, adapter.LaunchContext{Scope: adapter.ScopeHost})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--input-format", "stream-json", "--output-format", "stream-json", "--print-timeout", printTimeout, "--dangerously-skip-permissions"}
	if !slices.Equal(base.Args, want) || len(base.Assets) != 0 {
		t.Fatalf("base spec = %+v, want args %q and no assets", base, want)
	}

	options, err := a.Manifest().Options.Resolve(adapter.OptionValues{
		optionSandbox: json.RawMessage(`true`),
		optionAgent:   json.RawMessage(`"reviewer"`),
		optionAddDirs: json.RawMessage(`["/workspace/docs"," "]`),
	})
	if err != nil {
		t.Fatalf("Resolve() = %v", err)
	}
	full, err := a.Launch(adapter.Run{
		Request: service.RunRequest{
			Model: "gemini-3-pro", Mode: service.RunModePlan, ResumeID: "abc-123",
			Preferences:  service.RunPreferences{ReasoningEffort: "xhigh"},
			Instructions: service.ProjectInstructions{Platform: "Remote defaults"},
		},
		Options: options,
	}, adapter.LaunchContext{Scope: adapter.ScopeProject})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(full.Args, " ")
	for _, want := range []string{"--mode plan", "--model gemini-3-pro", "--effort xhigh", "--conversation abc-123", "--sandbox", "--agent reviewer", "--add-dir /workspace/docs"} {
		if !strings.Contains(joined, want) {
			t.Errorf("args %q lack %q", full.Args, want)
		}
	}
	if strings.Contains(joined, "--dangerously-skip-permissions") || strings.Count(joined, "--add-dir") != 1 {
		t.Fatalf("plan mode must keep permission prompts, and a blank folder is skipped: %q", full.Args)
	}
	if len(full.Assets) != 1 || full.Assets[0].Path != "/root/.gemini/config/rules/remote-project.md" ||
		string(full.Assets[0].Content) != "---\ntrigger: always_on\n---\n\nRemote defaults\n" || full.Assets[0].Validate() != nil {
		t.Fatalf("project rule = %+v", full.Assets)
	}
	if err := full.Validate(a.Manifest(), adapter.Run{}); err != nil {
		t.Fatalf("LaunchSpec.Validate() = %v", err)
	}
}

// TestEffortFlag checks that agy's own efforts pass through and the older
// shared "minimal" becomes low.
func TestEffortFlag(t *testing.T) {
	for effort, want := range map[service.ReasoningEffort]string{
		"": "", "none": "none", "minimal": "low", "low": "low", "medium": "medium",
		"high": "high", "xhigh": "xhigh", "max": "max", "bad;arg": "",
	} {
		if got := effortFlag(effort); got != want {
			t.Errorf("effortFlag(%q) = %q, want %q", effort, got, want)
		}
	}
}

// TestClassifyFailure checks agy 1.5.29's real sign-in message and a full
// context window on stderr.
func TestClassifyFailure(t *testing.T) {
	a := Adapter{}
	signIn := "Error: authentication required. Run 'antigravity' to log in, then retry.\nerror: authentication failed or timed out\n"
	if err := a.ClassifyFailure(adapter.Failure{ExitCode: 1, Stderr: signIn}); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Errorf("ClassifyFailure(sign in) = %v", err)
	}
	if err := a.ClassifyFailure(adapter.Failure{ExitCode: 1, Stderr: "prompt is too long: 250000 tokens"}); !errors.Is(err, service.ErrContextLimit) {
		t.Errorf("ClassifyFailure(context) = %v", err)
	}
	if err := a.ClassifyFailure(adapter.Failure{ExitCode: 1, Stderr: "Command rejected by the enterprise policy"}); err != nil {
		t.Errorf("ClassifyFailure(policy) = %v, want nil", err)
	}
}

// TestCapabilities checks the live catalog from `agy models` and the help
// on stderr, the help-only fallback when agy is not signed in, and the
// fallback when agy is missing.
func TestCapabilities(t *testing.T) {
	a := Adapter{}
	machine := &scriptedMachine{answers: map[string]string{
		"models": "Available models:\nGemini 3.5 Flash (High)\nGemini 3.1 Pro (High)\n", "--help": helpText,
	}}
	caps, err := a.Capabilities(context.Background(), adapter.Login{Machine: machine})
	if err != nil || caps.Source != service.CapabilitySourceLive || len(caps.Models) != 3 {
		t.Fatalf("Capabilities() = %+v, %v", caps, err)
	}
	var efforts []string
	for _, option := range caps.Models[1].ReasoningEfforts {
		efforts = append(efforts, option.Value)
	}
	if !slices.Equal(efforts[1:], []string{"none", "low", "medium", "high", "xhigh", "max"}) ||
		!slices.ContainsFunc(caps.Modes, func(mode service.CapabilityOption) bool { return mode.Value == string(service.RunModePlan) }) {
		t.Fatalf("efforts %q, modes %+v", efforts, caps.Modes)
	}

	signedOut := &scriptedMachine{
		answers:  map[string]string{"--help": helpText},
		failures: map[string]error{"models": errors.New("Please sign in to view available models")},
		workDir:  service.ProjectWorkspacePath,
	}
	caps, err = a.Capabilities(context.Background(), adapter.Login{Machine: signedOut})
	if err == nil || caps.Source != service.CapabilitySourceFallback || !strings.Contains(caps.UnavailableReason, "harness settings") {
		t.Fatalf("Capabilities(signed out) = %+v, %v", caps, err)
	}

	missing := &scriptedMachine{failures: map[string]error{"models": errors.New("not found"), "--help": errors.New("not found")}}
	if caps, err := a.Capabilities(context.Background(), adapter.Login{Machine: missing}); err == nil || caps.Source != service.CapabilitySourceFallback || len(caps.Models) == 0 {
		t.Fatalf("Capabilities(missing) = %+v, %v", caps, err)
	}
}

// TestPlugins checks listing, installing, turning off, and removing plugins
// against agy 1.5.29's real `plugin list --json` output.
func TestPlugins(t *testing.T) {
	a := Adapter{}
	listed := `[{"name":"demo","enabled":true,"version":"0.1.0","source":"antigravity","path":"/root/.gemini/config/plugins/demo","skills":["hello"]}]`
	machine := &scriptedMachine{answers: map[string]string{"plugin list --json": listed}}
	login := adapter.Login{Machine: machine}
	ctx := context.Background()

	extensions, err := a.ListExtensions(ctx, login)
	want := adapter.Extension{Kind: adapter.ExtensionPlugin, ID: "demo", Label: "demo", Version: "0.1.0", Source: "antigravity", Enabled: true}
	if err != nil || len(extensions) != 1 || extensions[0] != want {
		t.Fatalf("ListExtensions() = %+v, %v", extensions, err)
	}

	installing := &scriptedMachine{answers: map[string]string{"plugin list --json": "[]"}}
	installing.answers["plugin install /tmp/plugins/demo"] = "  [ok]    demo\n"
	installed := false
	installLogin := adapter.Login{Machine: &installOnce{scriptedMachine: installing, after: listed, done: &installed}}
	extension, err := a.InstallExtension(ctx, installLogin, adapter.ExtensionPlugin, "/tmp/plugins/demo")
	if err != nil || extension.ID != "demo" {
		t.Fatalf("InstallExtension() = %+v, %v", extension, err)
	}
	if _, err := a.InstallExtension(ctx, login, adapter.ExtensionMCPServer, "github"); !errors.Is(err, ErrOnlyPlugins) {
		t.Fatalf("InstallExtension(mcp) = %v, want ErrOnlyPlugins", err)
	}

	if err := a.SetExtensionEnabled(ctx, login, adapter.ExtensionPlugin, "demo", false); err != nil {
		t.Fatal(err)
	}
	if err := a.RemoveExtension(ctx, login, adapter.ExtensionPlugin, "demo"); err != nil {
		t.Fatal(err)
	}
	if got := machine.commands[len(machine.commands)-2:]; !slices.Equal(got, []string{"plugin disable demo", "plugin uninstall demo"}) {
		t.Fatalf("commands = %q", got)
	}
}

// installOnce lists the plugins after the install once it has run.
type installOnce struct {
	*scriptedMachine
	after string
	done  *bool
}

// Output switches the plugin list once `plugin install` ran.
func (m *installOnce) Output(ctx context.Context, args ...string) ([]byte, error) {
	if strings.Join(args, " ") == "plugin list --json" && *m.done {
		return []byte(m.after), nil
	}
	if len(args) > 1 && args[0] == "plugin" && args[1] == "install" {
		*m.done = true
	}
	return m.scriptedMachine.Output(ctx, args...)
}

// TestInstallScriptPinsVersionedRelease checks that the install script
// fetches the pinned release, verifies its checksum, and honors the host's
// install path.
func TestInstallScriptPinsVersionedRelease(t *testing.T) {
	spec := cliSpec()
	for _, want := range []string{
		releaseBaseURL + "/" + spec.Version + "/${asset}",
		`asset="agy_cli_linux_x64.tar.gz"`, `asset="agy_cli_linux_arm64.tar.gz"`,
		provisioning.MustPin("ANTIGRAVITY_LINUX_X64_SHA512"), provisioning.MustPin("ANTIGRAVITY_LINUX_ARM64_SHA512"),
		"sha512sum -c", "/usr/local/bin/agy", "FUTRX_HOST_CLI_INSTALL_PATH",
		`install -m 0755 "$tmp/antigravity" "$install_path"`,
	} {
		if !strings.Contains(spec.InstallScript, want) {
			t.Errorf("install script lacks %q", want)
		}
	}
	if strings.Contains(spec.InstallScript, "/manifests/") {
		t.Fatal("the install script must not consult the moving latest manifest")
	}
}
