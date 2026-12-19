package tests

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// antigravityHelpText is the part of `agy --help` (1.5.29) the catalog
// reads.
const antigravityHelpText = `Usage of antigravity:
  --effort                        Reasoning effort for the current CLI session (none|low|medium|high|xhigh|max)
  --mode                          Set the agent execution mode for this session (accept-edits, auto, plan)
  --model                         Model for the current CLI session
`

// antigravityLoginOutput is what `agy login --no-browser` 1.5.29 prints on
// a terminal before it reads the code.
const antigravityLoginOutput = "Open this URL in a browser to sign in with Google:\r\n\r\n" +
	"  https://accounts.google.com/o/oauth2/auth?access_type=offline&client_id=1071006060591-tmhssin2h21lcre235vtolojh4g403ep.apps.googleusercontent.com&code_challenge=MBE8LeUNcYf-qeXQoPysyxmc1ipWQuacLAr02NoajPw&code_challenge_method=S256&prompt=consent&redirect_uri=https%3A%2F%2Fantigravity.google%2Foauth-callback&response_type=code&scope=openid&state=Lt-e_CFYDDfvyEp7w7bvsQ\r\n\r\n" +
	"Paste the authorization code (or full callback URL) and press Enter:"

// antigravityScriptedMachine is a Machine whose CLI answers each command
// from a script, and records the commands it ran.
type antigravityScriptedMachine struct {
	answers  map[string]string
	failures map[string]error
	workDir  string
	commands []string
}

// antigravityInstallOnce lists the plugins after the install once it has
// run.
type antigravityInstallOnce struct {
	*antigravityScriptedMachine
	after string
	done  *bool
}

// Home returns agy's home.
func (m *antigravityScriptedMachine) Home() string { return "/root/.gemini" }

// WorkDir returns the working folder.
func (m *antigravityScriptedMachine) WorkDir() string { return m.workDir }

// Output answers from the script.
func (m *antigravityScriptedMachine) Output(_ context.Context, args ...string) ([]byte, error) {
	command := strings.Join(args, " ")
	m.commands = append(m.commands, command)
	if err := m.failures[command]; err != nil {
		return nil, err
	}
	return []byte(m.answers[command]), nil
}

// CombinedOutput answers from the script.
func (m *antigravityScriptedMachine) CombinedOutput(ctx context.Context, args ...string) ([]byte, error) {
	return m.Output(ctx, args...)
}

// Converse is not used.
func (m *antigravityScriptedMachine) Converse(context.Context, adapter.Protocol, ...string) error {
	return errors.New("not scripted")
}

// ReadFile is not used.
func (m *antigravityScriptedMachine) ReadFile(context.Context, string, int64) ([]byte, error) {
	return nil, errors.New("not scripted")
}

// Glob is not used.
func (m *antigravityScriptedMachine) Glob(context.Context, string) ([]string, error) {
	return nil, errors.New("not scripted")
}

// Remove is not used.
func (m *antigravityScriptedMachine) Remove(context.Context, string) error {
	return errors.New("not scripted")
}

// PrivateDir is not used.
func (m *antigravityScriptedMachine) PrivateDir(context.Context) (string, func(), error) {
	return "", nil, errors.New("not scripted")
}

// WriteFile is not used.
func (m *antigravityScriptedMachine) WriteFile(context.Context, string, []byte) error {
	return errors.New("not scripted")
}

// Link is not used.
func (m *antigravityScriptedMachine) Link(context.Context, string, string) error {
	return errors.New("not scripted")
}

// Fetch is not used.
func (m *antigravityScriptedMachine) Fetch(context.Context, string, map[string]string) ([]byte, error) {
	return nil, errors.New("not scripted")
}

// Output switches the plugin list once `plugin install` ran.
func (m *antigravityInstallOnce) Output(ctx context.Context, args ...string) ([]byte, error) {
	if strings.Join(args, " ") == "plugin list --json" && *m.done {
		return []byte(m.after), nil
	}
	if len(args) > 1 && args[0] == "plugin" && args[1] == "install" {
		*m.done = true
	}
	return m.antigravityScriptedMachine.Output(ctx, args...)
}

// antigravityCatalog returns the catalog agy reports for models and help.
func antigravityCatalog(t *testing.T, models, help string) service.Capabilities {
	t.Helper()
	machine := &antigravityScriptedMachine{answers: map[string]string{"models": models, "--help": help}}
	caps, err := antigravity.Adapter{}.Capabilities(context.Background(), adapter.Login{Machine: machine})
	if err != nil {
		t.Fatalf("Capabilities() = %v", err)
	}
	return caps
}

