package tests

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// kimiHelpText is the part of `kimi --help` (2.7.3) whose flags the adapter
// uses.
const kimiHelpText = `  -S, --session [id]            Resume a session. With ID: resume that session. Without ID:
                                interactively pick.
  -m, --model <model>           LLM model alias to use for this invocation. Defaults to
                                default_model in config.toml.
  -p, --prompt <prompt>         Run one prompt non-interactively and print the response.
  --output-format <format>      Output format for prompt mode. Defaults to text. (choices: "text",
                                "stream-json")
  --agent-file <path>           Load an agent definition from a Markdown file and select it for the
                                new session. Cannot be combined with --session/--continue. (default:
                                [])
  --plan                        Start in plan mode. (default: false)
`

// kimiNoModelStderr is what `kimi -p hi --output-format stream-json` 2.7.3
// prints on stderr, exiting 1, before anyone signed in; it first prints
// kimiVersionLine on stdout.
const kimiNoModelStderr = "error: failed to run prompt: No model configured. Run `kimi` and use /login to sign in, then retry; or set default_model in config.toml.\n" +
	"See log: /root/.kimi-code/logs/kimi-code.log\n"

// kimiMissingSessionStderr is what `kimi -p hi --output-format stream-json
// --session 0123456789abcdef` 2.7.3 prints on stderr, exiting 1, when the
// session does not exist.
const kimiMissingSessionStderr = "error: failed to run prompt: Session \"0123456789abcdef\" not found.\n" +
	"See log: /root/.kimi-code/logs/kimi-code.log\n"

// kimiNodeWarning is what Node prints on stderr before anything else when
// kimi 2.10.0 opens its SQLite session index.
const kimiNodeWarning = "(node:2350) ExperimentalWarning: SQLite is an experimental feature and might change at any time\n" +
	"(Use `node --trace-warnings ...` to show where the warning was created)\n"

// kimiUnexplainedStderr is what kimi 2.10.0 prints on stderr, exiting 1,
// when a provider refuses the turn: the error itself is only in the
// session's wire record.
const kimiUnexplainedStderr = kimiNodeWarning + "error: failed to run prompt: Prompt turn ended with reason: failed\n" +
	"See log: /root/.kimi-code/logs/kimi-code.log\n"

