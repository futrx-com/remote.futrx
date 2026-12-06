package prompt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/antigravity"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/claude"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/codex"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/codexharness"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/integration/harnesses/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/model/conversation"
	chat "github.com/futrx-com/remote.futrx.com/internal/service/chat"
	"github.com/futrx-com/remote.futrx.com/internal/service/compaction"
	"github.com/futrx-com/remote.futrx.com/internal/service/harness"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/service/harness/module"
	"github.com/futrx-com/remote.futrx.com/internal/service/runhub"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

type switchingProvider struct {
	probeIncoming           func(context.Context, harness.RunRequest, func(harness.Event)) error
	contextTokens           int64
	noTokenizer             bool
	rejectMarkers           []string
	rejectedPrompts         []string
	children                int
	id                      harness.ProviderID
	requests                []harness.RunRequest
	exports                 []harness.RunRequest
	rejectDirect            bool
	sideEffectsBeforeReject bool
	summaryErr              error
	directText              string
	directRows              json.RawMessage
	summaryText             string
	histories               []conversation.History
	fail                    bool
	interrupt               bool
	missing                 bool
	noAcceptance            bool
	nextSession             int
	nativeCheckpoints       bool
	unavailableCheckpoint   bool
	errorAfterInput         error
	reuseForkSession        bool
}

func (p *switchingProvider) ID() harness.ProviderID { return p.id }
func (p *switchingProvider) Capabilities(context.Context, harness.CapabilityRequest) (harness.Capabilities, error) {
	return harness.Capabilities{}, nil
}
func (p *switchingProvider) HistoryInput(h conversation.History, input string) (string, string, error) {
	p.histories = append(p.histories, h)
	if p.id == harness.ProviderCodex || p.id == harness.ProviderMiniMax {
		return codexharness.HistoryInput(h, input)
	}
	return harness.PromptWithHistory(h, input)
}

type fixtureTokenCounter struct{}

func (fixtureTokenCounter) Count(text string) (int, error) { return utf8.RuneCountInString(text), nil }

func (p *switchingProvider) CompactionConfig() compaction.Config {
	cfg := compaction.Config{NativeHistoryImport: p.id == harness.ProviderCodex, IsContextLimit: compaction.NativeLimit, NewCompactor: func(source harness.RunRequest) compaction.Compactor {
		p.children++
		return compaction.NativeSession(p.Run)(source)
	}}
	cfg.ProbeIncoming = p.probeIncoming
	if !p.noTokenizer {
		cfg.Tokenizer = func(string) compaction.TokenCounter { return fixtureTokenCounter{} }
	}
	return cfg
}
func (p *switchingProvider) Run(ctx context.Context, req harness.RunRequest, emit func(harness.Event)) error {
	if req.ExportsContext() {
		p.exports = append(p.exports, req)
		if p.summaryErr != nil && (!p.rejectDirect || req.ContextOperation == harness.CompactContext) {
			return p.summaryErr
		}
		text := p.summaryText
		if text == "" {
			text = string(p.id) + " native history"
		}
		if req.ContextOperation == harness.ReadContext {
			if p.directText != "" {
				text = p.directText
			} else if p.rejectDirect {
				text = "direct export"
			}
		}
		items, _ := json.Marshal([]map[string]string{{"role": "developer", "content": "project instructions"}, {"role": "user", "content": "retained user input"}, {"role": "user", "content": text}})
		if req.ContextOperation == harness.ReadContext && p.directRows != nil {
			items = p.directRows
		}
		emit(harness.Event{Type: harness.EventNativeContext, Data: items})
		emit(harness.Event{Type: harness.EventRunCompleted})
		return nil
	}
	reject := p.rejectDirect && strings.Contains(req.Prompt, "direct export")
	for _, marker := range p.rejectMarkers {
		reject = reject || strings.Contains(req.HistoryPrefix+req.Prompt, marker)
	}
	if reject {
		p.rejectedPrompts = append(p.rejectedPrompts, req.HistoryPrefix+req.Prompt)
		if p.sideEffectsBeforeReject {
			emit(harness.Event{Type: harness.EventToolStarted, ToolName: "used"})
		}
		emit(harness.Event{Type: harness.EventRunFailed, Message: "prompt is too long: 1080 > 1000 tokens"})
		return harness.ErrRunFailed
	}
	p.requests = append(p.requests, req)
	if p.missing && req.ResumeID != "" {
		p.missing = false
		return harness.ErrSessionNotFound
	}
	if p.unavailableCheckpoint && req.NativeCheckpoint != "" {
		p.unavailableCheckpoint = false
		return harness.ErrNativeCheckpointUnavailable
	}
	native := req.ResumeID
	if native == "" || (req.Fork && !p.reuseForkSession) {
		p.nextSession++
		native = fmt.Sprintf("%s-native-%d", p.id, p.nextSession)
	}
	emit(harness.Event{Type: harness.EventSessionUpdated, SessionID: native})
	if !p.noAcceptance {
		emit(harness.Event{Type: harness.EventInputAccepted, SessionID: native, Status: "test_native_ack"})
	}
	if p.errorAfterInput != nil {
		return p.errorAfterInput
	}
	emit(harness.Event{
		Type: harness.EventToolStarted, ItemID: "call-1", ToolName: "shell", Input: []byte(`{"command":"tests"}`),
		Raw: []byte(`{"item":{"id":"call-1","type":"commandExecution","status":"inProgress"}}`),
	})
	emit(harness.Event{
		Type: harness.EventToolCompleted, ItemID: "call-1", Output: string(p.id) + " tests passed",
		Raw: []byte(`{"item":{"id":"call-1","type":"commandExecution","status":"completed","aggregatedOutput":"tests passed","exitCode":0}}`),
	})
	emit(harness.Event{Type: harness.EventAssistantTextDelta, Text: string(p.id) + " reply"})
	if p.interrupt {
		emit(harness.Event{Type: harness.EventRunInterrupted})
		return nil
	}
	if p.fail {
		return errors.New("transport failed after output")
	}
	completion := harness.Event{Type: harness.EventRunCompleted, ContextTokens: p.contextTokens}
	if p.nativeCheckpoints {
		completion.NativeCheckpoint = fmt.Sprintf("%s-turn-%d", p.id, len(p.requests))
	}
	emit(completion)
	return nil
}

