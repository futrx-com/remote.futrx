package tests

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness"
	harnesscompaction "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/compaction"
	"strings"
	"sync"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run/service"
)

// runtimeAgent is a receiver whose every run follows script. Its call
// argument counts runs from 1.
type runtimeAgent struct {
	id       harnessservice.ProviderID
	cfg      harnesscompaction.Config
	script   func(ctx context.Context, call int, req harnessservice.RunRequest, emit func(harnessservice.Event)) error
	requests []harnessservice.RunRequest
}

func (p *runtimeAgent) ID() harnessservice.ProviderID { return p.id }
func (p *runtimeAgent) Capabilities(context.Context, harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return harnessservice.Capabilities{Provider: p.id}, nil
}
func (p *runtimeAgent) HistoryInput(history harness.History, prompt string) (string, string, error) {
	return harnessservice.PromptWithHistory(history, prompt)
}
func (p *runtimeAgent) CompactionConfig() harnesscompaction.Config { return p.cfg }
func (p *runtimeAgent) Run(ctx context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	p.requests = append(p.requests, req)
	if p.script == nil {
		emit(harnessservice.Event{Type: harnessservice.EventInputAccepted, Status: "ack"})
		emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
		return nil
	}
	return p.script(ctx, len(p.requests), req, emit)
}

// completes is a script whose runs are accepted and complete.
func completes(_ context.Context, _ int, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	emit(harnessservice.Event{Type: harnessservice.EventInputAccepted, Status: "ack"})
	emit(harnessservice.Event{Type: harnessservice.EventRunCompleted})
	return nil
}

// runtimeRig runs prompts on one codex chat whose store has a scripted
// conversation runtime.
type runtimeRig struct {
	t         *testing.T
	chats     *runtimeChats
	registry  *harnessservice.Registry
	agent     *runtimeAgent
	meta      chat.Meta
	transient []chat.Event
}

func newRuntimeRig(t *testing.T, meta chat.Meta, queue ...chat.PreparedRun) *runtimeRig {
	t.Helper()
	if meta.ID == "" {
		meta.ID = "abcdef123456"
	}
	if meta.Provider == "" {
		meta.Provider = chat.ProviderCodex
	}
	chats := newRuntimeChats(queue...)
	created, err := chats.Create(context.Background(), meta)
	if err != nil {
		t.Fatal(err)
	}
	agent := &runtimeAgent{id: harnessservice.ProviderCodex}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(agent); err != nil {
		t.Fatal(err)
	}
	return &runtimeRig{t: t, chats: chats, registry: registry, agent: agent, meta: created}
}

// run starts one prompt and waits until the chat is idle again.
func (r *runtimeRig) run(options ...service.Option) (service.RunHandle, service.RunResult) {
	r.t.Helper()
	svc := service.New(r.chats, nil, nil, r.registry, options...)
	handle, err := svc.Start(service.StartInput{ChatID: r.meta.ID, Prompt: "continue"}, func(ev chat.Event) { r.transient = append(r.transient, ev) })
	if err != nil {
		return handle, service.RunResult{Err: err}
	}
	return handle, awaitIdle(r.t, handle)
}

// events returns the chat's stored events.
func (r *runtimeRig) events() []chat.Event {
	events, err := r.chats.ReadEvents(context.Background(), r.meta.ID)
	if err != nil {
		r.t.Fatal(err)
	}
	return events
}