// kimiLaunch returns Kimi's launch spec for req in scope, checked as the
// bridge checks it.
func kimiLaunch(t *testing.T, req service.RunRequest, scope adapter.Scope) adapter.LaunchSpec {
	t.Helper()
	run := adapter.Run{Request: req}
	spec, err := kimi.Adapter{}.Launch(run, adapter.LaunchContext{Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	if err := spec.Validate(kimi.Adapter{}.Manifest(), run); err != nil {
		t.Fatalf("launch spec = %v", err)
	}
	return spec
}

// Kimi's adapter is complete, and claims what Kimi does: resume with
// instructions fixed at creation, native compaction, a device-code
// subscription login kept in a folder that runs refresh, with saved
// accounts, and a home KIMI_CODE_HOME moves.
func TestKimiAdapterClaimsWhatKimiDoes(t *testing.T) {
	if err := adapter.Validate(kimi.Adapter{}); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	manifest := kimi.Adapter{}.Manifest()
	features := manifest.Features
	if !features.Sessions.Resume || !features.Sessions.BindsInstructions || features.Sessions.Fork || features.Turns.PlanMode ||
		!features.Handoff.NativeCompaction || features.Handoff.ProbeIncoming || !features.Platform.ApplicationTools ||
		features.Platform.Streaming != adapter.StreamBlocks || !manifest.UnlocksOnboarding {
		t.Fatalf("features = %+v", features)
	}
	method := manifest.Auth.Methods[0]
	if len(manifest.Auth.Methods) != 1 || method.Kind != adapter.AuthDeviceCode || !slices.Equal(method.Login.Args, []string{"login"}) ||
		method.Credentials.Directory != "credentials" || !method.Credentials.Refreshed || !method.SavedAccounts ||
		!slices.Equal(method.Credentials.Env, []string{"KIMI_CODE_OAUTH_HOST=https://auth.kimi.ai", "KIMI_CODE_BASE_URL=https://api.kimi.ai/coding/v1", "KIMI_CODE_NO_AUTO_UPDATE=1"}) {
		t.Fatalf("sign-in methods = %+v", manifest.Auth.Methods)
	}
	if manifest.Home.Dir != ".kimi-code" || manifest.Home.EnvVar != "KIMI_CODE_HOME" || manifest.Skills.Invocation != adapter.SkillsSlashCommand {
		t.Fatalf("home %+v, skills %+v", manifest.Home, manifest.Skills)
	}
	// Kimi reads its compaction threshold only from config.toml and cannot
	// turn its compaction off, so it takes no auto rules and follows the
	// defaults; it takes any message size; and its tokens are counted with
	// Moonshot's tokenizer.
	if !reflect.DeepEqual(manifest.Compaction, adapter.Compaction{Rules: compaction.DefaultRules(), Tokenizer: compaction.TokenizerKimi}) {
		t.Fatalf("compaction = %+v", manifest.Compaction)
	}
	for _, flag := range []string{"-p, --prompt", "--output-format", `"stream-json"`, "-m, --model", "-S, --session", "--agent-file"} {
		if !strings.Contains(kimiHelpText, flag) {
			t.Errorf("kimi 2.7.3 has no %s", flag)
		}
	}
}

// Only a new project session gets the project agent; a project run always
// places it, and a host run never does.
func TestKimiLaunchSelectsTheProjectAgent(t *testing.T) {
	rules := service.ProjectInstructions{Platform: "Remote defaults"}
	host := kimiLaunch(t, service.RunRequest{Prompt: "hi", Instructions: rules}, adapter.ScopeHost)
	if slices.Contains(host.Args, "--agent-file") || len(host.Assets) != 0 || host.Program != "" {
		t.Fatalf("host spec = %+v", host)
	}
	fresh := kimiLaunch(t, service.RunRequest{Prompt: "hi", Model: " k2 ", Instructions: rules}, adapter.ScopeProject)
	want := []string{"-p", "hi", "--output-format", "stream-json", "--model", "k2", "--agent-file", "/root/.kimi-code/agents/remote-project.md"}
	if !slices.Equal(fresh.Args, want) || len(fresh.Assets) != 1 || fresh.Assets[0].Path != "/root/.kimi-code/agents/remote-project.md" {
		t.Fatalf("new project session = %+v, want args %q", fresh, want)
	}
	resumed := kimiLaunch(t, service.RunRequest{Prompt: "hi", ResumeID: "s1", Instructions: rules}, adapter.ScopeProject)
	if !slices.Equal(resumed.Args, []string{"-p", "hi", "--output-format", "stream-json", "--session", "s1"}) || len(resumed.Assets) != 1 {
		t.Fatalf("resumed project session = %+v", resumed)
	}
	plain := kimiLaunch(t, service.RunRequest{Prompt: "hi", Model: "bad\x00model"}, adapter.ScopeProject)
	if !slices.Equal(plain.Args, []string{"-p", "hi", "--output-format", "stream-json"}) || len(plain.Assets) != 0 {
		t.Fatalf("project run without instructions = %+v", plain)
	}
}

// A prompt too large for one argument starts kimi through sh and Node, with
// the prompt on stdin and never in the arguments.
func TestKimiLaunchSendsALargePromptOnStdin(t *testing.T) {
	prompt := strings.Repeat("p", 121<<10)
	spec := kimiLaunch(t, service.RunRequest{Prompt: prompt, ResumeID: "s1"}, adapter.ScopeHost)
	if spec.Program != "sh" || len(spec.Args) != 8 || spec.Args[0] != "-c" || spec.Args[2] != "kimi" ||
		!slices.Equal(spec.Args[4:], []string{"--output-format", "stream-json", "--session", "s1"}) {
		t.Fatalf("spec = %q %q", spec.Program, spec.Args[:min(len(spec.Args), 3)])
	}
	if slices.Contains(spec.Args, prompt) {
		t.Fatal("the prompt is in the arguments")
	}
}

// Kimi's diagnostics on stderr map to the failures the platform handles,
// with Kimi's message, even after Node's warnings. The first two are what
// kimi 2.7.3 printed in real runs, and the unexplained failure what 2.10.0
// prints; the others follow its error formats, including 2.10.0's
// "<code>: <message>".
func TestKimiClassifyFailure(t *testing.T) {
	for _, tc := range []struct {
		name    string
		stderr  string
		started bool
		want    error
		message string
	}{
		{"not signed in", kimiNoModelStderr, false, adapter.ErrNotSignedIn, "No model configured."},
		{"missing session", kimiMissingSessionStderr, false, service.ErrSessionNotFound, `Session "0123456789abcdef" not found.`},
		{"missing session after the turn started", kimiMissingSessionStderr, true, kimi.ErrReported, "not found"},
		{"overflow", "error: failed to run prompt: APIContextOverflowError: context window exceeded\n", true, service.ErrContextLimit, "APIContextOverflowError"},
		{"overflow while compacting", "error: failed to run prompt: compaction.failed: APIContextOverflowError: too long\n", false, service.ErrContextLimit, "too long"},
		{"generic overflow", "context window exceeded\n", false, service.ErrContextLimit, "context window exceeded"},
		{"kimi's overflow", "error: Context window overflow\n\nmessage:\nprompt is 300k tokens\n", false, service.ErrContextLimit, "Context window overflow: prompt is 300k tokens"},
		{"login required", "\x1b[38;2;232;84;84merror: Login required\x1b[39m\n\nmessage:\nrun the login flow\n", false, adapter.ErrNotSignedIn, "Login required: run the login flow"},
		{"provider auth", "error: Provider authentication error\n\nmessage:\n401\n", true, adapter.ErrNotSignedIn, "401"},
		{"rate limit", "error: Provider rate limit\n\nmessage:\nslow down\n", true, adapter.ErrRateLimited, "slow down"},
		{"other", "error: Provider API error\n\nmessage:\nstatus 500\n", true, kimi.ErrReported, "Provider API error: status 500"},
		{"not signed in after Node's warning", kimiNodeWarning + kimiNoModelStderr, false, adapter.ErrNotSignedIn, "No model configured."},
		{"missing session after Node's warning", kimiNodeWarning + kimiMissingSessionStderr, false, service.ErrSessionNotFound, "not found"},
		{"unexplained", kimiUnexplainedStderr, true, kimi.ErrReported, "Prompt turn ended with reason: failed"},
		{"coded rate limit", "error: failed to run prompt: provider.rate_limit: slow down\n", true, adapter.ErrRateLimited, "slow down"},
		{"coded overflow", "error: failed to run prompt: context.overflow: too long\n", true, service.ErrContextLimit, "too long"},
		{"coded auth error", "error: failed to run prompt: provider.auth_error: no plan\n", true, kimi.ErrReported, "provider.auth_error: no plan"},
	} {
		err := kimi.Adapter{}.ClassifyFailure(adapter.Failure{ExitCode: 1, Stderr: tc.stderr, Started: tc.started})
		if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), tc.message) || (tc.want == kimi.ErrReported && errors.Is(err, adapter.ErrNotSignedIn)) {
			t.Errorf("%s: ClassifyFailure() = %v, want %v with %q", tc.name, err, tc.want, tc.message)
		}
	}
	for _, stderr := range []string{"", "Segmentation fault\n", kimiNodeWarning} {
		if err := (kimi.Adapter{}).ClassifyFailure(adapter.Failure{ExitCode: 1, Stderr: stderr}); err != nil {
			t.Errorf("ClassifyFailure(%q) = %v, want nil", stderr, err)
		}
	}
}