type handoffFixture struct {
	store         *sqlitechat.Store
	service       *Service
	claude, codex *switchingProvider
	id            chat.ID
	timestamp     int64
}

func newHandoffFixture(t *testing.T) *handoffFixture {
	t.Helper()
	store, err := sqlitechat.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	meta, err := store.Create(context.Background(), chat.Meta{ID: "abcdef123456", Provider: harness.ProviderClaude, Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	claude, codex := &switchingProvider{id: harness.ProviderClaude}, &switchingProvider{id: harness.ProviderCodex}
	registry := harness.NewRegistry()
	if err = registry.Register(claude); err != nil {
		t.Fatal(err)
	}
	if err = registry.Register(codex); err != nil {
		t.Fatal(err)
	}
	hub := runhub.New(store)
	plans := compaction.New(compaction.Dependencies{Providers: registry, Windows: handoffWindow(4 << 20), Progress: hub})
	return &handoffFixture{store: store, service: New(store, nil, nil, hub, registry, WithCompactionService(plans)), claude: claude, codex: codex, id: meta.ID}
}
func (f *handoffFixture) run(t *testing.T, provider harness.ProviderID, account, prompt string) error {
	t.Helper()
	_, err := f.store.Update(context.Background(), f.id, func(m *chat.Meta) { m.Provider = provider; m.AccountID = account })
	if err != nil {
		t.Fatal(err)
	}
	return f.service.runPrompt(context.Background(), f.id, prompt, func(e ChatEvent) {
		f.timestamp++
		e.T = f.timestamp
		if _, err := f.store.AppendEvent(context.Background(), f.id, e); err != nil {
			t.Fatal(err)
		}
	}, func(ChatEvent) {})
}

func TestNativeHandoffPublishesTransientCompactionStatus(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{{"success", nil}, {"failure", errors.New("compaction failed")}, {"interruption", context.Canceled}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHandoffFixture(t)
			if err := f.run(t, harness.ProviderCodex, "", "first"); err != nil {
				t.Fatal(err)
			}
			hub := f.service.hub
			sub, err := hub.Subscribe(context.Background(), f.id)
			if err != nil {
				t.Fatal(err)
			}
			defer sub.Close()
			id, _ := hub.StartRun(f.id, func() {})
			f.codex.summaryErr = tc.err
			f.codex.rejectDirect = true
			f.claude.rejectDirect = true
			if err := f.run(t, harness.ProviderClaude, "", "next"); (err != nil) != (tc.err != nil) {
				t.Fatalf("unexpected run result: %v", err)
			}
			hub.FinishRun(f.id, id)
			sub.Close()
			var snapshots []chat.Event
			for ev := range sub.Events() {
				if ev.Type == "sync" {
					snapshots = append(snapshots, ev)
				}
			}
			// Initial sync, run start, compaction start and end, then run end.
			if len(snapshots) != 5 {
				t.Fatalf("got %d snapshots", len(snapshots))
			}
			active, cleared := snapshots[2], snapshots[3]
			if !active.Running || active.Handoff == nil || active.Handoff.From != harness.ProviderCodex || active.Handoff.To != harness.ProviderClaude {
				t.Fatalf("missing active handoff: %+v", active)
			}
			if !cleared.Running || cleared.Handoff != nil || snapshots[4].Running {
				t.Fatal("compaction status outlived the native operation")
			}
			events, err := f.store.ReadEvents(context.Background(), f.id)
			if err != nil {
				t.Fatal(err)
			}
			for _, ev := range events {
				if ev.Handoff != nil {
					t.Fatal("persisted live handoff status")
				}
			}
		})
	}
}

