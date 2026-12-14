package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runner"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// runnerJSONAdapter is a bridged harness whose CLI prints one JSON object
// per line: {"session","model"} names the session, {"done"} completes the
// turn with its "checkpoint", "context" size, and "input" tokens, and
// {"fail"} fails it with the tokens spent. Its classifier knows a missing
// session only when it is the one the run resumed, before a turn started.
type runnerJSONAdapter struct {
	runnerBridgeAdapter
}

// runnerJSONProtocol is runnerJSONAdapter's per-process state.
type runnerJSONProtocol struct {
	prompt string
}

// runnerJSONLine is one line of runnerJSONAdapter's CLI.
type runnerJSONLine struct {
	Session    string `json:"session"`
	Model      string `json:"model"`
	Text       string `json:"text"`
	Done       bool   `json:"done"`
	Fail       string `json:"fail"`
	Checkpoint string `json:"checkpoint"`
	Context    int64  `json:"context"`
	Input      int64  `json:"input"`
}

// runnerQuotaExportAdapter exports context with the plan limits and usage
// its compaction reported, and fails after reporting them when the session
// is "limited".
type runnerQuotaExportAdapter struct {
	runnerExportingAdapter
}

// runnerCountingPolicy allows the first allowed checks and denies the rest.
type runnerCountingPolicy struct {
	allowed int
	checks  *int
}

// NewProtocol returns the JSON protocol of one process.
func (runnerJSONAdapter) NewProtocol(run adapter.Run) adapter.Protocol {
	return &runnerJSONProtocol{prompt: run.Message.Text()}
}

// ClassifyFailure recognizes a missing session the run resumed, before a
// turn started.
func (runnerJSONAdapter) ClassifyFailure(failure adapter.Failure) error {
	resumed := failure.Run.Request.ResumeID
	if !failure.Started && resumed != "" && strings.Contains(failure.Stderr, "no session "+resumed) {
		return service.ErrSessionNotFound
	}
	return nil
}

// Start writes the prompt and closes the input.
func (p *runnerJSONProtocol) Start() (adapter.Output, error) {
	return adapter.Output{Writes: [][]byte{[]byte(p.prompt + "\n")}, CloseInput: true}, nil
}

// Decode turns one JSON line into events.
func (p *runnerJSONProtocol) Decode(data []byte) (adapter.Output, error) {
	var line runnerJSONLine
	if err := json.Unmarshal(data, &line); err != nil {
		return adapter.Output{}, err
	}
	usage := &service.Usage{InputTokens: line.Input}
	var events []adapter.Event
	if line.Session != "" {
		events = append(events, adapter.Event{Kind: adapter.EventSessionIdentified, SessionID: line.Session, Model: line.Model})
	}
	if line.Text != "" {
		events = append(events, adapter.Event{Kind: adapter.EventContent, Content: &service.Event{Type: service.EventAssistantTextDelta, Text: line.Text}})
	}
	if line.Done {
		events = append(events, adapter.Event{Kind: adapter.EventTurnCompleted, Usage: usage, Checkpoint: line.Checkpoint, ContextTokens: line.Context})
	}
	if line.Fail != "" {
		events = append(events, adapter.Event{Kind: adapter.EventFailed, Message: line.Fail, Usage: usage})
	}
	return adapter.Output{Events: events}, nil
}

