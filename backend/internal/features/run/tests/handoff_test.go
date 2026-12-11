package tests

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/run"
	"github.com/futrx-com/remote.futrx.com/internal/features/run/service"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
)

// giverAgent is a harness whose native session can be read or compacted.
type giverAgent struct {
	id                  harness.ProviderID
	rows, compacted     json.RawMessage
	readErr, compactErr error
	readEvents          []harness.Event
	noExport            bool
	reads, compacts     []harness.RunRequest
}

func (g *giverAgent) ID() harness.ProviderID { return g.id }
func (g *giverAgent) Capabilities(context.Context, harness.CapabilityRequest) (harness.Capabilities, error) {
	return harness.Capabilities{}, nil
}
func (g *giverAgent) Run(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
	switch req.ContextOperation {
	case harness.ReadContext:
		g.reads = append(g.reads, req)
		if g.readEvents != nil {
			for _, ev := range g.readEvents {
				emit(ev)
			}
			return g.readErr
		}
		if g.readErr != nil {
			return g.readErr
		}
		emit(harness.Event{Type: harness.EventNativeContext, Data: g.rows})
	case harness.CompactContext:
		g.compacts = append(g.compacts, req)
		if g.compactErr != nil {
			return g.compactErr
		}
		emit(harness.Event{Type: harness.EventNativeContext, Data: g.compacted, Usage: json.RawMessage(`{"input_tokens":3}`)})
	default:
		return errors.New("giver asked to run a turn")
	}
	emit(harness.Event{Type: harness.EventRunCompleted})
	return nil
}
func (g *giverAgent) CompactionConfig() service.CompactionConfig {
	if g.noExport {
		return service.CompactionConfig{}
	}
	return service.CompactionConfig{NewCompactor: service.NativeSession(g.Run)}
}

// receiverAgent renders each history the receiver is offered.
type receiverAgent struct {
	cfg     service.CompactionConfig
	render  func(conversation.History, string) (string, string, error)
	offered []conversation.History
}

func (r *receiverAgent) HistoryInput(history conversation.History, prompt string) (string, string, error) {
	r.offered = append(r.offered, history)
	if r.render != nil {
		return r.render(history, prompt)
	}
	return harness.PromptWithHistory(history, prompt)
}
func (r *receiverAgent) CompactionConfig() service.CompactionConfig { return r.cfg }

// handoffData is the native context a history hands over, or nil.
func handoffData(history conversation.History) json.RawMessage {
	if len(history.Records) == 0 {
		return nil
	}
	return history.Records[0].Data
}

// recordedProgress records the compaction status a handoff publishes.
type recordedProgress struct{ begun, ended int }

func (p *recordedProgress) BeginHandoffCompaction(chatservice.ID, chatservice.Provider, chatservice.Provider) func() {
	p.begun++
	return func() { p.ended++ }
}

type fixedAccount struct {
	account string
	err     error
}

func (a fixedAccount) Resolve(context.Context, harness.ProviderID, string) (string, error) {
	return a.account, a.err
}

// newGiverCompaction returns a Compaction that finds giver.
func newGiverCompaction(t *testing.T, giver *giverAgent, deps service.CompactionDependencies) *service.Compaction {
	t.Helper()
	registry := harness.NewRegistry()
	if err := registry.Register(giver); err != nil {
		t.Fatal(err)
	}
	deps.Providers = registry
	return service.NewCompaction(deps)
}

// fromGiver is a run that hands the chat over from giver's session.
func fromGiver(giver *giverAgent) chatservice.PreparedRun {
	return chatservice.PreparedRun{
		RunReference: chatservice.RunReference{ChatID: "abcd"},
		Source:       &chatservice.NativeSource{Provider: giver.id, AccountID: "giver", SessionID: "giver-session", Model: "giver-model"},
	}
}

// toReceiver is the receiver's request for the current prompt.
func toReceiver() harness.RunRequest {
	return harness.RunRequest{Provider: harness.ProviderCodex, AccountID: "receiver", Prompt: "continue", ProjectID: "p1", Cwd: "/workspace"}
}

