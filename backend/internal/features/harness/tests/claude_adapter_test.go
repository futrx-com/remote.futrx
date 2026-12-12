package tests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// What Claude Code 2.1.331, the pinned CLI, printed with an empty home, its
// lines trimmed to the fields Remote reads: a run without a login, a resume
// of a missing session, and a fork at a message its session lacks, each
// exiting 1; `claude auth status --json` signed out; a plan-usage read
// signed out; and the /model and /effort answers.
const (
	claudeRealNotSignedIn = `{"type":"assistant","message":{"id":"1ec7dbf5-1397-478d-b547-f59ee3559408","model":"<synthetic>","role":"assistant","stop_reason":"stop_sequence","content":[{"type":"text","text":"Not logged in · Please run /login"}]},"parent_tool_use_id":null,"session_id":"5cd88dc7-eb07-470e-a998-ac71fd43c7aa","uuid":"6669f594-9eb5-4e64-9758-0bba2c04af3c","error":"authentication_failed","is_api_error_message":true}
{"type":"result","subtype":"success","is_error":true,"num_turns":1,"session_id":"5cd88dc7-eb07-470e-a998-ac71fd43c7aa","total_cost_usd":0,"usage":{"input_tokens":0,"output_tokens":0,"cache_creation_input_tokens":0,"cache_read_input_tokens":0},"terminal_reason":"api_error","result":"Not logged in · Please run /login","uuid":"e7559423-1cf9-4dff-af56-84c28bec6cd6"}
`
	claudeRealMissingSession = `{"type":"result","subtype":"error_during_execution","is_error":true,"num_turns":0,"session_id":"11111111-1111-4111-8111-111111111111","total_cost_usd":0,"usage":{"input_tokens":0,"output_tokens":0,"cache_creation_input_tokens":0,"cache_read_input_tokens":0},"errors":["No conversation found with session ID: 11111111-1111-4111-8111-111111111111"],"uuid":"a2261b82-894e-4cec-957a-54cfd51ed0b6"}
`
	claudeRealMissingSessionStderr = "No conversation found with session ID: 11111111-1111-4111-8111-111111111111\n"
	claudeRealMissingCheckpoint    = `{"type":"result","subtype":"error_during_execution","is_error":true,"num_turns":0,"session_id":"124f32c5-3074-4aa4-8418-e6d14f236b9b","errors":["No message found with message.uuid of: 22222222-2222-4222-8222-222222222222"],"uuid":"2d145c80-41ab-40b9-82c5-3f716a7c479f"}
`
	claudeRealMissingCheckpointStderr = "No message found with message.uuid of: 22222222-2222-4222-8222-222222222222\n"
	claudeRealSignedOutStatus         = `{
  "loggedIn": false,
  "authMethod": "none",
  "apiProvider": "firstParty",
  "analyticsDisabled": true,
  "loginExpiresAt": null,
  "consoleProfileSignInOffered": true
}
`
	claudeRealSignedOutUsage = `{"type":"control_response","response":{"subtype":"success","request_id":"remote-plan-usage","response":{"session":{"total_cost_usd":0,"total_api_duration_ms":0,"total_duration_ms":251,"total_lines_added":0,"total_lines_removed":0,"model_usage":{}},"subscription_type":null,"rate_limits_available":false,"rate_limits":null,"behaviors":null}}}`
	claudeRealModel          = `{"is_error":false,"num_turns":0,"session_id":"0136ebac-2d1d-4a8f-9fdc-2310c535adbb","subtype":"success","result":"Current model: ` + "`Sonnet 5.5`" + `\nUsage: /model <name>. Available: sonnet, opus, haiku, fable, best, sonnet[1m], opus[1m], fable[1m], opusplan, default, or a full model ID.","local_command":"model","type":"result"}`
	claudeRealEffort         = `{"is_error":false,"num_turns":0,"session_id":"9c916ecb-9f9f-49fb-8922-a1e8c9dc9d4a","subtype":"success","result":"Usage: /effort <low|medium|high|xhigh|max|auto|ultracode [on|off]>","local_command":"effort","type":"result"}`
	// claudeRealCompactFailed is how 2.1.331 reports a /compact that could
	// not compact: a status line, and the reason as a successful result.
	claudeRealCompactFailed = `{"type":"system","subtype":"status","status":"compacting","session_id":"$fork"}
{"type":"system","subtype":"status","status":null,"compact_result":"failed","compact_error":"Not enough messages to compact.","session_id":"$fork"}
{"type":"result","subtype":"success","is_error":false,"result":"Not enough messages to compact.","session_id":"$fork"}
`
)

