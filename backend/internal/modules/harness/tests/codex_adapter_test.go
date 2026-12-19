package tests

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runner"
	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// codexBridge is the Codex adapter built through the bridge as the platform
// builds it, on a host whose home is a new folder.
type codexBridge struct {
	provider service.Provider
	binding  auth.Binding
	factory  module.Factory
	home     string
}

// codexNewBridge builds the Codex adapter through the bridge, with an
// authorizer that allows every check.
func codexNewBridge(t *testing.T) *codexBridge {
	t.Helper()
	home := t.TempDir()
	t.Setenv("CODEX_HOME", "")
	os.Unsetenv("CODEX_HOME")
	factory, err := runner.NewFactory(codex.Adapter{}, service.HostEnvironment{Home: home, Environ: os.Environ})
	if err != nil {
		t.Fatalf("runner.NewFactory(codex) = %v", err)
	}
	catalog, err := module.NewCatalog(factory)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := catalog.Build(module.BuildDependencies{AccountAuthorizer: runnerPolicy{allow: true}, CredentialSyncTimeout: time.Second})
	if err != nil {
		t.Fatalf("Build() = %v", err)
	}
	binding, ok := runtime.AuthBinding(service.ProviderCodex)
	if !ok {
		t.Fatal("the Codex adapter has no sign-in")
	}
	return &codexBridge{provider: runtime.Lookup(service.ProviderCodex), binding: binding, factory: factory, home: home}
}