func TestHandoffExportsWithoutCompactingAndResumesReturningReceiver(t *testing.T) {
	f := newHandoffFixture(t)
	for _, step := range []struct {
		provider harness.ProviderID
		prompt   string
	}{{harness.ProviderClaude, "first request"}, {harness.ProviderCodex, "second request"}, {harness.ProviderClaude, "third request"}} {
		if err := f.run(t, step.provider, "", step.prompt); err != nil {
			t.Fatal(err)
		}
	}
	first, back := f.claude.requests[0], f.claude.requests[1]
	if first.ResumeID != "" || back.ResumeID != "claude-native-1" {
		t.Fatalf("resume: %q -> %q", first.ResumeID, back.ResumeID)
	}
	if strings.Contains(back.Prompt, "first request") || strings.Contains(back.Prompt, "claude reply") {
		t.Fatalf("already-covered history was replayed: %s", back.Prompt)
	}
	for _, pair := range []struct{ giver, receiver *switchingProvider }{{f.claude, f.codex}, {f.codex, f.claude}} {
		if len(pair.giver.exports) != 1 {
			t.Fatal("native compactions", pair.giver.exports)
		}
		src := pair.giver.exports[0]
		if src.ContextOperation != harness.ReadContext || src.Prompt != "" || !src.Fork || src.ResumeID != string(pair.giver.id)+"-native-1" || src.NativeConversationID != string(f.id) {
			t.Fatalf("unexpected native request: %+v", src)
		}
		delivered := pair.receiver.requests[len(pair.receiver.requests)-1].Prompt
		if !strings.Contains(delivered, string(pair.giver.id)+" native history") || strings.Contains(delivered, "tests passed") {
			t.Fatal(delivered)
		}
		before, rest, found := strings.Cut(delivered, "BEGIN_REMOTE_HISTORY\n")
		raw, _, ended := strings.Cut(rest, "\nEND_REMOTE_HISTORY")
		var transfer conversation.History
		if !found || !ended || before == "" || json.Unmarshal([]byte(raw), &transfer) != nil || len(transfer.Records) != 1 || transfer.Records[0].Kind != "handoff_context" {
			t.Fatal("missing native context envelope")
		}
		var entries []struct{ Role, Content string }
		if json.Unmarshal(transfer.Records[0].Data, &entries) != nil || len(entries) != 3 || entries[0].Role != "developer" || entries[0].Content != "project instructions" || entries[1].Content != "retained user input" || entries[2].Content != string(pair.giver.id)+" native history" {
			t.Fatal(delivered)
		}
	}
	if strings.Count(back.Prompt, "third request") != 1 {
		t.Fatal(back.Prompt)
	}
	events, err := f.store.ReadEvents(context.Background(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	var users int
	for _, ev := range events {
		if ev.Type == "user" {
			users++
			if strings.Contains(ev.Text, "REMOTE_HISTORY") {
				t.Fatal("handoff became UI user message")
			}
		}
	}
	if users != 3 {
		t.Fatalf("user count=%d", users)
	}
	var raw []byte
	if err = f.store.DB().QueryRow(`SELECT sessions_json FROM chats WHERE id=?`, f.id).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var sessions map[string]struct {
		State             string `json:"state"`
		HistoryThroughSeq int64  `json:"historyThroughSeq"`
	}
	if err = json.Unmarshal(raw, &sessions); err != nil {
		t.Fatal(err)
	}
	session := sessions[`["claude",""]`]
	if session.State != "ready" || session.HistoryThroughSeq != events[len(events)-1].Seq {
		t.Fatalf("session=%+v, tail=%d", session, events[len(events)-1].Seq)
	}
}

func TestHandoffUncertainRunsNeverResumeSameNativeSession(t *testing.T) {
	for _, failure := range []string{"transport", "interruption", "no-acceptance"} {
		t.Run(failure, func(t *testing.T) {
			f := newHandoffFixture(t)
			f.claude.fail = failure == "transport"
			f.claude.interrupt = failure == "interruption"
			f.claude.noAcceptance = failure == "no-acceptance"
			_ = f.run(t, harness.ProviderClaude, "", "first request")
			f.claude.fail = false
			f.claude.interrupt = false
			f.claude.noAcceptance = false
			if err := f.run(t, harness.ProviderClaude, "", "try again"); err != nil {
				t.Fatal(err)
			}
			req := f.claude.requests[1]
			if req.ResumeID != "" {
				t.Fatalf("unsafe resume=%q", req.ResumeID)
			}
			if !strings.Contains(req.Prompt, "first request") || !strings.Contains(req.Prompt, "claude reply") {
				t.Fatal("fresh session did not receive retained history")
			}
		})
	}
}

func TestHandoffMissingNativeSessionRetriesWithFullHistory(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harness.ProviderClaude, "", "old question"); err != nil {
		t.Fatal(err)
	}
	f.claude.missing = true
	if err := f.run(t, harness.ProviderClaude, "", "new question"); err != nil {
		t.Fatal(err)
	}
	if len(f.claude.requests) != 3 {
		t.Fatal(len(f.claude.requests))
	}
	retry := f.claude.requests[2]
	if retry.ResumeID != "" || !strings.Contains(retry.Prompt, "old question") {
		t.Fatal(retry)
	}
	if strings.Count(retry.Prompt, "new question") != 1 {
		t.Fatal("current question replayed as history")
	}
	events, err := f.store.ReadEvents(context.Background(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	users := 0
	for _, ev := range events {
		if ev.Type == "user" {
			users++
		}
	}
	if users != 2 {
		t.Fatal(users)
	}
}

func TestHandoffAccountsHaveIndependentNativeSessions(t *testing.T) {
	f := newHandoffFixture(t)
	for _, step := range []struct{ account, prompt string }{{"account-a", "first"}, {"account-b", "second"}, {"account-a", "third"}} {
		if err := f.run(t, harness.ProviderClaude, step.account, step.prompt); err != nil {
			t.Fatal(err)
		}
	}
	if f.claude.requests[1].ResumeID != "" {
		t.Fatal("second account resumed first account")
	}
	if f.claude.requests[2].ResumeID != "claude-native-1" {
		t.Fatal("original account mapping lost")
	}
	if !strings.Contains(f.claude.requests[2].Prompt, "claude native history") || len(f.claude.exports) != 2 || f.claude.exports[1].AccountID != "account-b" {
		t.Fatal("other account conversation missing")
	}
}

func TestHandoffAfterRewindUsesRetainedBranchOnly(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harness.ProviderClaude, "", "retained question"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, harness.ProviderClaude, "", "discarded question"); err != nil {
		t.Fatal(err)
	}
	events, err := f.store.ReadEvents(context.Background(), f.id)
	if err != nil {
		t.Fatal(err)
	}
	var cutoff int64
	for _, event := range events {
		if event.Type == "user" && event.Text == "discarded question" {
			cutoff = event.T
		}
	}
	if cutoff == 0 {
		t.Fatal("missing rewind boundary")
	}
	if err = f.store.RewindBranch(context.Background(), f.id, cutoff); err != nil {
		t.Fatal(err)
	}
	if err = f.run(t, harness.ProviderClaude, "", "replacement question"); err != nil {
		t.Fatal(err)
	}
	req := f.claude.requests[2]
	if req.ResumeID != "" {
		t.Fatal("rewind resumed native future")
	}
	if !strings.Contains(req.Prompt, "retained question") || strings.Contains(req.Prompt, "discarded question") {
		t.Fatal(req.Prompt)
	}
}

func TestFailedNativeHandoffPreservesReceiverAndRetriesOriginalGiver(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harness.ProviderCodex, "", "receiver prefix"); err != nil {
		t.Fatal(err)
	}
	f.claude.nativeCheckpoints = true
	if err := f.run(t, harness.ProviderClaude, "source", "giver turn"); err != nil {
		t.Fatal(err)
	}
	f.claude.summaryErr = harness.ErrSessionNotFound
	if err := f.run(t, harness.ProviderCodex, "", "failed delivery"); err == nil {
		t.Fatal("unavailable giver did not stop delivery")
	}
	if len(f.codex.requests) != 1 || len(f.claude.exports) != 1 {
		t.Fatal("receiver contacted or giver retried after failed native export")
	}
	f.claude.summaryErr = nil
	if err := f.run(t, harness.ProviderCodex, "", "retry"); err != nil {
		t.Fatal(err)
	}
	receiver := f.codex.requests[1]
	source := f.claude.exports[1]
	if receiver.ResumeID != "codex-native-1" || source.NativeCheckpoint != "claude-turn-1" || source.AccountID != "source" || source.Prompt != "" {
		t.Fatalf("receiver=%q source=%+v", receiver.ResumeID, source)
	}
}

func TestMissingReceiverReusesOneDirectNativeExport(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harness.ProviderCodex, "", "old recipient state"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, harness.ProviderClaude, "", "giver"); err != nil {
		t.Fatal(err)
	}
	f.codex.missing = true
	f.claude.summaryText = strings.Repeat("native handoff 🙂 ", 15000)
	if err := f.run(t, harness.ProviderCodex, "", "current request"); err != nil {
		t.Fatal(err)
	}
	if len(f.claude.exports) != 1 || len(f.codex.requests) != 3 {
		t.Fatalf("compactions=%d receiver attempts=%d", len(f.claude.exports), len(f.codex.requests))
	}
	for _, req := range f.codex.requests[1:] {
		if !strings.Contains(req.Prompt, f.claude.summaryText) || strings.Count(req.Prompt, "current request") != 1 {
			t.Fatal("receiver lost native context or duplicated current request")
		}
	}
}