func TestRuntimeRunRecordsAcceptanceAndOutcome(t *testing.T) {
	rig := newRuntimeRig(t, chat.Meta{AccountID: "acct"}, chat.PreparedRun{
		ResumeID: "native-0", NativeCheckpoint: "cp-0", NativeConversationID: "conv", History: harness.History{ThroughSeq: 3},
	})
	rig.agent.script = func(_ context.Context, _ int, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
		emit(harnessservice.Event{Type: harnessservice.EventSessionUpdated, SessionID: "native-1"})
		emit(harnessservice.Event{Type: harnessservice.EventInputAccepted, SessionID: "native-1", Status: "ack"})
		emit(harnessservice.Event{Type: harnessservice.EventAssistantTextDelta, Text: "hi"})
		emit(harnessservice.Event{Type: harnessservice.EventRunCompleted, ContextTokens: 42, NativeCheckpoint: "turn-1"})
		return nil
	}
	handle, result := rig.run()
	if result.Err != nil || result.Output != "hi" {
		t.Fatalf("result = %+v", result)
	}
	req := rig.agent.requests[0]
	if req.ResumeID != "native-0" || !req.Fork || req.NativeCheckpoint != "cp-0" || req.NativeConversationID != "conv" || !req.TrackInputAcceptance || req.AccountID != "acct" {
		t.Fatalf("request = %+v", req)
	}
	prep := rig.chats.preparations[0]
	if prep.ChatID != rig.meta.ID || prep.RunID != handle.TurnID || prep.Provider != harnessservice.ProviderCodex || prep.AccountID != "acct" || prep.ForceFresh || !prep.AllowNativeFork || prep.BoundInstructionsKey != "" {
		t.Fatalf("preparation = %+v", prep)
	}
	if len(rig.chats.methods) != 1 || rig.chats.methods[0] != harnessservice.PromptContextDelivery {
		t.Fatalf("methods = %v", rig.chats.methods)
	}
	if len(rig.chats.acceptances) != 1 || rig.chats.acceptances[0] != (chat.InputAcceptance{NativeSessionID: "native-1", Evidence: "ack"}) {
		t.Fatalf("acceptances = %+v", rig.chats.acceptances)
	}
	want := chat.RunOutcome{Status: "completed", ContextTokens: 42, NativeSessionID: "native-1", NativeCheckpoint: "turn-1"}
	if len(rig.chats.outcomes) != 1 || rig.chats.outcomes[0] != want {
		t.Fatalf("outcomes = %+v", rig.chats.outcomes)
	}
}

func TestRuntimeRunReportsEachOutcome(t *testing.T) {
	problem := errors.New("socket closed")
	for _, tc := range []struct {
		name   string
		script func(context.Context, int, harnessservice.RunRequest, func(harnessservice.Event)) error
		setup  func(*runtimeChats)
		status string
		err    error
		calls  int
	}{
		{name: "failed", status: "failed", err: harnessservice.ErrRunFailed, script: func(_ context.Context, _ int, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
			emit(harnessservice.Event{Type: harnessservice.EventInputAccepted})
			emit(harnessservice.Event{Type: harnessservice.EventRunFailed, Message: "boom"})
			return harnessservice.ErrRunFailed
		}},
		{name: "interrupted", status: "interrupted", script: func(_ context.Context, _ int, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
			emit(harnessservice.Event{Type: harnessservice.EventInputAccepted})
			emit(harnessservice.Event{Type: harnessservice.EventRunInterrupted})
			return nil
		}},
		{name: "unverified", status: "unverified", err: harness.ErrUnverifiedSession, script: func(context.Context, int, harnessservice.RunRequest, func(harnessservice.Event)) error {
			return harness.ErrUnverifiedSession
		}},
		{name: "uncertain", status: "uncertain", script: func(_ context.Context, _ int, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
			emit(harnessservice.Event{Type: harnessservice.EventInputAccepted})
			emit(harnessservice.Event{Type: harnessservice.EventAssistantTextDelta, Text: "partial"})
			return nil
		}},
		{name: "missing after acceptance is not retried", status: "failed", calls: 1, script: func(_ context.Context, _ int, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
			emit(harnessservice.Event{Type: harnessservice.EventInputAccepted})
			return harnessservice.ErrSessionNotFound
		}},
		{name: "acceptance not recorded", status: "failed", err: problem, setup: func(c *runtimeChats) { c.acceptErr = problem }, script: func(ctx context.Context, _ int, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
			emit(harnessservice.Event{Type: harnessservice.EventInputAccepted})
			return ctx.Err()
		}},
		{name: "outcome not recorded", status: "completed", err: problem, setup: func(c *runtimeChats) { c.finishErr = problem }, script: completes},
		{name: "transport failure", status: "failed", err: problem, script: func(_ context.Context, _ int, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
			emit(harnessservice.Event{Type: harnessservice.EventInputAccepted})
			return problem
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newRuntimeRig(t, chat.Meta{}, chat.PreparedRun{ResumeID: "native"})
			rig.agent.script = tc.script
			if tc.setup != nil {
				tc.setup(rig.chats)
			}
			_, result := rig.run()
			if len(rig.chats.outcomes) != 1 || rig.chats.outcomes[0].Status != tc.status {
				t.Fatalf("outcomes = %+v", rig.chats.outcomes)
			}
			if tc.err != nil && !errors.Is(result.Err, tc.err) {
				t.Fatalf("result error = %v, want %v", result.Err, tc.err)
			}
			if tc.calls != 0 && (len(rig.agent.requests) != tc.calls || errors.Is(result.Err, harnessservice.ErrSessionNotFound)) {
				t.Fatalf("calls = %d, err = %v", len(rig.agent.requests), result.Err)
			}
		})
	}
}