// reduction hands rows from a giver that cannot compact them to a receiver
// that rejected them whole, so the receiver is offered them reduced. render
// sees the rows of each reduced candidate; the current request alone and the
// first, whole delivery are always accepted.
type reduction struct {
	t        *testing.T
	handoff  *service.Handoff
	prepared chatservice.PreparedRun
	receiver *receiverAgent
	dst      harness.RunRequest
	reducing bool
}

func newReduction(t *testing.T, rows json.RawMessage, cfg service.CompactionConfig, render func(json.RawMessage) (string, string, error)) *reduction {
	t.Helper()
	giver := &giverAgent{id: harness.ProviderClaude, rows: rows, compactErr: harness.ErrCompactionQuota}
	r := &reduction{t: t, prepared: fromGiver(giver), receiver: &receiverAgent{cfg: cfg}}
	r.receiver.render = func(history conversation.History, prompt string) (string, string, error) {
		if !r.reducing || len(history.Records) == 0 {
			return prompt, "", nil
		}
		return render(handoffData(history))
	}
	r.handoff = newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	if _, method, err := r.prepare(); err != nil || method != run.DirectContextDelivery {
		t.Fatalf("whole delivery: %q %v", method, err)
	}
	r.reject()
	r.reducing = true
	return r
}

// prepare offers the next candidate.
func (r *reduction) prepare() (string, string, error) {
	r.dst = toReceiver()
	return r.handoff.Prepare(context.Background(), r.prepared, &r.dst, r.receiver)
}

// reject reports that the receiver rejected the candidate before any work.
func (r *reduction) reject() {
	r.t.Helper()
	if !r.handoff.RetryAfterOverflow(harness.ErrContextLimit) {
		r.t.Fatal("native rejection was not retried")
	}
}

func TestHandoffDeliversGiverContextDirectlyWhenItFits(t *testing.T) {
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"giver turn"}]`)}
	progress := &recordedProgress{}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{Progress: progress}).NewHandoff(nil)
	receiver := &receiverAgent{}
	dst := toReceiver()
	input, method, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver)
	if err != nil || method != run.DirectContextDelivery || !strings.Contains(input, "giver turn") || strings.Count(input, "continue") != 1 {
		t.Fatalf("direct delivery: %q %q %v", input, method, err)
	}
	read := giver.reads[0]
	if len(giver.reads) != 1 || !read.Fork || read.ResumeID != "giver-session" || read.AccountID != "giver" || read.Model != "giver-model" ||
		read.ProjectID != "p1" || read.Preferences.SandboxPolicy != "readOnly" || read.Preferences.ApprovalPolicy != "never" {
		t.Fatalf("giver read: %+v", giver.reads)
	}
	if record := receiver.offered[1].Records[0]; record.Kind != "handoff_context" || record.Provider != "claude" || record.AccountID != "giver" {
		t.Fatalf("handoff record: %+v", record)
	}
	if progress.begun != 0 || len(giver.compacts) != 0 {
		t.Fatal("compacted a handoff that fit")
	}
	delivery := handoff.NewDelivery()
	if delivery.Observe(harness.Event{Type: harness.EventRunFailed, Subtype: "context_limit"}) {
		t.Fatal("a receiver without a limit classifier had its failure hidden")
	}
}

func TestHandoffCompactsGiverOnceAfterNativeRejection(t *testing.T) {
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"long direct export"}]`), compacted: json.RawMessage(`[{"type":"compaction","summary":"short"}]`)}
	progress := &recordedProgress{}
	var usage []harness.Event
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{Progress: progress}).NewHandoff(func(_ context.Context, src chatservice.NativeSource) func(harness.Event) {
		return func(ev harness.Event) { usage = append(usage, ev) }
	})
	receiver := &receiverAgent{cfg: service.CompactionConfig{IsContextLimit: service.NativeLimit}}
	prepared := fromGiver(giver)
	prepared.History.AfterSeq, prepared.Source.EvidenceSeq, prepared.Source.NativeThroughSeq = 4, 9, 4
	prepared.ReadRetained = func(_ context.Context, after int64) ([]conversation.Record, error) {
		if after != 4 {
			t.Fatalf("retained after %d", after)
		}
		return []conversation.Record{{Kind: "user", Text: "retained tail"}}, nil
	}
	dst := toReceiver()
	if _, _, err := handoff.Prepare(context.Background(), prepared, &dst, receiver); err != nil {
		t.Fatal(err)
	}
	delivery := handoff.NewDelivery()
	if !delivery.Observe(harness.Event{Type: harness.EventRunFailed, Message: "prompt is too long: 9 > 8"}) {
		t.Fatal("native overflow was not recognised")
	}
	if err := delivery.Result(context.Background(), harness.ErrRunFailed); !errors.Is(err, harness.ErrContextLimit) || !handoff.RetryAfterOverflow(err) {
		t.Fatalf("overflow result: %v", err)
	}
	dst = toReceiver()
	input, method, err := handoff.Prepare(context.Background(), prepared, &dst, receiver)
	if err != nil || method != "native_context_v2" || !strings.Contains(input, "short") || !strings.Contains(input, "retained tail") || strings.Contains(input, "long direct export") {
		t.Fatalf("compacted delivery: %q %q %v", input, method, err)
	}
	if len(giver.compacts) != 1 || progress.begun != 1 || progress.ended != 1 {
		t.Fatalf("compactions=%d progress=%+v", len(giver.compacts), progress)
	}
	if len(usage) != 2 || usage[0].Provider != harness.ProviderClaude || usage[0].AccountID != "giver" {
		t.Fatalf("compaction usage: %+v", usage)
	}
	if handoff.RetryAfterOverflow(errors.New("other")) {
		t.Fatal("retried an unrelated failure")
	}
}