// Send refuses input.
func (p *runnerJSONProtocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// ExportContext reports a plan limit and the compaction's usage, and fails
// for a "limited" session after reporting the limit, for a "signed-out" or
// "rate-limited" one as its CLI would, and for a "broken" one.
func (runnerQuotaExportAdapter) ExportContext(_ context.Context, req service.RunRequest, _ adapter.Login) (adapter.ContextExport, error) {
	used := 99.0
	quotas := []service.Quota{{Window: service.QuotaWindowSession, UsedPercent: &used, Status: "rejected"}}
	switch req.ResumeID {
	case "limited":
		return adapter.ContextExport{Quotas: quotas}, service.ErrCompactionQuota
	case "signed-out":
		return adapter.ContextExport{}, fmt.Errorf("%w: run /login", adapter.ErrNotSignedIn)
	case "rate-limited":
		return adapter.ContextExport{}, fmt.Errorf("%w: try again later", adapter.ErrRateLimited)
	case "broken":
		return adapter.ContextExport{}, errors.New("compact receipt mismatch")
	}
	return adapter.ContextExport{Items: json.RawMessage(`[{"kept":true}]`), Usage: &service.Usage{OutputTokens: 12}, Quotas: quotas}, nil
}

// Require allows the first allowed checks.
func (p runnerCountingPolicy) Require(context.Context, rbac.Check) error {
	*p.checks++
	if *p.checks > p.allowed {
		return rbac.ErrDenied
	}
	return nil
}

// TestRunnerBridgedProviderReportsTheTurnsDetails checks what a turn's
// events carry to the chat: the session with the model the CLI picked, and
// the completion with its usage, checkpoint, and context size; a failure
// keeps the CLI's message and what the failed turn spent.
func TestRunnerBridgedProviderReportsTheTurnsDetails(t *testing.T) {
	runnerInstallFakeCLI(t, `read prompt; echo '{"session":"s1","model":"acme-large"}'; echo '{"text":"hi"}'; echo '{"done":true,"checkpoint":"c1","context":420,"input":7}'`)
	provider, _ := runnerBridgedProvider(t, runnerJSONAdapter{}, true)
	events, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello"})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	session, completion := events[0], events[len(events)-1]
	if session.Type != service.EventSessionUpdated || session.SessionID != "s1" || session.Model != "acme-large" {
		t.Fatalf("session event = %+v", session)
	}
	usage, ok := service.ParseUsage(completion.Usage)
	if completion.Type != service.EventRunCompleted || completion.NativeCheckpoint != "c1" || completion.ContextTokens != 420 || !ok || usage.InputTokens != 7 {
		t.Fatalf("completion = %+v", completion)
	}

	runnerInstallFakeCLI(t, `read prompt; echo '{"text":"partial"}'; echo '{"fail":"quota exceeded","input":3}'`)
	events, err = runnerRun(t, provider, service.RunRequest{Prompt: "hello"})
	failure := events[len(events)-1]
	usage, ok = service.ParseUsage(failure.Usage)
	if !errors.Is(err, service.ErrRunFailed) || failure.Type != service.EventRunFailed || failure.Message != "quota exceeded" ||
		!failure.IsError || !ok || usage.InputTokens != 3 {
		t.Fatalf("failure = %+v, %v", failure, err)
	}
}

// TestRunnerClassifierSeesTheRun checks that the adapter's classifier gets
// the run that failed, so it can tell the session the run resumed from
// another one a message names.
func TestRunnerClassifierSeesTheRun(t *testing.T) {
	runnerInstallFakeCLI(t, `read prompt; echo "error: no session $FAKE_MISSING" >&2; exit 1`)
	provider, _ := runnerBridgedProvider(t, runnerJSONAdapter{}, true)
	t.Setenv("FAKE_MISSING", "s1")
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello", ResumeID: "s1"}); !errors.Is(err, service.ErrSessionNotFound) {
		t.Fatalf("Run(missing resumed session) = %v, want ErrSessionNotFound", err)
	}
	t.Setenv("FAKE_MISSING", "other")
	if _, err := runnerRun(t, provider, service.RunRequest{Prompt: "hello", ResumeID: "s1"}); err == nil || errors.Is(err, service.ErrSessionNotFound) {
		t.Fatalf("Run(another missing session) = %v, want a plain failure", err)
	}
}

// TestRunnerExportReportsPlanLimitsAndUsage checks that an export's plan
// limits are recorded, even when it fails, and that its usage rides on its
// completion.
func TestRunnerExportReportsPlanLimitsAndUsage(t *testing.T) {
	provider, _ := runnerBridgedProvider(t, runnerQuotaExportAdapter{}, true)
	events, err := runnerRun(t, provider, service.RunRequest{ContextOperation: service.CompactContext, ResumeID: "s1", Fork: true})
	if err != nil || len(events) != 3 {
		t.Fatalf("Run(compact) = %+v, %v", events, err)
	}
	usage, ok := service.ParseUsage(events[2].Usage)
	if events[0].Type != service.EventQuotaUpdated || events[0].Quota == nil || events[0].Quota.Status != "rejected" ||
		events[1].Type != service.EventNativeContext || events[2].Type != service.EventRunCompleted || !ok || usage.OutputTokens != 12 {
		t.Fatalf("events = %+v", events)
	}
	events, err = runnerRun(t, provider, service.RunRequest{ContextOperation: service.CompactContext, ResumeID: "limited", Fork: true})
	if !errors.Is(err, service.ErrCompactionQuota) || len(events) != 1 || events[0].Type != service.EventQuotaUpdated {
		t.Fatalf("Run(limited compact) = %+v, %v", events, err)
	}
	// A CLI that is signed out or rate-limited cannot export now, which a
	// handoff takes as compaction being unavailable, and falls back; any
	// other failure stays what it is and stops the handoff.
	for _, session := range []string{"signed-out", "rate-limited"} {
		if _, err := runnerRun(t, provider, service.RunRequest{ContextOperation: service.CompactContext, ResumeID: session, Fork: true}); !errors.Is(err, service.ErrCompactionUnavailable) {
			t.Fatalf("Run(%s compact) = %v, want ErrCompactionUnavailable", session, err)
		}
	}
	if _, err := runnerRun(t, provider, service.RunRequest{ContextOperation: service.CompactContext, ResumeID: "broken", Fork: true}); err == nil || errors.Is(err, service.ErrCompactionUnavailable) {
		t.Fatalf("Run(broken compact) = %v, want the failure itself", err)
	}
}