func TestRuntimeCancelInterruptsTheRun(t *testing.T) {
	// A stopped provider returns the cancellation, or the error of a command
	// the stop killed, such as a container check.
	for name, stopErr := range map[string]func(context.Context) error{
		"cancellation":   func(ctx context.Context) error { return ctx.Err() },
		"killed command": func(context.Context) error { return errors.New("start container: lxc info: signal: killed") },
	} {
		t.Run(name, func(t *testing.T) { testRuntimeCancelInterruptsTheRun(t, stopErr) })
	}
}

func testRuntimeCancelInterruptsTheRun(t *testing.T, stopErr func(context.Context) error) {
	rig := newRuntimeRig(t, chat.Meta{})
	started := make(chan struct{})
	rig.agent.script = func(ctx context.Context, _ int, _ harnessservice.RunRequest, emit func(harnessservice.Event)) error {
		emit(harnessservice.Event{Type: harnessservice.EventInputAccepted})
		close(started)
		<-ctx.Done()
		return stopErr(ctx)
	}
	recorder := &runAuditRecorder{}
	svc := service.New(rig.chats, nil, nil, rig.registry, service.WithAudit(recorder))
	handle, err := svc.Start(service.StartInput{ChatID: rig.meta.ID, Prompt: "long task"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	if !svc.CancelPrompt(context.Background(), rig.meta.ID) {
		t.Fatal("active run was not cancelled")
	}
	if result := awaitIdle(t, handle); result.Err == nil {
		t.Fatal("a stopped run reported success")
	}
	if svc.CancelPrompt(context.Background(), rig.meta.ID) {
		t.Fatal("an idle chat reported a cancelled run")
	}
	if len(rig.chats.outcomes) != 1 || rig.chats.outcomes[0].Status != "interrupted" {
		t.Fatalf("outcomes = %+v", rig.chats.outcomes)
	}
	// A stop the user asked for is not stored as an error.
	for _, event := range rig.events() {
		if event.Type == "error" {
			t.Fatalf("stored error after a stop: %q", event.Message)
		}
	}
	var cancels []any
	for _, entry := range recorder.snapshot() {
		if entry.Action == audit.ActionAgentRunCancel {
			cancels = append(cancels, entry.Meta["canceled"])
		}
	}
	if len(cancels) != 2 || cancels[0] != true || cancels[1] != false {
		t.Fatalf("cancel audit = %v", cancels)
	}
}

// A stop before the prompt reached the chat stores nothing and reports no
// error; the run gives the prompt back so the composer can restore it.
func TestRuntimeStopBeforeThePromptIsStoredGivesThePromptBack(t *testing.T) {
	rig := newRuntimeRig(t, chat.Meta{})
	preparing := make(chan struct{})
	rig.chats.prepareHook = func(ctx context.Context) error {
		close(preparing)
		<-ctx.Done()
		return ctx.Err()
	}
	var mu sync.Mutex
	var transient []chat.Event
	svc := service.New(rig.chats, nil, nil, rig.registry)
	handle, err := svc.Start(service.StartInput{ChatID: rig.meta.ID, Prompt: "long task"}, func(event chat.Event) {
		mu.Lock()
		defer mu.Unlock()
		transient = append(transient, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	<-preparing
	if !svc.CancelPrompt(context.Background(), rig.meta.ID) {
		t.Fatal("active run was not cancelled")
	}
	if result := awaitIdle(t, handle); !errors.Is(result.Err, context.Canceled) {
		t.Fatalf("result = %v", result.Err)
	}
	if events := rig.events(); len(events) != 0 {
		t.Fatalf("stored events = %+v, want none", events)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(transient) != 1 || transient[0].Type != "system" || transient[0].Subtype != run.PromptCanceledSubtype || transient[0].Text != "long task" {
		t.Fatalf("transient events = %+v, want only the canceled prompt", transient)
	}
}

func TestRuntimeMissingSessionRetriesFromTheSameHistory(t *testing.T) {
	for _, missing := range []error{harnessservice.ErrSessionNotFound, harnessservice.ErrNativeCheckpointUnavailable} {
		t.Run(missing.Error(), func(t *testing.T) {
			rig := newRuntimeRig(t, chat.Meta{CodexSessionID: "gone", ForkPending: true},
				chat.PreparedRun{ResumeID: "gone", NativeCheckpoint: "cp", History: harness.History{ThroughSeq: 7}},
				chat.PreparedRun{History: harness.History{Records: []harness.HistoryRecord{{Kind: "user", Text: "earlier"}}}},
			)
			rig.agent.script = func(ctx context.Context, call int, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
				if call == 1 {
					return missing
				}
				return completes(ctx, call, req, emit)
			}
			_, result := rig.run()
			if result.Err != nil || len(rig.agent.requests) != 2 {
				t.Fatalf("result = %v, calls = %d", result.Err, len(rig.agent.requests))
			}
			retry := rig.chats.preparations[1]
			if !retry.ForceFresh || retry.RestoreCheckpoint || retry.AllowNativeFork || retry.ThroughSeq == nil || *retry.ThroughSeq != 7 {
				t.Fatalf("retry preparation = %+v", retry)
			}
			if req := rig.agent.requests[1]; req.ResumeID != "" || req.Fork || req.NativeCheckpoint != "" || !strings.Contains(req.Prompt, "earlier") {
				t.Fatalf("retry request = %+v", req)
			}
			if got := rig.chats.outcomes; len(got) != 2 || got[0].Status != "unverified" || got[1].Status != "completed" {
				t.Fatalf("outcomes = %+v", got)
			}
			recovered := false
			for _, ev := range rig.events() {
				recovered = recovered || ev.Subtype == "session_recovered"
			}
			meta, _ := rig.chats.Get(context.Background(), rig.meta.ID)
			if !recovered || meta.CodexSessionID != "" || meta.ForkPending {
				t.Fatalf("recovered=%v meta=%+v", recovered, meta)
			}
		})
	}

	rig := newRuntimeRig(t, chat.Meta{}, chat.PreparedRun{ResumeID: "gone"})
	rig.agent.script = func(context.Context, int, harnessservice.RunRequest, func(harnessservice.Event)) error {
		rig.chats.prepareErr = errors.New("history unreadable")
		return harnessservice.ErrSessionNotFound
	}
	if _, result := rig.run(); result.Err == nil || !strings.Contains(result.Err.Error(), "history unreadable") {
		t.Fatalf("retry preparation failure: %v", result.Err)
	}
}

// importAudit answers which account ran an imported turn.
type importAudit struct {
	audit.Nop
	owners []string
	err    error
}

func (a importAudit) VisitQuery(_ context.Context, q audit.Query, visit func(audit.Entry) error) error {
	if a.err != nil {
		return a.err
	}
	target := audit.Target{Type: audit.TargetChat, ID: q.Target}
	// Entries for another turn, or without an account, say nothing.
	for _, meta := range []audit.Meta{{"runId": "other-run", "provider": "codex", "accountId": "x"}, {"runId": "import-run", "provider": "codex"}} {
		if err := visit(audit.Success(audit.ActionAgentRunComplete, target, meta)); err != nil {
			return err
		}
	}
	for _, owner := range a.owners {
		if err := visit(audit.Success(audit.ActionAgentRunComplete, target, audit.Meta{"runId": "import-run", "provider": "codex", "accountId": owner})); err != nil {
			return err
		}
	}
	return nil
}

func TestRuntimeImportedTurnsRunOnlyOnTheirOwnersAccount(t *testing.T) {
	imported := func(turn chat.ImportedTurn) chat.PreparedRun {
		return chat.PreparedRun{ResumeID: "original", ImportedTurn: &turn}
	}
	turn := chat.ImportedTurn{TurnID: "import-run", CompletedAt: 1_700_000_000_000}
	for _, tc := range []struct {
		name        string
		prepared    []chat.PreparedRun
		audit       audit.Recorder
		script      func(context.Context, int, harnessservice.RunRequest, func(harnessservice.Event)) error
		err         error
		calls       int
		accountHome bool
	}{
		{name: "recorded owner", prepared: []chat.PreparedRun{imported(chat.ImportedTurn{AccountID: "acct"})}, calls: 1},
		{name: "owner proven by audit", prepared: []chat.PreparedRun{imported(turn)}, audit: importAudit{owners: []string{"acct"}}, calls: 1},
		{name: "owner unknown", prepared: []chat.PreparedRun{imported(turn)}, calls: 1, accountHome: true},
		{name: "another owner", prepared: []chat.PreparedRun{imported(turn)}, audit: importAudit{owners: []string{"other"}}, err: harness.ErrUnverifiedSession},
		{name: "conflicting owners", prepared: []chat.PreparedRun{imported(turn)}, audit: importAudit{owners: []string{"acct", "other"}}, err: harness.ErrUnverifiedSession},
		{name: "audit unreadable", prepared: []chat.PreparedRun{imported(turn)}, audit: importAudit{err: errors.New("audit read failed")}, err: errors.New("audit read failed")},
		{name: "cannot fork", prepared: []chat.PreparedRun{imported(chat.ImportedTurn{AccountID: "acct", CannotFork: true})}, err: harness.ErrUnverifiedSession},
		{name: "missing imported session", prepared: []chat.PreparedRun{imported(chat.ImportedTurn{AccountID: "acct"})}, calls: 1, err: harness.ErrUnverifiedSession,
			script: func(context.Context, int, harnessservice.RunRequest, func(harnessservice.Event)) error {
				return harnessservice.ErrSessionNotFound
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rig := newRuntimeRig(t, chat.Meta{AccountID: "acct"}, tc.prepared...)
			if tc.script != nil {
				rig.agent.script = tc.script
			}
			var options []service.Option
			if tc.audit != nil {
				options = append(options, service.WithAudit(tc.audit))
			}
			_, result := rig.run(options...)
			if tc.err == nil && result.Err != nil || tc.err != nil && (result.Err == nil || !errors.Is(result.Err, tc.err) && !strings.Contains(result.Err.Error(), tc.err.Error())) {
				t.Fatalf("result = %v, want %v", result.Err, tc.err)
			}
			if len(rig.agent.requests) != tc.calls {
				t.Fatalf("calls = %d, want %d", len(rig.agent.requests), tc.calls)
			}
			if tc.calls > 0 && rig.agent.requests[0].RequireAccountHome != tc.accountHome {
				t.Fatalf("account home = %v", rig.agent.requests[0].RequireAccountHome)
			}
		})
	}

	// When the giver owns the imported session, the receiver starts fresh
	// from the owner's retained history.
	giver := chat.PreparedRun{ResumeID: "original", ImportedTurn: &turn, History: harness.History{AfterSeq: 2, ThroughSeq: 9},
		Source: &chat.NativeSource{Provider: harnessservice.ProviderCodex, AccountID: "owner", EvidenceSeq: 5}}
	rig := newRuntimeRig(t, chat.Meta{AccountID: "acct"}, giver, chat.PreparedRun{})
	if _, result := rig.run(service.WithAudit(importAudit{owners: []string{"owner"}})); result.Err != nil {
		t.Fatal(result.Err)
	}
	if retry := rig.chats.preparations[1]; len(rig.agent.requests) != 1 || !retry.ForceFresh || retry.RestoreCheckpoint || *retry.ThroughSeq != 9 {
		t.Fatalf("fresh receiver: calls=%d preparation=%+v", len(rig.agent.requests), retry)
	}
}

func TestRuntimeNativeOverflowRestoresTheCheckpointOnce(t *testing.T) {
	giver := &giverAgent{id: harnessservice.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"long giver history"}]`), compacted: json.RawMessage(`[{"type":"compaction","summary":"short"}]`)}
	source := &chat.NativeSource{Provider: harnessservice.ProviderClaude, AccountID: "giver", SessionID: "giver-session", Model: "giver-model"}
	rig := newRuntimeRig(t, chat.Meta{AccountID: "acct", ForkPending: true},
		chat.PreparedRun{ResumeID: "receiver", Source: source, History: harness.History{ThroughSeq: 6}},
		chat.PreparedRun{ResumeID: "receiver", NativeCheckpoint: "cp", NativeConversationID: "conv", Source: source, History: harness.History{ThroughSeq: 6}},
	)
	if err := rig.registry.Register(giver); err != nil {
		t.Fatal(err)
	}
	rig.agent.cfg = harnesscompaction.Config{IsContextLimit: harnesscompaction.NativeLimit}
	rig.agent.script = func(ctx context.Context, call int, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
		if call == 1 {
			emit(harnessservice.Event{Type: harnessservice.EventRunFailed, Message: "prompt is too long: 9 > 8"})
			return harnessservice.ErrRunFailed
		}
		emit(harnessservice.Event{Type: harnessservice.EventInputAccepted})
		emit(harnessservice.Event{Type: harnessservice.EventRunCompleted, Usage: json.RawMessage(`{"input_tokens":2}`)})
		return nil
	}
	ledger := &recordingLedger{}
	progress := &recordedProgress{}
	compaction := service.NewCompaction(service.CompactionDependencies{Providers: rig.registry, Progress: progress})
	handle, result := rig.run(service.WithUsageRecorder(ledger), service.WithCompaction(compaction))
	if result.Err != nil || len(rig.agent.requests) != 2 || len(giver.compacts) != 1 {
		t.Fatalf("result = %v, calls = %d, compactions = %d", result.Err, len(rig.agent.requests), len(giver.compacts))
	}
	retry := rig.chats.preparations[1]
	if retry.ForceFresh || !retry.RestoreCheckpoint || retry.AllowNativeFork || *retry.ThroughSeq != 6 {
		t.Fatalf("retry preparation = %+v", retry)
	}
	if req := rig.agent.requests[1]; !strings.Contains(req.Prompt, "short") || req.NativeCheckpoint != "cp" || !req.Fork || req.NativeConversationID != "conv" {
		t.Fatalf("retry request = %+v", req)
	}
	if rig.chats.methods[1] != "native_context_v2" || progress.begun != 1 || progress.ended != 1 {
		t.Fatalf("methods = %v", rig.chats.methods)
	}
	// The giver's compaction is billed as its own run with the giver's model.
	if len(ledger.events) != 2 || ledger.events[0].Model != "giver-model" || ledger.events[0].RunID == handle.TurnID || ledger.events[1].RunID != handle.TurnID {
		t.Fatalf("ledger = %+v", ledger.events)
	}
	for _, ev := range rig.events() {
		if ev.Type == "error" {
			t.Fatalf("a handled overflow reached the chat: %+v", ev)
		}
	}
}

func TestRuntimeRefusesWhatItCannotDeliver(t *testing.T) {
	rig := newRuntimeRig(t, chat.Meta{})
	rig.chats.prepareErr = errors.New("history unreadable")
	if _, result := rig.run(); result.Err == nil || len(rig.agent.requests) != 0 || len(rig.transient) == 0 || rig.transient[0].Message != "history unreadable" {
		t.Fatalf("preparation failure: %v %+v", result.Err, rig.transient)
	}

	rig = newRuntimeRig(t, chat.Meta{})
	rig.chats.recordErr = errors.New("input not recorded")
	if _, result := rig.run(); result.Err == nil || !strings.Contains(result.Err.Error(), "input not recorded") || len(rig.agent.requests) != 0 {
		t.Fatalf("record failure: %v", result.Err)
	}

	// A provider without history delivery cannot run on a runtime.
	plain := newMemoryChats()
	meta, _ := plain.Create(context.Background(), chat.Meta{ID: "abcdef12", Provider: chat.ProviderCodex})
	provider := &usageProvider{}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(noHistoryProvider{provider}); err != nil {
		t.Fatal(err)
	}
	runtime := newRuntimeChats()
	handle, err := service.New(plain, nil, nil, registry, service.WithConversationRuntime(runtime)).Start(service.StartInput{ChatID: meta.ID, Prompt: "go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := awaitIdle(t, handle); result.Err == nil || !strings.Contains(result.Err.Error(), "does not implement conversation history delivery") {
		t.Fatalf("no history delivery: %v", result.Err)
	}

	// A run whose events cannot be saved stops before the provider runs.
	rig = newRuntimeRig(t, chat.Meta{})
	rig.chats.appendErr = errors.New("disk full")
	if _, result := rig.run(); !errors.Is(result.Err, rig.chats.appendErr) || len(rig.agent.requests) != 0 {
		t.Fatalf("persistence failure: %v, calls = %d", result.Err, len(rig.agent.requests))
	}
}

// noHistoryProvider is a provider that cannot deliver conversation history.
type noHistoryProvider struct{ inner *usageProvider }

func (p noHistoryProvider) ID() harnessservice.ProviderID { return harnessservice.ProviderCodex }
func (p noHistoryProvider) Capabilities(ctx context.Context, req harnessservice.CapabilityRequest) (harnessservice.Capabilities, error) {
	return p.inner.Capabilities(ctx, req)
}
func (p noHistoryProvider) Run(ctx context.Context, req harnessservice.RunRequest, emit func(harnessservice.Event)) error {
	return p.inner.Run(ctx, req, emit)
}

// rulesProjects resolves one project for its instructions.
type rulesProjects struct {
	meta project.Meta
	err  error
}

func (p rulesProjects) Get(context.Context, project.ID) (project.Meta, error) {
	return p.meta, p.err
}
func (p rulesProjects) Start(context.Context, project.ID) (project.Meta, error) {
	return p.meta, p.err
}
func (p rulesProjects) ListSecrets(context.Context, project.ID) ([]project.Secret, error) {
	return nil, nil
}

func TestProjectRunsGetPlatformAndWorkspaceInstructions(t *testing.T) {
	readRules := func(cwd string) (string, error) {
		if cwd != "/srv/projects/my-project/workspace" {
			return "", errors.New("wrong workspace " + cwd)
		}
		return "workspace rules", nil
	}
	projects := rulesProjects{meta: project.Meta{Cwd: "/srv/projects/my-project/workspace", Slug: "my-project"}}
	policy := testHarnessPolicy{"codex": {ID: harnessservice.ProviderCodex, Features: harnessmodule.Features{Sessions: harnessmodule.SessionSupport{Resume: true, Fork: true, BindsInstructions: true}}}}
	chats := newRuntimeChats()
	meta, _ := chats.Create(context.Background(), chat.Meta{ID: "abcdef12", Provider: chat.ProviderCodex, ProjectID: "p1", Cwd: "/srv/projects/my-project/workspace"})
	agent := &runtimeAgent{id: harnessservice.ProviderCodex}
	registry := harnessservice.NewRegistry()
	if err := registry.Register(agent); err != nil {
		t.Fatal(err)
	}
	svc := service.New(chats, projects, nil, registry, service.WithHarnessPolicy(policy), service.WithProjectInstructions("platform", readRules))
	handle, err := svc.Start(service.StartInput{ChatID: meta.ID, Prompt: "go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result := awaitIdle(t, handle); result.Err != nil {
		t.Fatal(result.Err)
	}
	req := agent.requests[0]
	if req.Cwd != harnessservice.ProjectWorkspacePath || req.Instructions.Platform != "platform\nProject slug: my-project" || req.Instructions.Workspace != "workspace rules" {
		t.Fatalf("request = %+v", req)
	}
	if key := chats.preparations[0].BoundInstructionsKey; len(key) != 64 {
		t.Fatalf("bound instructions key = %q", key)
	}
	for guide, want := range map[string]string{
		"":                 "platform\nProject slug: my-project",
		"Secrets of p1: A": "platform\nProject slug: my-project\n\nSecrets of p1: A",
	} {
		// The order of the options does not matter.
		handle, err := service.New(chats, projects, nil, registry, service.WithSecretGuide(func(_ context.Context, id project.ID) string {
			if id != "p1" {
				t.Errorf("asked for the secrets of %q", id)
			}
			return guide
		}), service.WithHarnessPolicy(policy), service.WithProjectInstructions("platform", readRules)).Start(service.StartInput{ChatID: meta.ID, Prompt: "go"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if result := awaitIdle(t, handle); result.Err != nil {
			t.Fatal(result.Err)
		}
		if got := agent.requests[len(agent.requests)-1].Instructions.Platform; got != want {
			t.Fatalf("instructions = %q, want %q", got, want)
		}
	}

	for name, projects := range map[string]rulesProjects{
		"resolve project instructions": {err: project.ErrNotFound},
		"read /workspace/AGENTS.md":    {meta: project.Meta{Cwd: "/elsewhere"}},
	} {
		var transient []chat.Event
		handle, err := service.New(chats, projects, nil, registry, service.WithProjectInstructions("platform", readRules)).Start(service.StartInput{ChatID: meta.ID, Prompt: "go"}, func(ev chat.Event) { transient = append(transient, ev) })
		if err != nil {
			t.Fatal(err)
		}
		if result := awaitIdle(t, handle); result.Err == nil || !strings.Contains(result.Err.Error(), name) || len(transient) != 1 {
			t.Fatalf("%s: %v %+v", name, result.Err, transient)
		}
	}

	// Without a runtime that binds the rules to a session, a provider that
	// binds instructions starts fresh with the visible history.
	plain := newMemoryChats()
	meta, _ = plain.Create(context.Background(), chat.Meta{ID: "abcdef12", Provider: chat.ProviderCodex, ProjectID: "p1", CodexSessionID: "bound"})
	if _, err := plain.AppendEvent(context.Background(), meta.ID, chat.Event{Type: "user", Text: "earlier question"}); err != nil {
		t.Fatal(err)
	}
	handle, err = service.New(plain, projects, nil, registry, service.WithHarnessPolicy(policy), service.WithProjectInstructions("platform", readRules)).Start(service.StartInput{ChatID: meta.ID, Prompt: "go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	awaitIdle(t, handle)
	if req := agent.requests[len(agent.requests)-1]; req.ResumeID != "" || !strings.Contains(req.Prompt, "earlier question") {
		t.Fatalf("fresh request = %+v", req)
	}
}

func TestHostChatsRunInTheirFolderOrTheHomeFolder(t *testing.T) {
	for _, tc := range []struct{ cwd, home, want string }{
		{"/srv/chat", "/home/remote", "/srv/chat"},
		{"", "/home/remote", "/home/remote"},
		{"", "", "/root"},
	} {
		chats := newMemoryChats()
		meta, _ := chats.Create(context.Background(), chat.Meta{ID: "abcdef12", Provider: chat.ProviderCodex, Cwd: tc.cwd})
		agent := &scriptedProvider{id: harnessservice.ProviderCodex, events: []harnessservice.Event{{Type: harnessservice.EventRunCompleted}}}
		registry := harnessservice.NewRegistry()
		if err := registry.Register(agent); err != nil {
			t.Fatal(err)
		}
		handle, err := service.New(chats, nil, nil, registry, service.WithHomeDir(tc.home)).Start(service.StartInput{ChatID: meta.ID, Prompt: "go"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		awaitIdle(t, handle)
		if got := agent.requests[0].Cwd; got != tc.want {
			t.Fatalf("cwd = %q, want %q", got, tc.want)
		}
	}
}

func TestStartRefusesWhatItCannotAdmit(t *testing.T) {
	chats := newMemoryChats()
	registry := harnessservice.NewRegistry()
	release := make(chan struct{})
	provider := &applicationPromptProvider{started: make(chan struct{}), release: release}
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	recorder := &runAuditRecorder{}
	svc := service.New(chats, nil, nil, registry, service.WithAudit(recorder))
	var transient chat.Event
	if _, err := svc.Start(service.StartInput{ChatID: "missing0"}, func(ev chat.Event) { transient = ev }); !errors.Is(err, chat.ErrNotFound) || transient.Type != "error" {
		t.Fatalf("missing chat: %v %+v", err, transient)
	}
	repair, _ := chats.Create(context.Background(), chat.Meta{ID: "aaaa0001", Provider: chat.ProviderCodex, SetupRepair: true})
	if _, err := svc.Start(service.StartInput{ChatID: repair.ID}, nil); err == nil || !strings.Contains(err.Error(), "setup recovery requires a project") {
		t.Fatalf("repair without a project: %v", err)
	}

	work, _ := chats.Create(context.Background(), chat.Meta{ID: "aaaa0002", Provider: chat.ProviderCodex, ProjectID: "p1"})
	projectRepair, _ := chats.Create(context.Background(), chat.Meta{ID: "aaaa0003", Provider: chat.ProviderCodex, ProjectID: "p1", SetupRepair: true})
	input := service.StartInput{ChatID: work.ID, Prompt: "work", Actor: service.Actor{Email: "Owner@Example.com"}, ApplicationInstanceID: "instance", ApplicationID: "app", ApplicationRequestID: "request"}
	handle, err := svc.Start(input, nil)
	if err != nil {
		t.Fatal(err)
	}
	<-provider.started
	if !svc.ProjectBusy("p1") || svc.ProjectBusy("p2") {
		t.Fatal("project activity")
	}
	if _, err := svc.Start(service.StartInput{ChatID: projectRepair.ID}, nil); !errors.Is(err, project.ErrProjectBusy) {
		t.Fatalf("repair in a busy project: %v", err)
	}
	if _, err := svc.Start(input, nil); !errors.Is(err, run.ErrPromptAlreadyRunning) {
		t.Fatalf("second run: %v", err)
	}
	close(release)
	awaitIdle(t, handle)
	if svc.ProjectBusy("p1") {
		t.Fatal("a finished run kept its project busy")
	}
	var refused *audit.Entry
	entries := recorder.snapshot()
	for i, entry := range entries {
		if entry.Action == audit.ActionAgentRunStart && !entry.OK {
			refused = &entries[i]
		}
	}
	if refused == nil || refused.Actor.Email != "owner@example.com" || refused.Meta["projectId"] != "p1" || refused.Meta["provider"] != "codex" ||
		refused.Meta["applicationInstanceId"] != "instance" || refused.Meta["applicationRequestId"] != "request" {
		t.Fatalf("refused start audit = %+v", refused)
	}
}