func TestInterruptedGiverCannotHandOffOlderCheckpoint(t *testing.T) {
	f := newHandoffFixture(t)
	f.claude.nativeCheckpoints = true
	if err := f.run(t, harness.ProviderClaude, "", "finished"); err != nil {
		t.Fatal(err)
	}
	f.claude.fail = true
	if err := f.run(t, harness.ProviderClaude, "", "more recent partial output"); err == nil {
		t.Fatal("expected source failure")
	}
	if err := f.run(t, harness.ProviderCodex, "", "switch"); err == nil || !strings.Contains(err.Error(), "no retained native session") {
		t.Fatal(err)
	}
	if len(f.claude.exports) != 0 || len(f.codex.requests) != 0 {
		t.Fatal("used a native cursor older than the retained output")
	}
}

func TestCodexWireLimitStagesTheWholeHandoffWithoutCompacting(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harness.ProviderClaude, "giver", "first"); err != nil {
		t.Fatal(err)
	}
	f.claude.directText = strings.Repeat("a", (1<<20)+1)
	if err := f.run(t, harness.ProviderCodex, "receiver", "continue"); err != nil {
		t.Fatal(err)
	}
	if len(f.claude.exports) != 1 || f.claude.exports[0].ContextOperation != harness.ReadContext || len(f.codex.requests) != 1 {
		t.Fatal("expected one direct source read and one receiver turn")
	}
	got := f.codex.requests[0]
	if got.Prompt != "continue" || !strings.Contains(got.HistoryPrefix, f.claude.directText) || strings.Contains(got.HistoryPrefix, "continue") {
		t.Fatal("staged history lost content or duplicated the current question")
	}
}