// kimiRunFailing runs req on the host against a kimi that prints
// kimiVersionLine and stderr, then exits 1.
func kimiRunFailing(t *testing.T, stderr string, req service.RunRequest) ([]service.Event, error) {
	t.Helper()
	return kimiRunScript(t, kimiFailingRun(stderr), req)
}

// kimiFailingRun is the part of a fake kimi's script that prints
// kimiVersionLine and stderr, then exits 1.
func kimiFailingRun(stderr string) string {
	return "echo '" + kimiVersionLine + "'\nprintf '%s' '" + strings.ReplaceAll(stderr, "'", `'\''`) + "' >&2\nexit 1\n"
}

// kimiRunScript runs req on the host against a kimi running script.
func kimiRunScript(t *testing.T, script string, req service.RunRequest) ([]service.Event, error) {
	t.Helper()
	bin := kimiFakeBin(t)
	kimiWriteScript(t, bin, "kimi", script)
	provider := kimiNewProvider(t, module.BuildDependencies{AccountAuthorizer: &kimiRunAccountAuthorizer{allowChecks: 2}})
	req.Cwd, req.Prompt = t.TempDir(), "hi"
	var events []service.Event
	err := provider.Run(context.Background(), req, func(event service.Event) { events = append(events, event) })
	return events, err
}