// claudeReplayCLI installs a fake claude that prints stdout, then stderr to
// standard error, and exits with code.
func claudeReplayCLI(t *testing.T, stdout, stderr string, code int) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stdout"), []byte(stdout), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stderr"), []byte(stderr), 0o600); err != nil {
		t.Fatal(err)
	}
	claudeInstallFakeClaude(t, "cat '"+dir+"/stdout'; cat '"+dir+"/stderr' >&2; exit "+strconv.Itoa(code)+"\n")
}

// A run of the real CLI's failures reports each as the platform's own
// error: a missing login tells the user how to sign in, and a missing
// resumed session or fork checkpoint may be recovered from.
func TestClaudeRunsClassifyTheRealCLIsFailures(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	for _, tc := range []struct {
		name, stdout, stderr string
		req                  service.RunRequest
		want                 error
		message              string
	}{
		{"not signed in", claudeRealNotSignedIn, "", service.RunRequest{}, adapter.ErrNotSignedIn, "claude is not signed in: Starts `claude auth login --claudeai` on the host."},
		{"missing session", claudeRealMissingSession, claudeRealMissingSessionStderr, service.RunRequest{ResumeID: "11111111-1111-4111-8111-111111111111"}, service.ErrSessionNotFound, "No conversation found with session ID: 11111111-1111-4111-8111-111111111111"},
		{"missing checkpoint", claudeRealMissingCheckpoint, claudeRealMissingCheckpointStderr, service.RunRequest{
			ResumeID: "11111111-1111-4111-8111-111111111111", Fork: true, NativeCheckpoint: "22222222-2222-4222-8222-222222222222",
		}, service.ErrNativeCheckpointUnavailable, "No message found with message.uuid of: 22222222-2222-4222-8222-222222222222"},
		{"usage limit", `{"type":"result","is_error":true,"result":"You've hit your limit · resets 3pm (UTC)"}` + "\n", "", service.RunRequest{}, adapter.ErrRateLimited, "You've hit your limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claudeReplayCLI(t, tc.stdout, tc.stderr, 1)
			provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
			req := tc.req
			req.Cwd, req.Prompt, req.ConversationID = t.TempDir(), "hello", "chat"
			var failure service.Event
			err := provider.Run(context.Background(), req, func(event service.Event) {
				if event.Type == service.EventRunFailed {
					failure = event
				}
			})
			if !errors.Is(err, tc.want) || !errors.Is(err, service.ErrRunFailed) {
				t.Fatalf("Run() = %v, want %v", err, tc.want)
			}
			if !strings.HasPrefix(failure.Message, tc.message) || !failure.IsError {
				t.Fatalf("failure = %+v, want the message %q", failure, tc.message)
			}
		})
	}
}