func (f *handoffFixture) rewindAfterToolResult(t *testing.T, provider harness.ProviderID, account, output string) {
	t.Helper()
	ctx := context.Background()
	for _, event := range []chat.Event{
		{Type: "user", Text: "oldest recovery message"},
		{Type: "tool_use_start", ID: "pair", Name: "read_file"},
		{Type: "tool_use_end", ID: "pair", Output: output},
		{Type: "assistant_text", Text: "newest retained message"},
		{Type: "user", Text: "discarded question"},
	} {
		f.timestamp++
		event.T, event.TurnID, event.Provider, event.AccountID = f.timestamp, "partial-turn", provider, account
		if _, err := f.store.AppendEvent(ctx, f.id, event); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.store.RewindBranch(ctx, f.id, f.timestamp); err != nil {
		t.Fatal(err)
	}
}

func TestRewoundCodexStagesOversizedHistoryAfterCheckpoint(t *testing.T) {
	for _, reject := range []bool{false, true} {
		t.Run(fmt.Sprintf("receiver_rejects_staged_history=%t", reject), func(t *testing.T) {
			f := newHandoffFixture(t)
			factory, err := codex.NewFactory()
			if err != nil {
				t.Fatal(err)
			}
			f.service.harnessPolicy = testHarnessPolicy{"codex": factory.Descriptor()}
			f.codex.nativeCheckpoints = true
			if err := f.run(t, f.codex.id, "owner", "already checkpointed"); err != nil {
				t.Fatal(err)
			}
			output := strings.Repeat("x", 1<<20)
			f.rewindAfterToolResult(t, f.codex.id, "owner", output)
			if reject {
				f.codex.rejectMarkers = []string{output}
			}
			var probes int
			f.codex.probeIncoming = func(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
				probes++
				if !reject || !req.Fork || req.NativeCheckpoint != "codex-turn-1" || req.ResumeID != "codex-native-1" || req.Prompt != "" ||
					strings.Contains(req.HistoryPrefix, "resume") || strings.Contains(req.HistoryPrefix, "discarded question") {
					t.Fatal("unexpected compaction request")
				}
				if strings.Contains(req.HistoryPrefix, output) {
					return harness.ErrContextLimit
				}
				if !strings.Contains(req.HistoryPrefix, "tool output omitted") || !strings.Contains(req.HistoryPrefix, "read_file") {
					t.Fatal("compaction lost the tool call or its result placeholder")
				}
				emit(harness.Event{Type: harness.EventNativeContext, SessionID: "compacted", Data: json.RawMessage(`[{"type":"compaction"}]`)})
				emit(harness.Event{Type: harness.EventRunCompleted})
				return nil
			}
			if err := f.run(t, f.codex.id, "owner", "resume"); err != nil {
				t.Fatal(err)
			}
			if len(f.codex.requests) != 2 || len(f.codex.exports) != 0 {
				t.Fatal("expected just the original turn and one successful follow-up")
			}
			got := f.codex.requests[1]
			if got.Prompt != "resume" {
				t.Fatal("current user request was combined with retained history")
			}
			if reject {
				if probes != 2 || got.ResumeID != "compacted" || !got.RestoreCompactedSession || got.HistoryPrefix != "" {
					t.Fatal("did not resume the isolated compacted checkpoint")
				}
				return
			}
			history, prompt, ok := harness.SplitHistoryInput(got.HistoryPrefix)
			if probes != 0 || !got.Fork || got.NativeCheckpoint != "codex-turn-1" || got.ResumeID != "codex-native-1" ||
				!ok || prompt != "" || len(history.Records) != 4 || history.Records[0].Text != "oldest recovery message" || history.Records[2].Output != output || history.Records[3].Text != "newest retained message" {
				t.Fatal("expected the exact retained range on a checkpoint fork")
			}
		})
	}
}

func TestRewoundHistoryFitsEachReceiver(t *testing.T) {
	for _, newFactory := range []func() (harnessmodule.Factory, error){
		codex.NewFactory, claude.NewFactory, minimax.NewFactory, kimi.NewFactory, antigravity.NewFactory,
	} {
		factory, err := newFactory()
		if err != nil {
			t.Fatal(err)
		}
		descriptor := factory.Descriptor()
		t.Run(string(descriptor.ID), func(t *testing.T) {
			ctx := context.Background()
			f := newHandoffFixture(t)
			receiver := &switchingProvider{id: descriptor.ID, nativeCheckpoints: descriptor.Features.Sessions.Fork, noTokenizer: true}
			registry := harness.NewRegistry()
			if err := registry.Register(receiver); err != nil {
				t.Fatal(err)
			}
			f.service.harnesses = registry
			f.service.harnessPolicy = testHarnessPolicy{string(receiver.id): descriptor}
			if _, err := f.store.Update(ctx, f.id, func(m *chat.Meta) { m.ProjectID = "test-project" }); err != nil {
				t.Fatal(err)
			}
			if err := f.run(t, receiver.id, "", "completed task"); err != nil {
				t.Fatal(err)
			}
			f.rewindAfterToolResult(t, receiver.id, "", "large tool result")
			receiver.rejectMarkers = []string{"oldest recovery message", "large tool result"}
			if err := f.run(t, receiver.id, "", "replacement request"); err != nil {
				t.Fatal(err)
			}
			if len(receiver.rejectedPrompts) < 2 || len(receiver.requests) != 2 {
				t.Fatalf("rejected %d candidates, accepted %d turns", len(receiver.rejectedPrompts), len(receiver.requests))
			}
			full, reduced := receiver.rejectedPrompts[0], receiver.rejectedPrompts[1]
			if !strings.Contains(full, "large tool result") || strings.Contains(reduced, "large tool result") ||
				!strings.Contains(reduced, "tool output omitted") || !strings.Contains(reduced, "read_file") ||
				strings.Contains(full, "completed task") == descriptor.Features.Sessions.Fork {
				t.Fatal("incorrect recovery range or tool reduction")
			}
			got := receiver.requests[1]
			if got.Fork != descriptor.Features.Sessions.Fork || strings.Contains(got.Prompt, "oldest recovery message") ||
				!strings.Contains(got.Prompt, "newest retained message") || strings.Count(got.Prompt, "replacement request") != 1 {
				t.Fatal("incorrect retry session or retained history")
			}
			for _, candidate := range append(receiver.rejectedPrompts, got.Prompt) {
				if strings.Contains(candidate, "discarded question") {
					t.Fatal("replayed history beyond the rewind")
				}
			}
		})
	}
}

type handoffWindow int

func (w handoffWindow) ContextWindow(context.Context, string, string, harness.ProviderID, string) (int, error) {
	return int(w), nil
}

func TestLocalHandoffFallbackRequiresGiverQuotaError(t *testing.T) {
	for _, quota := range []bool{false, true} {
		f := newHandoffFixture(t)
		f.service.compactions = compaction.New(compaction.Dependencies{Providers: f.service.harnesses, Windows: handoffWindow(10000)})
		if err := f.run(t, harness.ProviderClaude, "giver", "first"); err != nil {
			t.Fatal(err)
		}
		f.claude.rejectDirect = true
		f.claude.directText = strings.Repeat("x", 20000)
		f.claude.summaryErr = errors.New("unreadable checkpoint")
		if quota {
			f.claude.summaryErr = harness.ErrCompactionQuota
		}
		err := f.run(t, harness.ProviderCodex, "receiver", "continue")
		if !quota {
			if err == nil || len(f.codex.exports) != 0 {
				t.Fatal("unrelated giver error triggered receiver compaction")
			}
			continue
		}
		if err != nil || len(f.claude.exports) != 2 || len(f.codex.exports) != 0 || len(f.codex.requests) != 1 {
			t.Fatalf("handoff: %v", err)
		}
		got := f.codex.requests[0]
		if !strings.HasSuffix(got.Prompt, "continue") || !strings.Contains(got.Prompt, "history_excerpt") || len(got.Prompt) > 10000 || got.HistoryPrefix != "" {
			t.Fatal("receiver did not get the newest excerpt within its window")
		}
	}
}

func TestNativeOverflowCompactsOnceBeforeRetry(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harness.ProviderClaude, "", "prior recipient turn"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, harness.ProviderCodex, "", "giver turn"); err != nil {
		t.Fatal(err)
	}
	f.codex.rejectDirect = true
	f.claude.rejectDirect = true
	if err := f.run(t, harness.ProviderClaude, "", "next question"); err != nil {
		t.Fatal(err)
	}
	if f.codex.children != 1 {
		t.Fatalf("created %d children for the same source checkpoint", f.codex.children)
	}
	if len(f.codex.exports) != 2 || f.codex.exports[0].ContextOperation == harness.CompactContext || f.codex.exports[1].ContextOperation != harness.CompactContext {
		t.Fatalf("wrong export sequence: %+v", f.codex.exports)
	}
	if got := f.claude.requests[len(f.claude.requests)-1]; strings.Count(got.Prompt, "next question") != 1 || !strings.Contains(got.Prompt, "codex native history") {
		t.Fatal("incorrect compacted retry")
	}
}