// codexInstallFakeCLI puts a `codex` running script on PATH.
func codexInstallFakeCLI(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// codexServe makes server the `codex` on PATH, whatever its arguments.
func codexServe(t *testing.T, server *codexharnessAppServer) {
	t.Helper()
	cmd := server.command(t)
	quoted := make([]string, len(cmd.Args))
	for i, arg := range cmd.Args {
		quoted[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	}
	codexInstallFakeCLI(t, "GORACE='atexit_sleep_ms=0' exec "+strings.Join(quoted, " "))
}

// run runs req as a host turn, answering interactions with answer when
// set, and returns the events and error. A run that does not end within
// ten seconds fails the test.
func (b *codexBridge) run(t *testing.T, req service.RunRequest, observe func(service.Event)) ([]service.Event, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")), 10*time.Second)
	defer cancel()
	return b.runContext(t, ctx, req, observe)
}

// runContext runs req as a host turn within ctx.
func (b *codexBridge) runContext(t *testing.T, ctx context.Context, req service.RunRequest, observe func(service.Event)) ([]service.Event, error) {
	t.Helper()
	req.Provider, req.ConversationID = service.ProviderCodex, "chat-1"
	if req.Cwd == "" {
		req.Cwd = t.TempDir()
	}
	var events []service.Event
	err := b.provider.Run(ctx, req, func(event service.Event) {
		events = append(events, event)
		if observe != nil {
			observe(event)
		}
	})
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("the Codex run hung: %v", ctx.Err())
	}
	return events, err
}

// TestCodexAdapterDescribesCodex checks the adapter registers, and the
// descriptor and profile the bridge derives from its manifest: a default,
// onboarding harness on the host and in projects, signing in with a
// device code into saved accounts, whose auth.json reaches projects.
func TestCodexAdapterDescribesCodex(t *testing.T) {
	if err := adapter.Validate(codex.Adapter{}); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	b := codexNewBridge(t)
	descriptor := b.factory.Descriptor()
	features := descriptor.Features
	if descriptor.ID != service.ProviderCodex || descriptor.Label != "Codex" || !descriptor.Default || !descriptor.SatisfiesAccessGate ||
		descriptor.Auth != module.AuthManagedDevice || !strings.Contains(descriptor.AuthInstructions, "codex login --device-auth") ||
		!features.Sessions.Resume || !features.Sessions.Fork || features.Skills != module.SkillsDollarMention ||
		!features.ApplicationTools || !features.ExecutionPolicies || features.StreamingPresentation != module.StreamingBlocks ||
		len(descriptor.ExecutionScopes) != 2 {
		t.Fatalf("descriptor = %+v", descriptor)
	}
	catalog, err := module.NewCatalog(b.factory)
	if err != nil {
		t.Fatal(err)
	}
	profile := catalog.Profiles()[0]
	files := profile.Credentials.Files
	if len(files) != 1 || files[0].HostPath != filepath.Join(b.home, ".codex", "auth.json") || files[0].ContainerPath != "/root/.codex/auth.json" ||
		profile.Credentials.SeedOnLaunch || profile.CLI.Binary != "codex" || profile.CLI.PackageName != "@openai/codex" ||
		len(profile.PersistentState) != 1 || profile.PersistentState[0].Device != "codex-home" {
		t.Fatalf("profile = %+v", profile)
	}
	if b.binding.Flow() != auth.FlowDevice || b.binding.Authenticated() {
		t.Fatalf("binding flow %q, signed in %v", b.binding.Flow(), b.binding.Authenticated())
	}
}

// TestCodexAdapterStreamsAPlanTurn checks a whole turn through the bridge:
// the thread and the turn carry the policies and plan mode, the plan
// streams, and the completion has the turn's usage, named after the model
// the server picked, its checkpoint, and its context size.
func TestCodexAdapterStreamsAPlanTurn(t *testing.T) {
	server := codexharnessNewAppServer(t).thread("thread-new", "gpt-test").turn(
		`{"method":"item/plan/delta","params":{"threadId":"thread-new","turnId":"turn-1","itemId":"plan-1","delta":"Native plan"}}`,
		`{"method":"thread/tokenUsage/updated","params":{"threadId":"thread-new","tokenUsage":{"last":{"inputTokens":10,"cachedInputTokens":3,"cacheWriteInputTokens":0,"outputTokens":4,"reasoningOutputTokens":2}}}}`,
		`{"method":"turn/completed","params":{"threadId":"thread-new","turn":{"id":"turn-1","status":"completed","items":[]}}}`,
	)
	codexServe(t, server)
	b := codexNewBridge(t)
	events, err := b.run(t, service.RunRequest{
		Prompt: "plan it", Mode: service.RunModePlan, Skills: []string{"review"},
		Preferences: service.RunPreferences{ApprovalPolicy: "never", SandboxPolicy: "readOnly"},
	}, nil)
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if got := runnerEventTypes(events); !slices.Equal(got, []service.EventType{
		service.EventSessionUpdated, service.EventAssistantTextDelta, service.EventUsageUpdated, service.EventRunCompleted,
	}) {
		t.Fatalf("event types = %v", got)
	}
	if events[0].SessionID != "thread-new" || events[0].Model != "gpt-test" || events[1].Text != "Native plan" {
		t.Fatalf("events = %+v", events)
	}
	completion := events[3]
	usage, ok := service.ParseUsage(completion.Usage)
	if !ok || usage.Model != "gpt-test" || usage.InputTokens != 7 || usage.CacheReadTokens != 3 || usage.OutputTokens != 4 ||
		completion.NativeCheckpoint != "turn-1" || completion.ContextTokens != 14 {
		t.Fatalf("completion = %+v, usage %+v", completion, usage)
	}
	var thread struct {
		ApprovalPolicy string `json:"approvalPolicy"`
		Sandbox        string `json:"sandbox"`
	}
	if err := json.Unmarshal(server.params(t, "thread/start"), &thread); err != nil || thread.ApprovalPolicy != "never" || thread.Sandbox != "read-only" {
		t.Fatalf("thread/start = %s", server.params(t, "thread/start"))
	}
	var turn struct {
		Input []struct{ Text string } `json:"input"`
		Mode  struct {
			Mode string `json:"mode"`
		} `json:"collaborationMode"`
		Sandbox struct{ Type string } `json:"sandboxPolicy"`
	}
	if err := json.Unmarshal(server.params(t, "turn/start"), &turn); err != nil || turn.Mode.Mode != "plan" || turn.Sandbox.Type != "readOnly" ||
		len(turn.Input) != 1 || turn.Input[0].Text != "Use these skills for this request: $review\n\nplan it" {
		t.Fatalf("turn/start = %s", server.params(t, "turn/start"))
	}
}

// TestCodexAdapterKeepsSubagentTurnsApart checks that a subagent thread's
// turn, multiplexed onto the stream, updates its collaboration card
// without ending the parent's run, and that a subagent still working when
// the parent completes is closed with it.
func TestCodexAdapterKeepsSubagentTurnsApart(t *testing.T) {
	server := codexharnessNewAppServer(t).turn(
		`{"method":"thread/started","params":{"thread":{"id":"child-1","agentNickname":"Scout","agentRole":"explorer"}}}`,
		`{"method":"turn/started","params":{"threadId":"child-1","turn":{"id":"child-turn"}}}`,
		`{"method":"item/agentMessage/delta","params":{"threadId":"child-1","turnId":"child-turn","itemId":"m-child","delta":"child text"}}`,
		`{"method":"turn/completed","params":{"threadId":"child-1","turn":{"id":"child-turn","status":"completed","items":[{"type":"agentMessage","id":"m-child","text":"found it"}]}}}`,
		`{"method":"thread/started","params":{"thread":{"id":"child-2","agentNickname":"Busy"}}}`,
		`{"method":"item/agentMessage/delta","params":{"threadId":"thread-1","turnId":"turn-1","itemId":"m-1","delta":"parent text"}}`,
		`{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed"}}}`,
	)
	codexServe(t, server)
	events, err := codexNewBridge(t).run(t, service.RunRequest{Prompt: "go"}, nil)
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	var texts []string
	for _, event := range codexharnessEventsOfType(events, service.EventAssistantTextDelta) {
		texts = append(texts, event.Text)
	}
	if !slices.Equal(texts, []string{"parent text"}) {
		t.Fatalf("parent texts = %q", texts)
	}
	cards := map[string]string{}
	for _, event := range codexharnessEventsOfType(events, service.EventCollaboration) {
		cards[event.ItemID] = event.Status
	}
	if cards["subagent:child-1"] != "completed" || cards["subagent:child-2"] != "turnEnded" {
		t.Fatalf("subagent cards = %v", cards)
	}
	if last := events[len(events)-1]; last.Type != service.EventRunCompleted {
		t.Fatalf("last event = %+v", last)
	}
}

// TestCodexAdapterReportsAMissingResumedThread checks that a thread the
// server cannot resume is service.ErrSessionNotFound, so the platform
// starts a new one.
func TestCodexAdapterReportsAMissingResumedThread(t *testing.T) {
	server := codexharnessNewAppServer(t).reply("thread/resume", `{"id":2,"error":{"code":-32600,"message":"no rollout found for thread id gone"}}`)
	codexServe(t, server)
	_, err := codexNewBridge(t).run(t, service.RunRequest{Prompt: "again", ResumeID: "gone"}, nil)
	if !errors.Is(err, service.ErrSessionNotFound) {
		t.Fatalf("Run() = %v, want ErrSessionNotFound", err)
	}
	if slices.ContainsFunc(server.requests(t), func(m codexharnessWireMessage) bool { return m.Method == "turn/start" }) {
		t.Fatal("a turn started on a missing thread")
	}
}

// TestCodexAdapterAsksTheUser checks a server request through the bridge:
// it reaches the chat as a card with its method, input, and kind, waits
// for the user's answer, which reaches the server under the request's own
// ID, and closes with how it was answered, without the answers to secret
// questions.
func TestCodexAdapterAsksTheUser(t *testing.T) {
	request := `{"id":"ask-1","method":"item/tool/requestUserInput","params":{"threadId":"thread-1","turnId":"turn-1","itemId":"item-1","questions":[` +
		`{"id":"name","header":"Name","question":"Your name?","options":[]},{"id":"token","header":"Token","question":"Token?","options":[],"isSecret":true}]}}`
	server := codexharnessNewAppServer(t).turn(request).reply("answer",
		`{"method":"serverRequest/resolved","params":{"threadId":"thread-1","requestId":"ask-1"}}`,
		`{"method":"item/agentMessage/delta","params":{"threadId":"thread-1","turnId":"turn-1","itemId":"m-1","delta":"thanks"}}`,
		codexharnessTurnCompleted,
	)
	codexServe(t, server)
	answers := make(chan service.InteractionResponse, 1)
	events, err := codexNewBridge(t).run(t, service.RunRequest{Prompt: "ask me", InteractionResponses: answers}, func(event service.Event) {
		if event.Type == service.EventInteractionRequest {
			answers <- service.InteractionResponse{ID: event.InteractionID, Result: json.RawMessage(`{"answers":{"name":{"answers":["Ana"]},"token":{"answers":["s3cret"]}}}`)}
		}
	})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	card := runnerFirstEvent(events, service.EventInteractionRequest)
	if card == nil || card.InteractionID != `"ask-1"` || card.ToolName != "item/tool/requestUserInput" || card.Status != "user_input" ||
		!strings.Contains(string(card.Input), `"questions"`) {
		t.Fatalf("interaction request = %+v", card)
	}
	done := codexharnessEventsOfType(events, service.EventInteractionDone)
	if len(done) != 1 || done[0].Status != "answered" || string(done[0].Data) != `{"answers":{"name":["Ana"]}}` {
		t.Fatalf("interaction done = %+v", done)
	}
	answered := codexharnessAnswers(server.requests(t))
	if len(answered) != 1 || string(answered[0].ID) != `"ask-1"` || !strings.Contains(string(answered[0].Result), "s3cret") {
		t.Fatalf("answers sent = %+v", answered)
	}
	if last := events[len(events)-1]; last.Type != service.EventRunCompleted {
		t.Fatalf("last event = %+v", last)
	}
}

// TestCodexAdapterInterruptsTheTurnWhenStopped checks that stopping a run
// sends turn/interrupt for the turn in progress, and the server's
// interrupted turn ends it without the process being killed.
func TestCodexAdapterInterruptsTheTurnWhenStopped(t *testing.T) {
	server := codexharnessNewAppServer(t).turn(
		`{"method":"item/agentMessage/delta","params":{"threadId":"thread-1","turnId":"turn-1","itemId":"m-1","delta":"working"}}`,
	).reply("turn/interrupt", `{"id":4,"result":{}}`, `{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"interrupted"}}}`)
	codexServe(t, server)
	ctx, cancel := context.WithCancel(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")))
	defer cancel()
	started := time.Now()
	_, err := codexNewBridge(t).runContext(t, ctx, service.RunRequest{Prompt: "long job"}, func(event service.Event) {
		if event.Type == service.EventAssistantTextDelta {
			cancel()
		}
	})
	if err != nil {
		t.Fatalf("Run() = %v", err)
	}
	var interrupt struct{ ThreadID, TurnID string }
	if err := json.Unmarshal(server.params(t, "turn/interrupt"), &interrupt); err != nil || interrupt.ThreadID != "thread-1" || interrupt.TurnID != "turn-1" {
		t.Fatalf("turn/interrupt = %s", server.params(t, "turn/interrupt"))
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("the stopped run took %v", elapsed)
	}
}

// TestCodexAdapterStartsNoTurnWhenStoppedFirst checks that a run stopped
// before its turn was asked for is stopped at once and starts none, also
// when the server opens the thread afterwards.
func TestCodexAdapterStartsNoTurnWhenStoppedFirst(t *testing.T) {
	server := codexharnessNewAppServer(t).reply("thread/start", `{"method":"thread/started","params":{"thread":{"id":"thread-1"}}}`)
	codexServe(t, server)
	ctx, cancel := context.WithCancel(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")))
	defer cancel()
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if slices.ContainsFunc(server.requests(t), func(m codexharnessWireMessage) bool { return m.Method == "thread/start" }) {
				cancel()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	if _, err := codexNewBridge(t).runContext(t, ctx, service.RunRequest{Prompt: "never mind"}, nil); err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if slices.ContainsFunc(server.requests(t), func(m codexharnessWireMessage) bool { return m.Method == "turn/start" }) {
		t.Fatal("a turn started after the run was stopped")
	}

	// Stopped before the server named the thread: the thread opens, and
	// still no turn starts.
	record := t.TempDir()
	codexInstallFakeCLI(t, `while IFS= read -r line; do
  printf '%s\n' "$line" >> '`+record+`/requests'
  case "$line" in
    *'"method":"initialize"'*) echo '{"id":1,"result":{}}' ;;
    *'"method":"thread/start"'*) while [ ! -f '`+record+`/stopped' ]; do sleep 0.02; done; echo '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"gpt-test"}}' ;;
  esac
done`)
	ctx, cancel = context.WithCancel(rbac.ContextWithActor(context.Background(), rbac.UserActor("ana@example.com")))
	defer cancel()
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if sent, _ := os.ReadFile(filepath.Join(record, "requests")); strings.Contains(string(sent), "thread/start") {
				cancel()
				time.Sleep(100 * time.Millisecond)
				_ = os.WriteFile(filepath.Join(record, "stopped"), nil, 0o600)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	if _, err := codexNewBridge(t).runContext(t, ctx, service.RunRequest{Prompt: "never mind"}, nil); err != nil {
		t.Fatalf("Run() = %v", err)
	}
	if sent, _ := os.ReadFile(filepath.Join(record, "requests")); strings.Contains(string(sent), "turn/start") {
		t.Fatalf("a turn started after the run was stopped: %s", sent)
	}
}

// TestCodexAdapterForksAtACheckpoint checks a fork at a completed turn: the
// fork names the turn, the run verifies the fork kept exactly that turn
// last, and refuses a fork that did not.
func TestCodexAdapterForksAtACheckpoint(t *testing.T) {
	server := codexharnessNewAppServer(t).thread("fork-1", "gpt-test").
		reply("thread/turns/list", `{"id":5,"result":{"data":[{"id":"turn-7","status":"completed"}]}}`)
	codexServe(t, server)
	b := codexNewBridge(t)
	events, err := b.run(t, service.RunRequest{Prompt: "branch", ResumeID: "source", Fork: true, NativeCheckpoint: "turn-7"}, nil)
	if err != nil || events[0].SessionID != "fork-1" {
		t.Fatalf("Run() = %v, events %+v", err, events)
	}
	var fork struct{ ThreadID, LastTurnID string }
	if err := json.Unmarshal(server.params(t, "thread/fork"), &fork); err != nil || fork.ThreadID != "source" || fork.LastTurnID != "turn-7" {
		t.Fatalf("thread/fork = %s", server.params(t, "thread/fork"))
	}

	server = codexharnessNewAppServer(t).thread("fork-2", "gpt-test").
		reply("thread/turns/list", `{"id":5,"result":{"data":[{"id":"turn-9","status":"completed"}]}}`)
	codexServe(t, server)
	if _, err := b.run(t, service.RunRequest{Prompt: "branch", ResumeID: "source", Fork: true, NativeCheckpoint: "turn-7"}, nil); !errors.Is(err, service.ErrNativeCheckpointUnavailable) {
		t.Fatalf("Run(fork past the checkpoint) = %v, want ErrNativeCheckpointUnavailable", err)
	}
	if _, err := b.run(t, service.RunRequest{Prompt: "branch", NativeCheckpoint: "turn-7"}, nil); !errors.Is(err, service.ErrNativeCheckpointUnavailable) {
		t.Fatalf("Run(checkpoint without a fork) = %v", err)
	}
}

// TestCodexAdapterImportsHistory checks that staged history for a session
// the run resumes lands in a fork, as user input, before the turn.
func TestCodexAdapterImportsHistory(t *testing.T) {
	server := codexharnessNewAppServer(t).thread("receiver-1", "gpt-test").reply("thread/inject_items", `{"id":8,"result":{}}`)
	codexServe(t, server)
	if _, err := codexNewBridge(t).run(t, service.RunRequest{Prompt: "continue", ResumeID: "receiver", HistoryPrefix: "user: hello"}, nil); err != nil {
		t.Fatalf("Run() = %v", err)
	}
	var methods []string
	for _, message := range server.requests(t) {
		methods = append(methods, message.Method)
	}
	if !slices.Equal(methods, []string{"initialize", "initialized", "thread/fork", "thread/inject_items", "turn/start"}) {
		t.Fatalf("requests = %q", methods)
	}
	var inject struct {
		Items []struct {
			Role    string
			Content []struct{ Type, Text string }
		}
	}
	if err := json.Unmarshal(server.params(t, "thread/inject_items"), &inject); err != nil || len(inject.Items) != 1 || inject.Items[0].Role != "user" ||
		!strings.HasSuffix(inject.Items[0].Content[0].Text, "user: hello") {
		t.Fatalf("thread/inject_items = %s", server.params(t, "thread/inject_items"))
	}
}

// TestCodexAdapterReportsAFailedTurnOnce checks a failed turn: the error the
// server reported shows once, the failure is typed when it is the context
// window, and a rejected login tells the user how to sign in.
func TestCodexAdapterReportsAFailedTurnOnce(t *testing.T) {
	for _, tc := range []struct {
		name, info string
		want       error
	}{
		{"context", `"contextWindowExceeded"`, service.ErrContextLimit},
		{"gateway budget", `"gatewaySpendLimitExceeded"`, adapter.ErrRateLimited},
		{"key budget", `"apiKeySpendLimitExceeded"`, adapter.ErrRateLimited},
		{"project budget", `"projectSpendLimitExceeded"`, adapter.ErrRateLimited},
		{"organization budget", `"organizationSpendLimitExceeded"`, adapter.ErrRateLimited},
		{"login", `"unauthorized"`, adapter.ErrNotSignedIn},
		{"other", `"internalServerError"`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := codexharnessNewAppServer(t).turn(
				`{"method":"error","params":{"threadId":"thread-1","turnId":"turn-1","error":{"message":"it broke","codexErrorInfo":`+tc.info+`},"willRetry":false}}`,
				`{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"failed","error":{"message":"it broke","codexErrorInfo":`+tc.info+`}}}}`,
			)
			codexServe(t, server)
			events, err := codexNewBridge(t).run(t, service.RunRequest{Prompt: "try"}, nil)
			if !errors.Is(err, service.ErrRunFailed) || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("Run() = %v, want %v", err, tc.want)
			}
			errorsShown := codexharnessEventsOfType(events, service.EventError)
			failure := events[len(events)-1]
			if len(errorsShown) != 1 || errorsShown[0].Message != "it broke" || failure.Type != service.EventRunFailed {
				t.Fatalf("errors %+v, last %+v", errorsShown, failure)
			}
			switch tc.want {
			case adapter.ErrNotSignedIn:
				if !strings.Contains(failure.Message, "codex login --device-auth") {
					t.Fatalf("a rejected login says %q", failure.Message)
				}
			default:
				if failure.Message != "" {
					t.Fatalf("the failure repeats %q", failure.Message)
				}
			}
			if tc.want == service.ErrContextLimit && failure.Subtype != "context_limit" {
				t.Fatalf("failure subtype = %q", failure.Subtype)
			}
		})
	}
}

// TestCodexAdapterRefusesAnAPIKeyLogin checks that a host login that is an
// API key does not count as signed in, says why, and runs nothing.
func TestCodexAdapterRefusesAnAPIKeyLogin(t *testing.T) {
	codexInstallFakeCLI(t, `echo started > "$CODEX_HOME/started"; exit 1`)
	b := codexNewBridge(t)
	if err := os.MkdirAll(filepath.Join(b.home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b.home, ".codex", "auth.json"), []byte(`{"auth_mode":"apikey","OPENAI_API_KEY":"sk-test"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot := b.binding.Snapshot()
	if snapshot.Authenticated || !strings.Contains(snapshot.Warning, "API key") {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if _, err := b.run(t, service.RunRequest{Prompt: "hi"}, nil); !errors.Is(err, codex.ErrCodexAPIKeyAuth) {
		t.Fatalf("Run() = %v, want ErrCodexAPIKeyAuth", err)
	}
	if _, err := os.Stat(filepath.Join(b.home, ".codex", "started")); err == nil {
		t.Fatal("Codex ran on an API key")
	}
	if err := os.WriteFile(filepath.Join(b.home, ".codex", "auth.json"), []byte(`{"auth_mode":"chatgpt","tokens":{"id_token":"x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if snapshot := b.binding.Snapshot(); !snapshot.Authenticated || snapshot.Warning != "" {
		t.Fatalf("snapshot with a ChatGPT login = %+v", snapshot)
	}
}

// codexQueryCLI is a fake `codex` for the app server's queries: it answers
// the handshake, two pages of model/list, collaborationMode/list,
// account/read, and account/rateLimits/read, under each request's ID, and
// prints $CODEX_DEBUG_MODELS for `debug models`.
const codexQueryCLI = `if [ "$1" = debug ]; then printf '%s' "$CODEX_DEBUG_MODELS"; exit 0; fi
while IFS= read -r line; do
  id=$(printf '%s' "$line" | sed -n 's/^{"id":\([0-9]*\),.*/\1/p')
  case "$line" in
    *'"method":"initialize"'*) printf '{"id":%s,"result":{}}\n' "$id" ;;
    *'"method":"model/list"'*'"cursor"'*) printf '{"id":%s,"result":{"data":[{"id":"gpt-mini","model":"gpt-mini","displayName":"GPT mini"}]}}\n' "$id" ;;
    *'"method":"model/list"'*) printf '{"id":%s,"result":{"data":[{"id":"gpt-big","model":"gpt-big","displayName":"GPT big","isDefault":true,"contextWindow":400000,"effectiveContextWindowPercent":95}],"nextCursor":"page-2"}}\n' "$id" ;;
    *'"method":"collaborationMode/list"'*) printf '{"id":%s,"result":{"data":[{"name":"Plan","mode":"plan"}]}}\n' "$id" ;;
    *'"method":"account/read"'*) printf '{"id":%s,"result":{"account":{"type":"chatgpt","email":"ana@example.test","planType":"pro"}}}\n' "$id" ;;
    *'"method":"account/rateLimits/read"'*) printf '{"id":%s,"result":{"rateLimits":{"primary":{"usedPercent":42,"windowDurationMins":300,"resetsAt":1900000000}}}}\n' "$id" ;;
  esac
done`

// TestCodexAdapterQueriesTheAppServer checks the app server's queries
// through a Machine: the models of every page, with the windows model/list
// leaves out read from `codex debug models`; the account a login signs in
// as; and the plan limits.
func TestCodexAdapterQueriesTheAppServer(t *testing.T) {
	codexInstallFakeCLI(t, codexQueryCLI)
	t.Setenv("CODEX_DEBUG_MODELS", `{"models":[{"slug":"gpt-mini","context_window":128000,"effective_context_window_percent":90}]}`)
	home := filepath.Join(t.TempDir(), ".codex")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	machine := runner.NewMachine(harnessruntime.Target{Dir: t.TempDir(), Env: os.Environ()}, "codex", home, t.TempDir())
	login := adapter.Login{Machine: machine}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	caps, err := codex.Adapter{}.Capabilities(ctx, login)
	if err != nil || caps.Warning != "" || len(caps.Modes) != 1 {
		t.Fatalf("Capabilities() = %+v, %v", caps, err)
	}
	windows := map[string]int{}
	for _, model := range caps.Models {
		windows[model.ID] = model.ContextWindowTokens
	}
	// Each window is the share of it Codex uses; gpt-mini's came from the
	// debug catalog.
	if windows["gpt-big"] != 380000 || windows["gpt-mini"] != 115200 {
		t.Fatalf("context windows = %v", windows)
	}

	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(`{"auth_mode":"chatgpt","tokens":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	profile, err := codex.Adapter{}.DescribeAccount(ctx, login)
	if err != nil || profile.Email != "ana@example.test" || profile.Plan != "pro" {
		t.Fatalf("DescribeAccount() = %+v, %v", profile, err)
	}
	quotas, err := codex.Adapter{}.ReadQuota(ctx, login)
	if err != nil || len(quotas) == 0 || quotas[0].UsedPercent == nil || *quotas[0].UsedPercent != 42 {
		t.Fatalf("ReadQuota() = %+v, %v", quotas, err)
	}

	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte(`{"OPENAI_API_KEY":"sk-test"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (codex.Adapter{}).DescribeAccount(ctx, login); !errors.Is(err, codex.ErrNotASubscription) {
		t.Fatalf("DescribeAccount(API key) = %v", err)
	}
}