func TestHandoffRejectsARequestThatCannotFitAlone(t *testing.T) {
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"x"}]`)}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	receiver := &receiverAgent{render: func(conversation.History, string) (string, string, error) {
		return "", "", harness.ErrPromptTransportLimit
	}}
	dst := toReceiver()
	_, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver)
	if !errors.Is(err, harness.ErrPromptTransportLimit) || !strings.Contains(err.Error(), "current request does not fit") {
		t.Fatalf("oversized request: %v", err)
	}
	broken := errors.New("adapter failed")
	receiver.render = func(conversation.History, string) (string, string, error) { return "", "", broken }
	if _, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver); !errors.Is(err, broken) {
		t.Fatalf("adapter error: %v", err)
	}
	receiver.render = func(history conversation.History, prompt string) (string, string, error) {
		if len(history.Records) > 0 {
			return "", "", broken
		}
		return prompt, "", nil
	}
	if _, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver); !errors.Is(err, broken) {
		t.Fatalf("history adapter error: %v", err)
	}
}

func TestHandoffStagesHistoryOverTheTransportLimit(t *testing.T) {
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"large giver context"}]`)}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	receiver := &receiverAgent{cfg: service.CompactionConfig{NativeHistoryImport: true}, render: func(history conversation.History, prompt string) (string, string, error) {
		if len(history.Records) > 0 {
			return "", "", harness.ErrPromptTransportLimit
		}
		return prompt, "", nil
	}}
	dst := toReceiver()
	input, method, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver)
	if err != nil || method != harness.StagedContextDelivery || input != "continue" || !strings.Contains(dst.HistoryPrefix, "large giver context") {
		t.Fatalf("staged: %q %q %q %v", input, method, dst.HistoryPrefix, err)
	}
}