// A run without a login fails telling the user how to sign in, and the
// resume of a missing session fails so Remote starts a fresh one.
func TestKimiRunFailuresReachTheChat(t *testing.T) {
	events, err := kimiRunFailing(t, kimiNoModelStderr, service.RunRequest{})
	if !errors.Is(err, adapter.ErrNotSignedIn) || !errors.Is(err, service.ErrRunFailed) {
		t.Fatalf("Run(not signed in) = %v", err)
	}
	last := events[len(events)-1]
	if last.Type != service.EventRunFailed || !strings.Contains(last.Message, "Starts `kimi login` on the host") {
		t.Fatalf("last event = %+v", last)
	}
	if _, err := kimiRunFailing(t, kimiMissingSessionStderr, service.RunRequest{ResumeID: "0123456789abcdef"}); !errors.Is(err, service.ErrSessionNotFound) {
		t.Fatalf("Run(missing session) = %v", err)
	}
}

// Without anywhere to run kimi, capabilities fall back and an export is
// refused; an export also needs a current session and no checkpoint.
func TestKimiAdapterRefusesWhatItCannotDo(t *testing.T) {
	ctx := context.Background()
	caps, err := kimi.Adapter{}.Capabilities(ctx, adapter.Login{})
	if !errors.Is(err, kimi.ErrNoMachine) || caps.Source != service.CapabilitySourceFallback || caps.Warning == "" || len(caps.Models) != 1 {
		t.Fatalf("Capabilities(no machine) = %+v, %v", caps, err)
	}
	export := kimi.Adapter{}
	if _, err := export.ExportContext(ctx, service.RunRequest{ResumeID: "s1"}, adapter.Login{}); !errors.Is(err, kimi.ErrNoSourceSession) {
		t.Fatalf("ExportContext(not a fork) = %v", err)
	}
	if _, err := export.ExportContext(ctx, service.RunRequest{Fork: true, ResumeID: "s1", NativeCheckpoint: "c"}, adapter.Login{}); !errors.Is(err, service.ErrCompactionUnavailable) {
		t.Fatalf("ExportContext(checkpoint) = %v", err)
	}
	if _, err := export.ExportContext(ctx, service.RunRequest{Fork: true, ResumeID: "s1"}, adapter.Login{}); !errors.Is(err, kimi.ErrNoMachine) {
		t.Fatalf("ExportContext(no machine) = %v", err)
	}
}