// TestAntigravityManifestIsValidAndRegistrable checks that the manifest
// passes the adapter's rules, the interfaces it claims are there, and the
// bridge builds a factory from it.
func TestAntigravityManifestIsValidAndRegistrable(t *testing.T) {
	if err := adapter.Validate(antigravity.Adapter{}); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if _, err := antigravity.NewFactory(service.HostEnvironment{}); err != nil {
		t.Fatalf("NewFactory() = %v", err)
	}
}

// TestAntigravitySignsInFromTheBrowser checks the sign-in method: agy's
// no-browser login, whose link pattern finds the whole Google link in what
// agy 1.5.29 prints on a terminal, the login file it keeps when told to use
// one, and saved accounts, each run with a HOME of its own since agy has no
// variable that moves its home.
func TestAntigravitySignsInFromTheBrowser(t *testing.T) {
	methods := antigravity.Adapter{}.Manifest().Auth.Methods
	if len(methods) != 1 {
		t.Fatalf("methods = %+v", methods)
	}
	method := methods[0]
	if method.Kind != adapter.AuthPastedCode || !slices.Equal(method.Login.Args, []string{"login", "--no-browser"}) ||
		!slices.Equal(method.Credentials.Files, []string{antigravityUnifiedFile, antigravityAccountsFile, antigravitySessionFile}) ||
		!slices.Equal(method.Credentials.Env, []string{"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1", "AGY_CLI_DISABLE_AUTO_UPDATE=true"}) ||
		!method.SavedAccounts || method.Credentials.Refreshed {
		t.Fatalf("method = %+v", method)
	}
	if home := (antigravity.Adapter{}).Manifest().Home; home.Dir != ".gemini" || !home.ViaHOME || home.EnvVar != "" || !slices.Contains(home.Shared, "config") {
		t.Fatalf("home = %+v", home)
	}
	link := regexp.MustCompile(method.Login.URLPattern).FindString(antigravityLoginOutput)
	if !strings.HasPrefix(link, "https://accounts.google.com/o/oauth2/auth?") || !strings.HasSuffix(link, "state=Lt-e_CFYDDfvyEp7w7bvsQ") {
		t.Fatalf("link = %q", link)
	}
}