func TestRecoveryDeliversRetainedHistoryAsPromptContext(t *testing.T) {
	handoff := service.NewCompaction(service.CompactionDependencies{Providers: harness.NewRegistry()}).NewHandoff(nil)
	receiver := &receiverAgent{}
	prepared := chatservice.PreparedRun{History: conversation.History{Records: []conversation.Record{{Kind: "user", Text: "earlier question"}}}}
	dst := toReceiver()
	input, method, err := handoff.Prepare(context.Background(), prepared, &dst, receiver)
	if err != nil || method != harness.PromptContextDelivery || !strings.Contains(input, "earlier question") {
		t.Fatalf("recovery: %q %q %v", input, method, err)
	}
	for _, prepared := range []chatservice.PreparedRun{{}, prepared} {
		dst := toReceiver()
		dst.RequireAccountHome = true
		if input, _, err := handoff.Prepare(context.Background(), prepared, &dst, receiver); err != nil || !strings.Contains(input, "continue") {
			t.Fatalf("direct adapter delivery: %q %v", input, err)
		}
	}
}

func TestRecoveryOverflowReducesTheRetainedRange(t *testing.T) {
	handoff := service.NewCompaction(service.CompactionDependencies{Providers: harness.NewRegistry()}).NewHandoff(nil)
	records := []conversation.Record{
		{Kind: "user", Text: "oldest recovery message"},
		{Kind: "tool_call", ToolCallID: "pair", Name: "read_file"},
		{Kind: "tool_result", ToolCallID: "pair", Output: "large tool result"},
		{Kind: "assistant", Text: "newest retained message"},
	}
	receiver := &receiverAgent{render: func(history conversation.History, prompt string) (string, string, error) {
		text, _, err := harness.PromptWithHistory(history, prompt)
		if strings.Contains(text, "large tool result") || strings.Contains(text, "oldest recovery message") {
			return "", "", harness.ErrContextLimit
		}
		return text, "", err
	}}
	prepared := chatservice.PreparedRun{History: conversation.History{AfterSeq: 2, Records: records}}
	dst := toReceiver()
	input, method, err := handoff.Prepare(context.Background(), prepared, &dst, receiver)
	if err != nil || method != "native_context_reduced" || !strings.Contains(input, "newest retained message") || !strings.Contains(input, "read_file") || !strings.Contains(input, "tool output omitted") {
		t.Fatalf("reduced recovery: %q %q %v", input, method, err)
	}
	dst = toReceiver()
	dst.RequireAccountHome = true
	if _, _, err := handoff.Prepare(context.Background(), chatservice.PreparedRun{History: conversation.History{Records: records}}, &dst, &receiverAgent{}); err != nil {
		t.Fatalf("account home recovery is delivered as is: %v", err)
	}
}