// Claude classifies a missing session or checkpoint only before a turn
// started, and only for the ones the run named.
func TestClaudeClassifyFailureNeedsTheRunsOwnSessionBeforeItStarted(t *testing.T) {
	a := claude.Adapter{}
	run := adapter.Run{Request: service.RunRequest{ResumeID: "s1", Fork: true, NativeCheckpoint: "m1"}}
	for _, tc := range []struct {
		name    string
		failure adapter.Failure
		want    error
	}{
		{"missing checkpoint", adapter.Failure{Run: run, Stderr: "No message found with message.uuid of: m1"}, service.ErrNativeCheckpointUnavailable},
		{"old CLI", adapter.Failure{Run: run, Stderr: "error: unknown option '--resume-session-at=m1'"}, service.ErrNativeCheckpointUnavailable},
		{"missing session", adapter.Failure{Run: run, Event: &adapter.Event{Kind: adapter.EventFailed, Message: "No conversation found with session ID: s1"}}, service.ErrSessionNotFound},
		{"another session", adapter.Failure{Run: run, Stderr: "No conversation found with session ID: s2"}, nil},
		{"after the turn started", adapter.Failure{Run: run, Stderr: "No conversation found with session ID: s1", Started: true}, nil},
		{"typed by the protocol", adapter.Failure{Run: run, Event: &adapter.Event{Kind: adapter.EventFailed, Err: adapter.ErrNotSignedIn, Message: "Not logged in"}}, nil},
		{"full context", adapter.Failure{Run: run, Stderr: "Prompt is too long"}, service.ErrContextLimit},
		{"rate limit", adapter.Failure{Run: run, Stderr: "API Error: 429 rate limited"}, adapter.ErrRateLimited},
		{"other", adapter.Failure{Run: run, Stderr: "Authentication failed"}, nil},
	} {
		got := a.ClassifyFailure(tc.failure)
		if (tc.want == nil && got != nil) || (tc.want != nil && !errors.Is(got, tc.want)) {
			t.Errorf("%s: ClassifyFailure() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Claude Code can turn its own compaction off and take a threshold of 1-100
// percent, so a run passes its auto rules as Claude Code's variables: none
// for its defaults, DISABLE_AUTO_COMPACT when it is off, and the threshold
// when one is set. Turning it off keeps a manual /compact working, which a
// handoff export runs.
func TestClaudeLaunchPassesTheAutoCompactionRules(t *testing.T) {
	manifest := claude.Adapter{}.Manifest()
	if manifest.Compaction.Auto != (compaction.AutoSupport{Disable: true, Threshold: true, MinPercent: 1, MaxPercent: 100}) ||
		!reflect.DeepEqual(manifest.Compaction.Rules, compaction.DefaultRules()) || manifest.Compaction.MaxMessageBytes != 0 ||
		manifest.Compaction.Tokenizer != "" {
		t.Fatalf("compaction = %+v", manifest.Compaction)
	}
	custom := compaction.DefaultRules()
	custom.Auto = compaction.AutoRules{Enabled: false, ThresholdPercent: 70}
	manifest.Compaction.Rules = custom
	if err := manifest.Validate(); err != nil {
		t.Fatalf("Claude cannot follow %+v: %v", custom.Auto, err)
	}
	for _, c := range []struct {
		rules compaction.Rules
		env   []string
	}{
		{compaction.Rules{}, []string{"IS_SANDBOX=1"}},
		{compaction.DefaultRules(), []string{"IS_SANDBOX=1"}},
		{custom, []string{"IS_SANDBOX=1", "DISABLE_AUTO_COMPACT=1", "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE=70"}},
	} {
		run := adapter.Run{Request: service.RunRequest{Prompt: "hi"}, Compaction: c.rules}
		spec, err := claude.Adapter{}.Launch(run, adapter.LaunchContext{Scope: adapter.ScopeHost})
		if err != nil {
			t.Fatal(err)
		}
		if err := spec.Validate(claude.Adapter{}.Manifest(), run); err != nil || !slices.Equal(spec.Env, c.env) {
			t.Errorf("rules %+v: env %q, %v; want %q", c.rules.Auto, spec.Env, err, c.env)
		}
	}
}

// Claude's launch runs as root without permission prompts, passes project
// instructions too large for one argument in a private file, and refuses a
// checkpoint without a fork of a source session.
func TestClaudeLaunchSpec(t *testing.T) {
	a := claude.Adapter{}
	at := adapter.LaunchContext{Scope: adapter.ScopeHost, TempDir: "/tmp/remote-run-1", Home: "/root/.claude"}
	large := service.ProjectInstructions{Platform: "platform", Workspace: strings.Repeat("rule\n", 30000)}
	run := adapter.Run{Request: service.RunRequest{ProjectID: "p", Instructions: large}}
	spec, err := a.Launch(run, at)
	if err != nil {
		t.Fatal(err)
	}
	if err := spec.Validate(a.Manifest(), run); err != nil {
		t.Fatalf("spec.Validate() = %v", err)
	}
	if !slices.Equal(spec.Env, []string{"IS_SANDBOX=1"}) || len(spec.TempFiles) != 1 || string(spec.TempFiles[0].Content) != large.Text() ||
		!slices.Contains(spec.Args, "/tmp/remote-run-1/instructions.md") || slices.Contains(spec.Args, "--append-system-prompt") {
		t.Fatalf("spec = %+v", spec)
	}
	for _, req := range []service.RunRequest{
		{NativeCheckpoint: "m1"},
		{NativeCheckpoint: "m1", ResumeID: "s1"},
		{NativeCheckpoint: "m1", Fork: true},
	} {
		if _, err := a.Launch(adapter.Run{Request: req}, at); !errors.Is(err, claude.ErrCheckpointNeedsFork) {
			t.Errorf("Launch(%+v) = %v, want ErrCheckpointNeedsFork", req, err)
		}
	}
}

// The catalog the real CLI reports: its default model, every selection,
// Fast mode on Opus, and the efforts /effort lists, Ultracode included.
func TestClaudeCapabilitiesFromTheRealCLI(t *testing.T) {
	answers := map[string]string{"model.json": claudeRealModel, "effort.json": claudeRealEffort}
	for _, id := range []string{"sonnet", "opus", "haiku", "fable", "best", "opusplan"} {
		label := map[string]string{"sonnet": "Sonnet 5.5", "opus": "Opus 5.5", "haiku": "Haiku 5.5", "fable": "Fable 5.2", "best": "Opus 5.5", "opusplan": "Opus 5.5"}[id]
		answers["model-"+id+".json"] = claudeCommandResult(t, "Current model: `"+label+"`")
		answers["model-"+id+"[1m].json"] = claudeCommandResult(t, "Current model: `"+label+"`")
	}
	caps, err := claudeCapabilities(t, answers)
	if err != nil || caps.Source != service.CapabilitySourceLive || caps.Warning != "" {
		t.Fatalf("Capabilities() = %+v, %v", caps, err)
	}
	if caps.Models[0].Label != "Auto · Sonnet 5.5" || len(caps.Models) != 10 || caps.Models[9].Label != "Opus 5.5 (Plan) · Sonnet 5.5 (Default)" {
		t.Fatalf("models = %+v", caps.Models)
	}
	claudeAssertEffortValues(t, caps.Models[2], []string{"", "low", "medium", "high", "xhigh", "max", "ultracode"})
	if len(caps.Models[2].ServiceTiers) != 2 || len(caps.Models[1].ServiceTiers) != 0 {
		t.Fatalf("Fast mode: opus %+v, sonnet %+v", caps.Models[2].ServiceTiers, caps.Models[1].ServiceTiers)
	}
}

// Without anywhere to run claude, every call that needs it says so, and
// capabilities fall back to the built-in catalog.
func TestClaudeAdapterNeedsAMachine(t *testing.T) {
	a, ctx := claude.Adapter{}, context.Background()
	if caps, err := a.Capabilities(ctx, adapter.Login{}); !errors.Is(err, claude.ErrNoMachine) || caps.Source != service.CapabilitySourceFallback || caps.Warning == "" {
		t.Fatalf("Capabilities() = %+v, %v", caps, err)
	}
	if _, err := a.ReadQuota(ctx, adapter.Login{}); !errors.Is(err, claude.ErrNoMachine) {
		t.Fatalf("ReadQuota() = %v", err)
	}
	if err := a.CheckLogin(ctx, adapter.Login{}); !errors.Is(err, claude.ErrNoMachine) {
		t.Fatalf("CheckLogin() = %v", err)
	}
	if _, err := a.DescribeAccount(ctx, adapter.Login{}); !errors.Is(err, claude.ErrNoMachine) {
		t.Fatalf("DescribeAccount() = %v", err)
	}
	if _, err := a.ExportContext(ctx, service.RunRequest{ResumeID: "s1", Fork: true}, adapter.Login{}); !errors.Is(err, claude.ErrNoMachine) {
		t.Fatalf("ExportContext() = %v", err)
	}
	if _, err := a.ExportContext(ctx, service.RunRequest{ResumeID: "s1"}, adapter.Login{}); !errors.Is(err, claude.ErrNoSourceSession) {
		t.Fatalf("ExportContext(no fork) = %v", err)
	}
	if patterns := a.SessionFiles("s1"); !slices.Equal(patterns, []string{"projects/*/s1.jsonl"}) {
		t.Fatalf("SessionFiles() = %v", patterns)
	}
}

// claudeHostMachine returns a Machine on the host whose CLI home is a new
// folder, with the environment of the test.
func claudeHostMachine(t *testing.T) (*runner.Machine, string) {
	t.Helper()
	home := t.TempDir()
	env := append(os.Environ(), "CLAUDE_CONFIG_DIR="+home)
	return runner.NewMachine(harnessruntime.Target{Dir: home, Env: env}, "claude", home, home), home
}

// The login check reads the tokens claude keeps, in .credentials.json or
// the older credentials.json, and accepts only tokens it can still use.
func TestClaudeCheckLoginReadsTheTokens(t *testing.T) {
	machine, home := claudeHostMachine(t)
	login := adapter.Login{Method: "subscription", Machine: machine}
	if err := (claude.Adapter{}).CheckLogin(context.Background(), login); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("CheckLogin(no files) = %v", err)
	}
	expired := `{"claudeAiOauth":{"accessToken":"a","expiresAt":1}}`
	if err := os.WriteFile(filepath.Join(home, ".credentials.json"), []byte(expired), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (claude.Adapter{}).CheckLogin(context.Background(), login); !errors.Is(err, adapter.ErrNotSignedIn) || !errors.Is(err, claude.ErrLoginExpired) {
		t.Fatalf("CheckLogin(expired) = %v", err)
	}
	if err := os.WriteFile(filepath.Join(home, "credentials.json"), []byte(`{"claudeAiOauth":{"refreshToken":"r"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (claude.Adapter{}).CheckLogin(context.Background(), login); err != nil {
		t.Fatalf("CheckLogin(older file) = %v", err)
	}
}

// Validating a login asks `claude auth status` in its home: the real CLI's
// signed-out answer is refused, an answer that is not JSON reports why the
// CLI failed, and tokens that cannot be used are refused before asking.
func TestClaudeDescribeAccountAsksTheCLI(t *testing.T) {
	machine, home := claudeHostMachine(t)
	login := adapter.Login{Method: "subscription", Machine: machine}
	ctx := context.Background()
	if _, err := (claude.Adapter{}).DescribeAccount(ctx, login); !errors.Is(err, claude.ErrNotSubscriptionLogin) {
		t.Fatalf("DescribeAccount(no login) = %v", err)
	}
	claudeWriteHostFiles(t, home, `{"claudeAiOauth":{"refreshToken":"r"}}`, `{"oauthAccount":{"emailAddress":"ana@example.test"}}`)
	claudeReplayCLI(t, claudeRealSignedOutStatus, "", 1)
	if _, err := (claude.Adapter{}).DescribeAccount(ctx, login); !errors.Is(err, claude.ErrNotRecognized) {
		t.Fatalf("DescribeAccount(signed out) = %v", err)
	}
	claudeReplayCLI(t, "not json", "unexpected failure", 2)
	if _, err := (claude.Adapter{}).DescribeAccount(ctx, login); err == nil || !strings.Contains(err.Error(), "validate Claude account") || !strings.Contains(err.Error(), "unexpected failure") {
		t.Fatalf("DescribeAccount(broken CLI) = %v", err)
	}
	claudeReplayCLI(t, `{"loggedIn":true,"authMethod":"claude.ai","subscriptionType":"team"}`, "", 0)
	profile, err := (claude.Adapter{}).DescribeAccount(ctx, login)
	if err != nil || profile.Email != "ana@example.test" || profile.Plan != "team" {
		t.Fatalf("DescribeAccount() = %+v, %v", profile, err)
	}
	claudeWriteHostFiles(t, home, `{"claudeAiOauth":"broken"}`, `{}`)
	if _, err := (claude.Adapter{}).DescribeAccount(ctx, login); !errors.Is(err, claude.ErrNotSubscriptionLogin) {
		t.Fatalf("DescribeAccount(broken tokens) = %v", err)
	}
}

// A plan-usage read of the real CLI signed out reports no windows; a CLI
// that quits without answering reports why, and one that never answers
// stops at the deadline.
func TestClaudeReadQuotaFromTheRealCLI(t *testing.T) {
	machine, _ := claudeHostMachine(t)
	login := adapter.Login{Method: "subscription", Machine: machine}
	claudeInstallFakeClaude(t, `IFS= read -r request; printf '%s\n' '`+claudeRealSignedOutUsage+`'`+"\n")
	if windows, err := (claude.Adapter{}).ReadQuota(context.Background(), login); err != nil || len(windows) != 0 {
		t.Fatalf("ReadQuota(signed out) = %+v, %v", windows, err)
	}
	claudeInstallFakeClaude(t, "echo 'Invalid API key' >&2; exit 1\n")
	if _, err := (claude.Adapter{}).ReadQuota(context.Background(), login); !errors.Is(err, claude.ErrNoUsageReport) || !strings.Contains(err.Error(), "Invalid API key") {
		t.Fatalf("ReadQuota(quitting CLI) = %v", err)
	}
	claudeInstallFakeClaude(t, "exec sleep 30\n")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := (claude.Adapter{}).ReadQuota(ctx, login); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("ReadQuota(silent CLI) = %v", err)
	}
}

// A compaction the pinned CLI refuses reports the CLI's reason, and its fork
// is deleted.
func TestClaudeCompactionReportsTheCLIsReason(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "projects", "scope"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	claudeInstallFakeClaude(t, `
fork=
previous=
for arg in "$@"; do
  if [ "$previous" = "--session-id" ]; then fork=$arg; fi
  previous=$arg
done
: > "$CLAUDE_CONFIG_DIR/projects/scope/$fork.jsonl"
cat <<EOF
`+claudeRealCompactFailed+`EOF
`)
	err := claudeRunContext(t, service.CompactContext, "source", "", nil)
	if err == nil || err.Error() != "Error during compaction: Not enough messages to compact." {
		t.Fatalf("compaction = %v", err)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "projects", "*", "*.jsonl")); len(files) != 0 {
		t.Fatalf("fork left behind: %v", files)
	}
}

// A compaction a signed-out CLI cannot run reports the missing login, so a
// handoff passes the history to its next fallback instead of failing.
func TestClaudeCompactionReportsAMissingLogin(t *testing.T) {
	for name, script := range map[string]string{
		"failed result": `cat <<'EOF'
{"type":"result","subtype":"success","is_error":true,"result":"Not logged in · Please run /login"}
EOF`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.MkdirAll(filepath.Join(dir, "projects", "scope"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("CLAUDE_CONFIG_DIR", dir)
			claudeInstallFakeClaude(t, script)
			if err := claudeRunContext(t, service.CompactContext, "source", "", nil); !errors.Is(err, adapter.ErrNotSignedIn) {
				t.Fatalf("compaction = %v, want ErrNotSignedIn", err)
			}
		})
	}
}

// A compaction passes project instructions too large for one argument in a
// private file, removed afterwards.
func TestClaudeCompactionPassesLargeInstructionsInAPrivateFile(t *testing.T) {
	dir, record := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "projects", "scope"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv("FAKE_CLAUDE_RECORD", record)
	claudeInstallFakeClaude(t, `
previous=
for arg in "$@"; do
  if [ "$previous" = "--append-system-prompt-file" ]; then
    printf '%s' "$arg" > "$FAKE_CLAUDE_RECORD/path"
    cp "$arg" "$FAKE_CLAUDE_RECORD/instructions"
  fi
  previous=$arg
done
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"result":"nothing to do"}'
`)
	instructions := service.ProjectInstructions{Platform: "platform", Workspace: strings.Repeat("rule\n", 30000)}
	provider := claudeNewTestProvider(nil, provisioning.ContainerDependencies{})
	err := provider.Run(context.Background(), service.RunRequest{
		Provider: service.ProviderClaude, ContextOperation: service.CompactContext, Fork: true, ResumeID: "source",
		Cwd: t.TempDir(), Instructions: instructions,
	}, nil)
	if !errors.Is(err, claude.ErrNoCompactBoundary) {
		t.Fatalf("compaction = %v", err)
	}
	if got := claudeReadFile(t, filepath.Join(record, "instructions")); got != instructions.Text() {
		t.Fatalf("instructions file held %d bytes, want %d", len(got), len(instructions.Text()))
	}
	if _, err := os.Stat(claudeReadFile(t, filepath.Join(record, "path"))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the instructions file is still there: %v", err)
	}
}