// TestAntigravityLaunchArguments checks agy's arguments: stream-json both
// ways with no prompt in argv, permission handling per mode, the model,
// effort, conversation, and options, and the project rule file.
func TestAntigravityLaunchArguments(t *testing.T) {
	a := antigravity.Adapter{}
	base, err := a.Launch(adapter.Run{Request: service.RunRequest{Prompt: "do the thing"}}, adapter.LaunchContext{Scope: adapter.ScopeHost})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--input-format", "stream-json", "--output-format", "stream-json", "--print-timeout", "240m", "--dangerously-skip-permissions"}
	if !slices.Equal(base.Args, want) || len(base.Assets) != 0 {
		t.Fatalf("base spec = %+v, want args %q and no assets", base, want)
	}

	options, err := a.Manifest().Options.Resolve(adapter.OptionValues{
		"antigravity.sandbox":  json.RawMessage(`true`),
		"antigravity.agent":    json.RawMessage(`"reviewer"`),
		"antigravity.add_dirs": json.RawMessage(`["/workspace/docs"," "]`),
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

// TestAntigravityEffortFlag checks that agy's own efforts pass through, the
// older shared "minimal" becomes low, and anything else adds no flag.
func TestAntigravityEffortFlag(t *testing.T) {
	for effort, want := range map[service.ReasoningEffort]string{
		"": "", "none": "none", "minimal": "low", "low": "low", "medium": "medium",
		"high": "high", "xhigh": "xhigh", "max": "max", "bad;arg": "",
	} {
		spec, err := antigravity.Adapter{}.Launch(adapter.Run{Request: service.RunRequest{
			Preferences: service.RunPreferences{ReasoningEffort: effort},
		}}, adapter.LaunchContext{Scope: adapter.ScopeHost})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if index := slices.Index(spec.Args, "--effort"); index >= 0 {
			got = spec.Args[index+1]
		}
		if got != want {
			t.Errorf("effort %q gave --effort %q, want %q", effort, got, want)
		}
	}
}

// TestAntigravityClassifyFailure checks agy 1.5.29's real sign-in message
// and a full context window on stderr.
func TestAntigravityClassifyFailure(t *testing.T) {
	a := antigravity.Adapter{}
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

// TestAntigravityCapabilities checks the live catalog from `agy models` and
// the help on stderr, the help-only fallback when agy is not signed in, and
// the fallback when agy is missing.
func TestAntigravityCapabilities(t *testing.T) {
	a := antigravity.Adapter{}
	caps := antigravityCatalog(t, "Available models:\nGemini 3.5 Flash (High)\nGemini 3.1 Pro (High)\n", antigravityHelpText)
	if caps.Source != service.CapabilitySourceLive || len(caps.Models) != 3 {
		t.Fatalf("Capabilities() = %+v", caps)
	}
	var efforts []string
	for _, option := range caps.Models[1].ReasoningEfforts {
		efforts = append(efforts, option.Value)
	}
	if !slices.Equal(efforts[1:], []string{"none", "low", "medium", "high", "xhigh", "max"}) ||
		!slices.ContainsFunc(caps.Modes, func(mode service.CapabilityOption) bool { return mode.Value == string(service.RunModePlan) }) {
		t.Fatalf("efforts %q, modes %+v", efforts, caps.Modes)
	}

	signedOut := &antigravityScriptedMachine{
		answers:  map[string]string{"--help": antigravityHelpText},
		failures: map[string]error{"models": errors.New("Please sign in to view available models")},
		workDir:  service.ProjectWorkspacePath,
	}
	caps, err := a.Capabilities(context.Background(), adapter.Login{Machine: signedOut})
	if err == nil || caps.Source != service.CapabilitySourceFallback || !strings.Contains(caps.UnavailableReason, "harness settings") {
		t.Fatalf("Capabilities(signed out) = %+v, %v", caps, err)
	}

	missing := &antigravityScriptedMachine{failures: map[string]error{"models": errors.New("not found"), "--help": errors.New("not found")}}
	if caps, err := a.Capabilities(context.Background(), adapter.Login{Machine: missing}); err == nil || caps.Source != service.CapabilitySourceFallback || len(caps.Models) == 0 {
		t.Fatalf("Capabilities(missing) = %+v, %v", caps, err)
	}
	if _, err := a.Capabilities(context.Background(), adapter.Login{}); err == nil {
		t.Fatal("Capabilities() without a machine must fail")
	}
}

// TestAntigravityParsesItsModelListAndHelp checks the catalog read from a
// plain model list and older help text: every model after Auto, the efforts
// the help lists, and the plan mode.
func TestAntigravityParsesItsModelListAndHelp(t *testing.T) {
	models := "Available models:\nGemini 3.5 Flash (High)\nGemini 3.5 Flash (Medium)\nGemini 3.1 Pro (High)\nClaude Opus 4.6 (Thinking)\n"
	help := "\n  --effort Reasoning effort (low|medium|high)\n  --mode Agent mode (accept-edits, plan)\n"
	caps := antigravityCatalog(t, models, help)
	if len(caps.Models) != 5 || caps.Models[1].ID != "Gemini 3.5 Flash (High)" || caps.Models[4].ID != "Claude Opus 4.6 (Thinking)" {
		t.Fatalf("models = %+v", caps.Models)
	}
	if got := caps.Models[1].ReasoningEfforts; len(got) != 4 || got[3].Value != "high" {
		t.Fatalf("reasoning efforts = %+v", got)
	}
	if len(caps.Modes) != 2 || caps.Modes[0].Value != string(service.RunModeDefault) || caps.Modes[1].Value != string(service.RunModePlan) {
		t.Fatalf("modes = %+v", caps.Modes)
	}
}

// antigravityModelsOutput is what `agy models` 1.5.29 prints on stdout when
// signed in: one model per line, the ID --model takes, a tab, and its label.
// "Fetching available models..." goes to stderr.
const antigravityModelsOutput = "gemini-4-hydrogen-high\tGemini 4 Hydrogen (High)\n" +
	"gemini-4-hydrogen-xhigh\tGemini 4 Hydrogen (XHigh)\n" +
	"gemini-4-hydrogen-medium\tGemini 4 Hydrogen (Medium)\n" +
	"gemini-4-hydrogen-low\tGemini 4 Hydrogen (Low)\n"

// TestAntigravityReadsSignedInModelList checks agy 1.5.29's real model list:
// every model, after Auto, with the ID --model takes and its label.
func TestAntigravityReadsSignedInModelList(t *testing.T) {
	caps := antigravityCatalog(t, antigravityModelsOutput, antigravityHelpText)
	want := [][2]string{
		{"gemini-4-hydrogen-high", "Gemini 4 Hydrogen (High)"}, {"gemini-4-hydrogen-xhigh", "Gemini 4 Hydrogen (XHigh)"},
		{"gemini-4-hydrogen-medium", "Gemini 4 Hydrogen (Medium)"}, {"gemini-4-hydrogen-low", "Gemini 4 Hydrogen (Low)"},
	}
	if caps.Source != service.CapabilitySourceLive || caps.UnavailableReason != "" || len(caps.Models) != len(want)+1 || caps.Models[0].ID != "" {
		t.Fatalf("Capabilities() = %+v", caps)
	}
	for i, model := range want {
		if got := caps.Models[i+1]; got.ID != model[0] || got.Label != model[1] || len(got.ReasoningEfforts) == 0 {
			t.Errorf("model %d = %+v, want %s (%s)", i+1, got, model[0], model[1])
		}
	}
}

// TestAntigravityModelWindowFollowsStructuredDiscovery checks that a JSON
// model list keeps each model's context window.
func TestAntigravityModelWindowFollowsStructuredDiscovery(t *testing.T) {
	caps := antigravityCatalog(t, `{"models":[{"id":"small","inputTokenLimit":32768},{"id":"large","contextWindow":128000}]}`, "")
	if len(caps.Models) != 3 || caps.Models[0].ContextWindowTokens != 32768 || caps.Models[2].ContextWindowTokens != 128000 {
		t.Fatalf("models: %+v", caps.Models)
	}
}

// TestAntigravityPlugins checks listing, installing, turning off, and
// removing plugins against agy 1.5.29's real `plugin list --json` output.
func TestAntigravityPlugins(t *testing.T) {
	a := antigravity.Adapter{}
	listed := `[{"name":"demo","enabled":true,"version":"0.1.0","source":"antigravity","path":"/root/.gemini/config/plugins/demo","skills":["hello"]}]`
	machine := &antigravityScriptedMachine{answers: map[string]string{"plugin list --json": listed}}
	login := adapter.Login{Machine: machine}
	ctx := context.Background()

	extensions, err := a.ListExtensions(ctx, login)
	want := adapter.Extension{Kind: adapter.ExtensionPlugin, ID: "demo", Label: "demo", Version: "0.1.0", Source: "antigravity", Enabled: true}
	if err != nil || len(extensions) != 1 || extensions[0] != want {
		t.Fatalf("ListExtensions() = %+v, %v", extensions, err)
	}

	installing := &antigravityScriptedMachine{answers: map[string]string{"plugin list --json": "[]"}}
	installing.answers["plugin install /tmp/plugins/demo"] = "  [ok]    demo\n"
	installed := false
	installLogin := adapter.Login{Machine: &antigravityInstallOnce{antigravityScriptedMachine: installing, after: listed, done: &installed}}
	extension, err := a.InstallExtension(ctx, installLogin, adapter.ExtensionPlugin, "/tmp/plugins/demo")
	if err != nil || extension.ID != "demo" {
		t.Fatalf("InstallExtension() = %+v, %v", extension, err)
	}
	if _, err := a.InstallExtension(ctx, login, adapter.ExtensionMCPServer, "github"); !errors.Is(err, antigravity.ErrOnlyPlugins) {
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
	if _, err := a.ListExtensions(ctx, adapter.Login{}); err == nil {
		t.Fatal("ListExtensions() without a machine must fail")
	}
}

// TestAntigravityInstallScriptPinsVersionedRelease checks that the install
// script fetches the pinned release, verifies its checksum, and honors the
// host's install path.
func TestAntigravityInstallScriptPinsVersionedRelease(t *testing.T) {
	spec := antigravity.Adapter{}.Manifest().Install
	if spec.Version != provisioning.MustCLIVersion("ANTIGRAVITY_CLI_VERSION") || spec.Binary != "agy" {
		t.Fatalf("install spec = %+v", spec)
	}
	for _, want := range []string{
		"https://github.com/google-antigravity/antigravity-cli/releases/download/" + spec.Version + "/${asset}",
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