func TestOverflowAfterToolExecutionNeverRetries(t *testing.T) {
	f := newHandoffFixture(t)
	if err := f.run(t, harness.ProviderCodex, "", "giver"); err != nil {
		t.Fatal(err)
	}
	f.codex.rejectDirect = true
	f.claude.rejectDirect = true
	f.claude.sideEffectsBeforeReject = true
	if err := f.run(t, harness.ProviderClaude, "", "run once"); err == nil {
		t.Fatal("expected terminal error")
	}
	if len(f.codex.exports) != 1 || f.codex.exports[0].ContextOperation == harness.CompactContext {
		t.Fatal("retried a turn that already executed tools")
	}
}

func TestQuotaBlockedGiverReducesBeforeOpeningReceiver(t *testing.T) {
	// Match the size of the production failure using the fixture model's tokenizer.
	const fullSize = 14_030_245
	for _, dst := range []harness.ProviderID{harness.ProviderCodex, harness.ProviderClaude} {
		t.Run(string(dst), func(t *testing.T) {
			f := newHandoffFixture(t)
			giver, receiver := f.claude, f.codex
			if dst == harness.ProviderClaude {
				giver, receiver = receiver, giver
			}
			f.service.compactions = compaction.New(compaction.Dependencies{Providers: f.service.harnesses, Windows: handoffWindow(258400)})
			if err := f.run(t, giver.id, "giver", "earlier turn"); err != nil {
				t.Fatal(err)
			}
			giver.directRows, _ = json.Marshal([]any{
				map[string]any{"role": "user", "content": "original goal"},
				map[string]any{"type": "function_call", "call_id": "pair", "arguments": "keep arguments"},
				map[string]any{"type": "function_call_output", "call_id": "pair", "output": strings.Repeat("x", fullSize)},
				map[string]any{"role": "user", "content": "newest message"},
			})
			giver.summaryErr = harness.ErrCompactionQuota
			giver.rejectDirect = true
			if err := f.run(t, dst, "receiver", "current request"); err != nil {
				t.Fatal(err)
			}
			if len(giver.exports) != 2 || giver.exports[1].ContextOperation != harness.CompactContext || len(receiver.exports) != 0 || len(receiver.requests) != 1 {
				t.Fatal("incorrect giver or receiver invocations")
			}
			got := receiver.requests[0]
			for _, part := range []string{"original goal", "keep arguments", "tool output omitted", "newest message", "current request"} {
				if !strings.Contains(got.Prompt, part) {
					t.Fatalf("missing %q", part)
				}
			}
			if got.HistoryPrefix != "" || len(got.Prompt) > 258400 {
				t.Fatal("oversized payload reached receiver")
			}
		})
	}
}