func TestHandoffRequiringTheAccountHomeNeverReduces(t *testing.T) {
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"too large"}]`)}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	receiver := &receiverAgent{render: func(history conversation.History, prompt string) (string, string, error) {
		if len(history.Records) > 0 {
			return "", "", harness.ErrContextLimit
		}
		return prompt, "", nil
	}}
	dst := toReceiver()
	dst.RequireAccountHome = true
	if _, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver); !errors.Is(err, harness.ErrUnverifiedSession) {
		t.Fatalf("account home: %v", err)
	}
}

func TestGiverHistoryNeedsAVerifiedSource(t *testing.T) {
	rows := json.RawMessage(`[{"role":"user","content":"giver turn"}]`)
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		giver    giverAgent
		accounts service.AccountAccess
		mutate   func(*chatservice.PreparedRun, *harness.RunRequest)
		want     string
		wantErr  error
	}{
		{name: "account check fails", accounts: fixedAccount{err: errors.New("revoked")}, want: "revoked"},
		{name: "account changed", accounts: fixedAccount{account: "other"}, want: "original handoff account is unavailable"},
		{name: "no export and no retained turns", giver: giverAgent{noExport: true}, want: "no verified conversation history"},
		{name: "no export for the account home", giver: giverAgent{noExport: true}, mutate: func(_ *chatservice.PreparedRun, dst *harness.RunRequest) { dst.RequireAccountHome = true }, wantErr: harness.ErrUnverifiedSession},
		{name: "tail for the account home", mutate: func(p *chatservice.PreparedRun, dst *harness.RunRequest) {
			p.Source.EvidenceSeq, dst.RequireAccountHome = 5, true
		}, wantErr: harness.ErrUnverifiedSession},
		{name: "tail without a reader", mutate: func(p *chatservice.PreparedRun, _ *harness.RunRequest) { p.Source.EvidenceSeq = 5 }, want: "retained conversation history is unavailable"},
		{name: "empty tail", mutate: func(p *chatservice.PreparedRun, _ *harness.RunRequest) {
			p.Source.EvidenceSeq = 5
			p.ReadRetained = func(context.Context, int64) ([]conversation.Record, error) { return nil, nil }
		}, want: "cannot reconstruct the retained giver turn"},
		{name: "tail read fails", mutate: func(p *chatservice.PreparedRun, _ *harness.RunRequest) {
			p.Source.EvidenceSeq = 5
			p.ReadRetained = func(context.Context, int64) ([]conversation.Record, error) { return nil, errors.New("tail unreadable") }
		}, want: "tail unreadable"},
		{name: "export fails", giver: giverAgent{readErr: errors.New("socket closed")}, want: "claude native handoff export: socket closed"},
		{name: "invalid export", giver: giverAgent{rows: json.RawMessage(`[{}]`)}, want: "empty post-compaction item"},
		{name: "empty export", giver: giverAgent{rows: json.RawMessage(`[]`)}, want: "did not export a complete native context"},
		{name: "export without completion", giver: giverAgent{readEvents: []harness.Event{{Type: harness.EventNativeContext, Data: rows}}}, want: "did not export a complete native context"},
		{name: "export that starts work", giver: giverAgent{readEvents: []harness.Event{{Type: harness.EventToolStarted}, {Type: harness.EventNativeContext, Data: rows}, {Type: harness.EventRunCompleted}}}, want: "did not export a complete native context"},
		{name: "two exports", giver: giverAgent{readEvents: []harness.Event{{Type: harness.EventNativeContext, Data: rows}, {Type: harness.EventNativeContext, Data: rows}, {Type: harness.EventRunCompleted}}}, want: "did not export a complete native context"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			giver := tc.giver
			giver.id = harness.ProviderClaude
			if giver.rows == nil && giver.readEvents == nil {
				giver.rows = rows
			}
			handoff := newGiverCompaction(t, &giver, service.CompactionDependencies{Accounts: tc.accounts}).NewHandoff(nil)
			prepared, dst := fromGiver(&giver), toReceiver()
			if tc.mutate != nil {
				tc.mutate(&prepared, &dst)
			}
			_, _, err := handoff.Prepare(ctx, prepared, &dst, &receiverAgent{})
			if err == nil || (tc.wantErr != nil && !errors.Is(err, tc.wantErr)) || (tc.want != "" && !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("got %v, want %q %v", err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestMissingGiverExportFallsBackToTheRetainedRange(t *testing.T) {
	for _, tc := range []struct {
		name  string
		giver giverAgent
	}{
		{"session missing", giverAgent{readErr: harness.ErrSessionNotFound}},
		{"quota", giverAgent{readEvents: []harness.Event{{Type: harness.EventRunFailed, Subtype: "quota_limit"}}, readErr: harness.ErrRunFailed}},
		{"overflow", giverAgent{readEvents: []harness.Event{{Type: harness.EventError, Message: "context window exceeded"}}}},
		{"retrying errors are not terminal", giverAgent{readErr: harness.ErrCompactionUnavailable, readEvents: []harness.Event{{Type: harness.EventError, Status: "retrying", Subtype: "quota_limit"}}}},
		{"no export", giverAgent{noExport: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			giver := tc.giver
			giver.id = harness.ProviderClaude
			handoff := newGiverCompaction(t, &giver, service.CompactionDependencies{}).NewHandoff(nil)
			prepared := fromGiver(&giver)
			prepared.History.AfterSeq, prepared.Source.NativeThroughSeq, prepared.Source.EvidenceSeq = 2, 7, 9
			prepared.ReadRetained = func(_ context.Context, after int64) ([]conversation.Record, error) {
				if after != 2 {
					t.Fatalf("read retained after %d, want the receiver's bookmark", after)
				}
				return []conversation.Record{{Kind: "user", Text: "retained giver question"}}, nil
			}
			dst := toReceiver()
			input, _, err := handoff.Prepare(context.Background(), prepared, &dst, &receiverAgent{})
			if err != nil || !strings.Contains(input, "retained giver question") {
				t.Fatalf("fallback: %q %v", input, err)
			}
		})
	}
}

func TestHandoffStopsWhenTheContextIsCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"x"}]`)}
	giver.readEvents = []harness.Event{{Type: harness.EventNativeContext, Data: giver.rows}, {Type: harness.EventRunCompleted}}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	cancel()
	dst := toReceiver()
	if _, _, err := handoff.Prepare(ctx, fromGiver(giver), &dst, &receiverAgent{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled export: %v", err)
	}
}