// TestRunnerRemovesTempFilesOfARefusedRun checks that a run refused after
// its preparation, because access was revoked meanwhile, leaves no
// temporary files behind.
func TestRunnerRemovesTempFilesOfARefusedRun(t *testing.T) {
	started := runnerInstallFakeCLI(t, `read prompt; echo done`)
	var tempDir string
	factory, err := runner.NewFactory(runnerTempFileAdapter{seenTempDir: &tempDir}, service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	checks := 0
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: runnerCountingPolicy{allowed: 1, checks: &checks}, CredentialSyncTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runnerRun(t, runtime.Lookup("acme"), service.RunRequest{Prompt: "hello"}); !errors.Is(err, rbac.ErrDenied) {
		t.Fatalf("Run() = %v, want ErrDenied from the second check", err)
	}
	if tempDir == "" {
		t.Fatal("the run was refused before its launch was prepared")
	}
	if _, err := os.Stat(tempDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the refused run's temporary folder is still there: %v", err)
	}
	if _, err := os.Stat(started); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the CLI started")
	}
}

// TestRunnerLoginFilesBesideTheHome checks where a login kept partly
// beside the CLI home is copied from and to: beside the host's default
// home, or inside it when the server moved it with the home variable, and
// beside the container's default home, whose variable a project run then
// leaves unset. The login is also copied in when a container starts, and
// earlier shared login devices are removed.
func TestRunnerLoginFilesBesideTheHome(t *testing.T) {
	profile := func(host service.HostEnvironment) provisioning.Profile {
		t.Helper()
		factory, err := runner.NewFactory(runnerBesideAdapter{}, host)
		if err != nil {
			t.Fatal(err)
		}
		catalog, err := module.NewCatalog(factory)
		if err != nil {
			t.Fatal(err)
		}
		return catalog.Profiles()[0]
	}
	credentials := profile(service.HostEnvironment{Home: "/home/ana"}).Credentials
	want := []provisioning.CredentialFile{
		{HostPath: "/home/ana/.acme/auth.json", ContainerPath: "/root/.acme/auth.json", Mode: "600"},
		{HostPath: "/home/ana/.acme.json", ContainerPath: "/root/.acme.json", Mode: "600"},
	}
	if len(credentials.Files) != 2 || credentials.Files[0] != want[0] || credentials.Files[1] != want[1] ||
		credentials.HostDir != "/home/ana/.acme" || credentials.ContainerDir != "/root/.acme" ||
		!credentials.SeedOnLaunch || len(credentials.LegacyDevices) != 1 || credentials.LegacyDevices[0] != "acme-auth" {
		t.Fatalf("credentials = %+v", credentials)
	}
	moved := profile(service.HostEnvironment{Home: "/home/ana", Environ: func() []string { return []string{"ACME_HOME=/srv/acme"} }}).Credentials
	if moved.Files[0].HostPath != "/srv/acme/auth.json" || moved.Files[1].HostPath != "/srv/acme/.acme.json" ||
		moved.Files[1].ContainerPath != "/root/.acme.json" || moved.HostDir != "/srv/acme" {
		t.Fatalf("credentials of a moved home = %+v", moved)
	}

	runnerInstallFakeLXC(t, `printf '%s\0' "$@" > "$FAKE_LXC_ARGS"; echo done`)
	args := filepath.Join(t.TempDir(), "args")
	t.Setenv("FAKE_LXC_ARGS", args)
	containers := &runnerContainers{}
	factory, err := runner.NewFactory(runnerBesideAdapter{}, service.HostEnvironment{Home: t.TempDir(), Environ: os.Environ})
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{
		AccountAuthorizer: runnerPolicy{allow: true}, Projects: runnerProjects{},
		Containers: containers.dependencies(), CredentialSyncTimeout: time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runnerRun(t, runtime.Lookup("acme"), service.RunRequest{Prompt: "hello", ProjectID: "project"}); err != nil {
		t.Fatalf("project run = %v", err)
	}
	recorded, err := os.ReadFile(args)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(recorded), "ACME_HOME=") || strings.Contains(string(recorded), "ACME_API_KEY=") {
		t.Fatalf("container command = %q", recorded)
	}
}

// runnerBesideAdapter signs in with a pasted code whose login is auth.json
// in the home and .acme.json beside it, seeded when containers start.
type runnerBesideAdapter struct {
	runnerBridgeAdapter
}

// Manifest keeps .acme.json beside the home.
func (runnerBesideAdapter) Manifest() adapter.Manifest {
	manifest := runnerBridgeAdapter{}.Manifest()
	manifest.Auth.Methods = []adapter.SignInMethod{{
		ID: "account", Label: "Acme account", Kind: adapter.AuthPastedCode, Instructions: "Sign in.",
		Login: adapter.LoginCommand{Args: []string{"login"}, URLPattern: `https://acme\.example/auth`},
		Credentials: adapter.Credentials{
			Files: []string{"auth.json", ".acme.json"}, AuthPolicy: adapter.AuthPolicy{Refreshed: true, SeedOnLaunch: true}, StripEnv: []string{"ACME_API_KEY"}, LegacyDevices: []string{"acme-auth"},
		},
	}}
	manifest.Home = adapter.Home{Dir: ".acme", EnvVar: "ACME_HOME", Beside: []string{".acme.json"}}
	return manifest
}