func TestAllReceiversRetryConfirmedOverflowWithoutATokenizer(t *testing.T) {
	for _, id := range []harness.ProviderID{harness.ProviderCodex, harness.ProviderClaude, harness.ProviderKimi, harness.ProviderMiniMax, harness.ProviderAntigravity} {
		t.Run(string(id), func(t *testing.T) {
			f := newHandoffFixture(t)
			giver, receiver := f.claude, f.codex
			switch id {
			case harness.ProviderClaude:
				giver, receiver = receiver, giver
			case harness.ProviderCodex:
			default:
				receiver = &switchingProvider{id: id}
				if err := f.service.harnesses.(*harness.Registry).Register(receiver); err != nil {
					t.Fatal(err)
				}
			}
			receiver.noTokenizer = true
			receiver.rejectMarkers = []string{"oldest record", "original result"}
			giver.rejectDirect = true
			giver.summaryErr = harness.ErrCompactionQuota
			giver.directRows = json.RawMessage(`[{"role":"user","content":"oldest record"},{"type":"function_call","call_id":"pair","arguments":"keep arguments"},{"type":"function_call_output","call_id":"pair","output":"original result"},{"role":"user","content":"latest record"}]`)
			if err := f.run(t, giver.id, "", "source"); err != nil {
				t.Fatal(err)
			}
			if err := f.run(t, id, "", "continue"); err != nil {
				t.Fatal(err)
			}
			if len(giver.exports) != 2 || len(receiver.exports) != 0 || len(receiver.rejectedPrompts) != 2 || len(receiver.requests) != 1 {
				t.Fatalf("giver exports=%d receiver exports=%d rejected=%d accepted=%d", len(giver.exports), len(receiver.exports), len(receiver.rejectedPrompts), len(receiver.requests))
			}
			full, stripped, accepted := receiver.rejectedPrompts[0], receiver.rejectedPrompts[1], receiver.requests[0].Prompt
			if !strings.Contains(full, "original result") || strings.Contains(stripped, "original result") || !strings.Contains(stripped, "tool output omitted") || !strings.Contains(stripped, "oldest record") {
				t.Fatal("full and reduced deliveries out of order")
			}
			if strings.Contains(accepted, "oldest record") || !strings.Contains(accepted, "keep arguments") || !strings.Contains(accepted, "latest record") || !strings.HasSuffix(accepted, "continue") {
				t.Fatal("wrong suffix or current request")
			}
		})
	}
}