func TestGiverCompactionFailureStopsTheHandoff(t *testing.T) {
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"too large"}]`), compactErr: errors.New("checkpoint mismatch")}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	receiver := &receiverAgent{render: func(history conversation.History, prompt string) (string, string, error) {
		if len(history.Records) > 0 {
			return "", "", harness.ErrContextLimit
		}
		return prompt, "", nil
	}}
	dst := toReceiver()
	if _, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver); err == nil || !strings.Contains(err.Error(), "checkpoint mismatch") {
		t.Fatalf("compaction failure: %v", err)
	}
}

func TestReceiverCompactionResumesTheCompactedTrial(t *testing.T) {
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"old"},{"role":"user","content":"new"}]`), compactErr: harness.ErrCompactionQuota}
	handoff := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	var probes []harness.RunRequest
	receiver := &receiverAgent{cfg: service.CompactionConfig{ProbeIncoming: func(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
		probes = append(probes, req)
		emit(harness.Event{Type: harness.EventNativeContext, SessionID: "trial", Data: json.RawMessage(`[{"type":"compaction"}]`)})
		emit(harness.Event{Type: harness.EventRunCompleted})
		return nil
	}}, render: func(history conversation.History, prompt string) (string, string, error) {
		if len(history.Records) > 0 {
			return "", "", harness.ErrContextLimit
		}
		return prompt, "", nil
	}}
	dst := toReceiver()
	dst.ResumeID, dst.NativeCheckpoint = "receiver-session", "receiver-turn"
	input, method, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver)
	if err != nil || method != harness.StagedContextDelivery || input != "continue" || dst.ResumeID != "trial" || !dst.RestoreCompactedSession || dst.Fork || dst.NativeCheckpoint != "" {
		t.Fatalf("receiver compaction: %q %q %+v %v", input, method, dst, err)
	}
	if len(probes) != 1 || probes[0].ContextOperation != harness.CompactIncomingContext || !probes[0].Fork || probes[0].Prompt != "" || !strings.Contains(probes[0].HistoryPrefix, "new") {
		t.Fatalf("probes: %+v", probes)
	}

	// A trial that does not export a new session is refused.
	receiver.cfg.ProbeIncoming = func(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
		emit(harness.Event{Type: harness.EventNativeContext, SessionID: req.ResumeID, Data: json.RawMessage(`[{"type":"compaction"}]`)})
		emit(harness.Event{Type: harness.EventRunCompleted})
		return nil
	}
	handoff = newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	dst = toReceiver()
	dst.ResumeID = "receiver-session"
	if _, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver); err == nil || !strings.Contains(err.Error(), "isolated compacted session") {
		t.Fatalf("shared trial session: %v", err)
	}

	// When nothing fits, the handoff stops.
	receiver.cfg.ProbeIncoming = func(context.Context, harness.RunRequest, func(harness.Event)) error { return harness.ErrContextLimit }
	handoff = newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
	dst = toReceiver()
	if _, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver); !errors.Is(err, run.ErrNoHistoryFits) {
		t.Fatalf("nothing fits: %v", err)
	}
}