func TestReturningReceiverResumesLargestCompactedForkOnce(t *testing.T) {
	f := newHandoffFixture(t)
	factory, err := codex.NewFactory()
	if err != nil {
		t.Fatal(err)
	}
	f.codex.nativeCheckpoints = true
	if err := f.run(t, f.codex.id, "", "original receiver message"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, f.claude.id, "", "switch to giver"); err != nil {
		t.Fatal(err)
	}
	f.service.harnessPolicy = testHarnessPolicy{"codex": factory.Descriptor()}
	f.claude.rejectDirect, f.claude.summaryErr = true, harness.ErrCompactionQuota
	var rows []map[string]string
	for i := 0; i < 15; i++ {
		rows = append(rows, map[string]string{"role": "user", "content": fmt.Sprintf("retained-%02d", i)})
	}
	f.claude.directRows, _ = json.Marshal(rows)
	f.codex.noTokenizer, f.codex.rejectMarkers = true, []string{"retained-00"}
	var probes []int
	f.codex.probeIncoming = func(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
		if req.ContextOperation != harness.CompactIncomingContext || req.Prompt != "" ||
			strings.Contains(req.HistoryPrefix, "actual request") || req.ResumeID != "codex-native-1" || req.NativeCheckpoint == "" || !req.Fork {
			t.Fatalf("unsafe probe on receiver %q at %q", req.ResumeID, req.NativeCheckpoint)
		}
		hist, prompt, ok := harness.SplitHistoryInput(req.HistoryPrefix)
		if !ok || prompt != "" || len(hist.Records) != 1 {
			t.Fatal("missing staged history")
		}
		var kept []map[string]string
		if err := json.Unmarshal(hist.Records[0].Data, &kept); err != nil {
			t.Fatal(err)
		}
		n := len(kept)
		probes = append(probes, n)
		if n > 10 {
			emit(harness.Event{Type: harness.EventRunFailed, Subtype: "context_limit"})
			return harness.ErrRunFailed
		}
		emit(harness.Event{Type: harness.EventNativeContext, SessionID: fmt.Sprintf("trial-%d", n), Data: json.RawMessage(`[{"type":"compaction","encrypted_content":"opaque"}]`)})
		emit(harness.Event{Type: harness.EventRunCompleted})
		return nil
	}
	if err := f.run(t, f.codex.id, "", "actual request"); err != nil {
		t.Fatal(err)
	}
	if len(f.codex.requests) != 2 || !slices.Equal(probes, []int{15, 7, 11, 9, 10}) {
		t.Fatalf("user turns=%d native probes=%v", len(f.codex.requests), probes)
	}
	got := f.codex.requests[1]
	if got.ResumeID != "trial-10" || !got.RestoreCompactedSession || got.Fork || got.NativeCheckpoint != "" ||
		got.HistoryPrefix != "" || got.Prompt != "actual request" {
		t.Fatalf("incorrect final delivery on %q: %q", got.ResumeID, got.Prompt)
	}
}

func TestReceiverCanCompactWithAnAlreadyFullSession(t *testing.T) {
	f := newHandoffFixture(t)
	f.codex.contextTokens = 100
	if err := f.run(t, f.codex.id, "", "first"); err != nil {
		t.Fatal(err)
	}
	if err := f.run(t, f.claude.id, "", "switch"); err != nil {
		t.Fatal(err)
	}
	f.service.compactions = compaction.New(compaction.Dependencies{Providers: f.service.harnesses, Windows: handoffWindow(100)})
	f.claude.rejectDirect, f.claude.summaryErr = true, harness.ErrCompactionQuota
	f.codex.probeIncoming = func(_ context.Context, req harness.RunRequest, emit func(harness.Event)) error {
		if req.ResumeID != "codex-native-1" || !req.Fork || req.Prompt != "" {
			t.Fatal("expected a trial on the occupied receiver")
		}
		emit(harness.Event{Type: harness.EventNativeContext, SessionID: "compacted", Data: json.RawMessage(`[{"type":"compaction"}]`)})
		emit(harness.Event{Type: harness.EventRunCompleted})
		return nil
	}
	if err := f.run(t, f.codex.id, "", "resume"); err != nil {
		t.Fatal(err)
	}
	if got := f.codex.requests[1]; got.ResumeID != "compacted" || got.Prompt != "resume" {
		t.Fatal("did not use compacted session")
	}
}