func TestRecoveryCompactsOnTheReceiver(t *testing.T) {
	handoff := service.NewCompaction(service.CompactionDependencies{Providers: harness.NewRegistry()}).NewHandoff(nil)
	receiver := &receiverAgent{cfg: service.CompactionConfig{ProbeIncoming: func(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
		emit(harness.Event{Type: harness.EventNativeContext, SessionID: "recovered", Data: json.RawMessage(`[{"type":"compaction"}]`)})
		emit(harness.Event{Type: harness.EventRunCompleted})
		return nil
	}}, render: func(history conversation.History, prompt string) (string, string, error) {
		if len(history.Records) > 0 {
			return "", "", harness.ErrContextLimit
		}
		return prompt, "", nil
	}}
	prepared := chatservice.PreparedRun{ContextTokens: 10, History: conversation.History{Records: []conversation.Record{{Kind: "user", Text: "retained"}}}}
	dst := toReceiver()
	if _, method, err := handoff.Prepare(context.Background(), prepared, &dst, receiver); err != nil || method != harness.StagedContextDelivery || dst.ResumeID != "recovered" {
		t.Fatalf("recovery compaction: %q %v", method, err)
	}
}

func TestReceiverWindowIsMeasuredInItsProjectContainer(t *testing.T) {
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"one two three"}]`)}
	windows := &recordedWindows{window: 3}
	cfg := service.CompactionConfig{Tokenizer: func(string) service.TokenCounter { return wordCounter{} }}
	for _, tc := range []struct {
		name     string
		projects service.ProjectReader
		fits     bool
	}{
		{"measured in the container", projectReader{container: "remote-p1"}, false},
		{"project unreadable", projectReader{err: project.ErrNotFound}, true},
		{"no project reader", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			windows.containers = nil
			handoff := newGiverCompaction(t, giver, service.CompactionDependencies{Windows: windows, Projects: tc.projects}).NewHandoff(nil)
			receiver := &receiverAgent{cfg: cfg, render: func(history conversation.History, prompt string) (string, string, error) {
				var words []string
				for _, record := range history.Records {
					words = append(words, string(record.Data))
				}
				return strings.Join(append(words, prompt), " "), "", nil
			}}
			dst := toReceiver()
			_, method, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, receiver)
			if tc.fits != (method == run.DirectContextDelivery && err == nil) {
				t.Fatalf("method %q err %v", method, err)
			}
			if tc.name == "measured in the container" && (len(windows.containers) == 0 || windows.containers[0] != "remote-p1") {
				t.Fatalf("window looked up in %v", windows.containers)
			}
		})
	}
}

type recordedWindows struct {
	window     int
	containers []string
}

func (w *recordedWindows) ContextWindow(_ context.Context, _ string, container string, _ harness.ProviderID, _ string) (int, error) {
	w.containers = append(w.containers, container)
	return w.window, nil
}

type projectReader struct {
	container string
	err       error
}

func (p projectReader) Get(context.Context, projectservice.ID) (projectservice.Meta, error) {
	return projectservice.Meta{ContainerName: p.container}, p.err
}

func TestDeliveryClassifiesOnlyRejectionsBeforeWork(t *testing.T) {
	limit := func(e harness.Event) bool { return service.NativeLimit(e) }
	giver := &giverAgent{id: harness.ProviderClaude, rows: json.RawMessage(`[{"role":"user","content":"x"}]`)}
	retryable := func() service.Delivery {
		handoff := newGiverCompaction(t, giver, service.CompactionDependencies{}).NewHandoff(nil)
		dst := toReceiver()
		if _, _, err := handoff.Prepare(context.Background(), fromGiver(giver), &dst, &receiverAgent{cfg: service.CompactionConfig{IsContextLimit: limit}}); err != nil {
			t.Fatal(err)
		}
		return handoff.NewDelivery()
	}
	ctx := context.Background()

	d := retryable()
	if d.Observe(harness.Event{Type: harness.EventError, Status: "retrying", Subtype: "context_limit"}) {
		t.Fatal("a retrying error was treated as a rejection")
	}
	if err := d.Result(ctx, harness.ErrPromptTransportLimit); !errors.Is(err, harness.ErrContextLimit) {
		t.Fatalf("transport limit before work: %v", err)
	}

	d = retryable()
	d.Observe(harness.Event{Type: harness.EventToolStarted})
	if d.Observe(harness.Event{Type: harness.EventRunFailed, Subtype: "context_limit"}) {
		t.Fatal("a rejection after work was treated as retryable")
	}
	if err := d.Result(ctx, harness.ErrContextLimit); err == nil || errors.Is(err, harness.ErrContextLimit) {
		t.Fatalf("overflow after work must not be retried: %v", err)
	}

	d = retryable()
	d.Observe(harness.Event{Type: harness.EventRunCompleted})
	if err := d.Result(ctx, nil); err != nil {
		t.Fatalf("completed: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	d = retryable()
	if err := d.Result(cancelled, harness.ErrContextLimit); errors.Is(err, harness.ErrContextLimit) {
		t.Fatalf("cancelled delivery was retried: %v", err)
	}

	var fresh service.Delivery
	if fresh.Observe(harness.Event{Type: harness.EventRunFailed, Subtype: "context_limit"}) {
		t.Fatal("a non-retryable delivery hid a rejection")
	}
	if err := fresh.Result(ctx, errors.New("other")); err != nil {
		t.Fatalf("unrelated error: %v", err)
	}
}

func TestLimitDiagnosticMatchesOnlyProviderDiagnostics(t *testing.T) {
	for _, message := range []string{"Prompt is too long", "API Error: context_length_exceeded", "  This model's maximum context length is 8k"} {
		if !service.LimitDiagnostic(message) {
			t.Fatalf("missed %q", message)
		}
	}
	for _, message := range []string{"the user said prompt is too long", "", "rate limited"} {
		if service.LimitDiagnostic(message) {
			t.Fatalf("matched %q", message)
		}
	}
	if !service.NativeLimit(harness.Event{Subtype: "context_limit"}) || service.NativeLimit(harness.Event{Subtype: "quota_limit"}) {
		t.Fatal("native limit subtype")
	}
}

func TestGiverWithoutANativeSessionHandsOverItsRetainedTurns(t *testing.T) {
	retained := func(context.Context, int64) ([]conversation.Record, error) {
		return []conversation.Record{{Kind: "user", Text: "retained giver question"}}, nil
	}
	plain := &scriptedProvider{id: harness.ProviderKimi}
	registry := harness.NewRegistry()
	if err := registry.Register(plain); err != nil {
		t.Fatal(err)
	}
	native := &giverAgent{id: harness.ProviderClaude}
	if err := registry.Register(native); err != nil {
		t.Fatal(err)
	}
	for _, source := range []chatservice.NativeSource{
		{Provider: harness.ProviderKimi, AccountID: "giver", SessionID: "kimi-session", EvidenceSeq: 3},
		{Provider: harness.ProviderClaude, AccountID: "giver", EvidenceSeq: 3},
	} {
		handoff := service.NewCompaction(service.CompactionDependencies{Providers: registry}).NewHandoff(nil)
		prepared := chatservice.PreparedRun{Source: &source, ReadRetained: retained}
		dst := toReceiver()
		input, _, err := handoff.Prepare(context.Background(), prepared, &dst, &receiverAgent{})
		if err != nil || !strings.Contains(input, "retained giver question") {
			t.Fatalf("%s: %q %v", source.Provider, input, err)
		}
	}
	if len(native.reads) != 0 {
		t.Fatal("read a giver session that does not exist")
	}
}
